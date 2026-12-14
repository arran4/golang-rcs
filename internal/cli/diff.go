package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/cmd"
)

// Diff is a subcommand `gorcs diff` -- Compare archive revisions and working files
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revisions: --revision -r Select up to two revisions or symbolic names
//	unified: -u Print a unified diff with three lines of context
//	unifiedLines: -U Print a unified diff with this many context lines
//	context: -c Print a context diff with three lines of context
//	contextLines: -C Print a context diff with this many context lines
//	script: -n Print an RCS edit script
//	text: -a Compare binary files as text
//	quiet: -q --quiet Suppress progress messages
//	mode: -k Keyword substitution mode
//	zone: -z Time zone for dates and keyword substitutions
//	seen: (flag presence) Explicit context length options
//	files: ... Working files or RCS archives
func Diff(rt *Runtime, revisions []string, unified bool, unifiedLines int, context bool, contextLines int, script, text, quiet bool, mode, zone string, seen map[string]bool, files ...string) error {
	opts := diffOptions{
		revisions: revisions, unified: unified, context: context, script: script,
		text: text, quiet: quiet, mode: mode, zone: zone,
	}
	if seen["unifiedLines"] {
		opts.unifiedLines = &unifiedLines
	}
	if seen["contextLines"] {
		opts.contextLines = &contextLines
	}
	return runDiff(rt, opts, files)
}

type diffOptions struct {
	revisions    []string
	unified      bool
	unifiedLines *int
	context      bool
	contextLines *int
	script       bool
	text         bool
	quiet        bool
	mode         string
	zone         string
}

type diffFormat struct {
	style   byte
	context int
	flag    string
}

func (opts diffOptions) outputFormat() (diffFormat, error) {
	formats := []diffFormat{}
	if opts.unified || opts.unifiedLines != nil {
		formats = append(formats, diffContextFormat('u', opts.unifiedLines))
	}
	if opts.context || opts.contextLines != nil {
		formats = append(formats, diffContextFormat('c', opts.contextLines))
	}
	if opts.script {
		formats = append(formats, diffFormat{style: 'n', flag: "-n"})
	}
	if len(formats) > 1 {
		return diffFormat{}, fmt.Errorf("select a single diff format")
	}
	if len(formats) == 1 {
		if formats[0].context < 0 {
			return diffFormat{}, fmt.Errorf("select a nonnegative context count")
		}
		return formats[0], nil
	}
	return diffFormat{}, nil
}

func diffContextFormat(style byte, lines *int) diffFormat {
	if lines == nil {
		return diffFormat{style: style, context: 3, flag: "-" + string(style)}
	}
	return diffFormat{style: style, context: *lines, flag: "-" + strings.ToUpper(string(style)) + strconv.Itoa(*lines)}
}

func runDiff(rt *Runtime, opts diffOptions, files []string) error {
	format, err := opts.outputFormat()
	if err != nil {
		return &cmd.ErrExitCode{Code: 2, Err: err}
	}
	if len(files) == 0 || len(opts.revisions) > 2 {
		return &cmd.ErrExitCode{Code: 2, Err: fmt.Errorf("provide files and at most two revisions")}
	}
	zone, err := rcs.ParseZone(opts.zone)
	if err != nil {
		return &cmd.ErrExitCode{Code: 2, Err: err}
	}
	stdout, progress := rt.stdout(), rt.stderr()
	if opts.quiet {
		progress = io.Discard
	}
	var failures []error
	different := false
	for len(files) != 0 {
		working, archive, remaining, err := checkoutPaths(rt, files)
		if err != nil {
			failures = append(failures, err)
			break
		}
		files = remaining
		changed, err := diffArchive(rt, stdout, progress, opts, format, zone, working, archive)
		if err != nil {
			failures = append(failures, err)
		}
		different = different || changed
	}
	if len(failures) != 0 {
		return &cmd.ErrExitCode{Code: 2, Err: errors.Join(failures...)}
	}
	if different {
		return &cmd.ErrExitCode{Code: 1}
	}
	return nil
}

type diffSide struct {
	content  string
	revision string
	date     time.Time
}

func diffArchive(rt *Runtime, stdout, progress io.Writer, opts diffOptions, format diffFormat, zone *time.Location, working, archive string) (bool, error) {
	fsys := rt.fs()
	archivePath := rt.path(archive)
	archiveInfo, err := regularDiffFile(fsys, archivePath, archive)
	if err != nil {
		return false, err
	}
	parsed, _, err := readCheckoutArchive(fsys, archivePath, false)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", archive, err)
	}
	if _, err := fmt.Fprintf(progress, "===================================================================\nRCS file: %s\n", archive); err != nil {
		return false, err
	}
	var first string
	if len(opts.revisions) != 0 {
		first = opts.revisions[0]
	}
	opts.mode = diffKeywordMode(fsys, opts, parsed, archiveInfo, rt.path(working))
	left, err := diffRevision(rt, parsed, archive, first, opts)
	if err != nil {
		return false, err
	}
	var right diffSide
	if len(opts.revisions) == 2 {
		right, err = diffRevision(rt, parsed, archive, opts.revisions[1], opts)
		if err == nil && left.revision == right.revision {
			return false, nil
		}
	} else {
		right, err = diffWorkingFile(fsys, rt.path(working), working)
	}
	if err != nil {
		return false, err
	}
	if err := writeDiffProgress(progress, working, format.flag, opts.text, left.revision, right.revision); err != nil {
		return false, err
	}
	if left.content == right.content {
		return false, nil
	}
	leftLabel := left.label(working, zone, opts.zone != "")
	rightLabel := right.label(working, zone, opts.zone != "")
	patch := renderDiff(left.content, right.content, leftLabel, rightLabel, opts.text, format)
	_, err = io.WriteString(stdout, patch)
	return true, err
}

func regularDiffFile(fsys FileSystem, path, display string) (os.FileInfo, error) {
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", display)
	}
	return info, nil
}

func diffWorkingFile(fsys FileSystem, path, display string) (diffSide, error) {
	info, err := regularDiffFile(fsys, path, display)
	if err != nil {
		return diffSide{}, err
	}
	content, err := fsys.ReadFile(path)
	return diffSide{content: string(content), date: info.ModTime()}, err
}

func diffKeywordMode(fsys FileSystem, opts diffOptions, parsed *rcs.File, archiveInfo os.FileInfo, workingPath string) string {
	if opts.mode != "" || len(opts.revisions) == 2 || (parsed.Expand != "" && parsed.Expand != "kv") {
		return opts.mode
	}
	workingInfo, err := fsys.Stat(workingPath)
	if err != nil || !workingInfo.Mode().IsRegular() {
		return opts.mode
	}
	if runtime.GOOS == "windows" {
		if workingInfo.Mode().Perm()&0222 != 0 {
			return "kvl"
		}
		return opts.mode
	}
	if workingInfo.Mode().Perm() == (archiveInfo.Mode().Perm()&^0222)|0200 {
		return "kvl"
	}
	return opts.mode
}

func diffRevision(rt *Runtime, file *rcs.File, archive, revision string, opts diffOptions) (diffSide, error) {
	if revision == "" {
		revision = file.Branch
	}
	checkout := checkoutOptions{native: true, revision: revision, mode: opts.mode, zone: opts.zone}
	operations, err := checkout.checkoutArgs(rt, archive, file.Expand)
	if err != nil {
		return diffSide{}, err
	}
	result, err := file.Checkout("", operations...)
	if err != nil {
		return diffSide{}, fmt.Errorf("%s: %w", archive, err)
	}
	for _, head := range file.RevisionHeads {
		if head.Revision.String() == result.Revision {
			date, err := head.Date.DateTime()
			return diffSide{content: result.Content, revision: result.Revision, date: date}, err
		}
	}
	return diffSide{}, fmt.Errorf("%s: missing metadata for revision %s", archive, result.Revision)
}

func writeDiffProgress(out io.Writer, working, format string, text bool, left, right string) error {
	var progress strings.Builder
	fmt.Fprintf(&progress, "retrieving revision %s\n", left)
	if right != "" {
		fmt.Fprintf(&progress, "retrieving revision %s\n", right)
	}
	progress.WriteString("diff")
	if format != "" {
		progress.WriteString(" " + format)
	}
	if text {
		progress.WriteString(" -a")
	}
	fmt.Fprintf(&progress, " -r%s", left)
	if right != "" {
		fmt.Fprintf(&progress, " -r%s\n", right)
	} else {
		fmt.Fprintf(&progress, " %s\n", working)
	}
	_, err := io.WriteString(out, progress.String())
	return err
}

func (side diffSide) label(path string, zone *time.Location, explicitZone bool) string {
	date := side.date.UTC().Format("2006/01/02 15:04:05")
	if explicitZone {
		date = side.date.In(zone).Format("2006-01-02 15:04:05-07:00")
		date = strings.TrimSuffix(date, ":00")
	}
	label := path + "\t" + date
	if side.revision != "" {
		label += "\t" + side.revision
	}
	return label
}
