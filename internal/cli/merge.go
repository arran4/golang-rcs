package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/arran4/golang-rcs/cmd"
)

// Merge is a subcommand `gorcs merge` -- Merge archived changes into a working file
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revisions: --revision -r Base revision and optional incoming revision
//	printRevision: (optional value) -p Print the result to stdout, optionally selecting the base
//	quietRevision: (optional value) -q Suppress progress, optionally selecting the base
//	showBase: -A Include the base in conflict markers
//	overlapOnly: -E Mark overlapping changes (default)
//	mode: -k Keyword substitution mode
//	zone: -z Time zone for keyword substitution
//	files: ... Working file or RCS archive
func Merge(rt *Runtime, revisions []string, printRevision, quietRevision *string, showBase, overlapOnly bool, mode, zone string, files ...string) error {
	for _, rev := range []*string{printRevision, quietRevision} {
		if rev != nil && *rev != "" {
			if len(revisions) != 0 {
				return &cmd.ErrExitCode{Code: 1, Err: fmt.Errorf("specify multiple revisions using -r")}
			}
			revisions = []string{*rev}
		}
	}
	if len(files) == 0 || len(revisions) == 0 || len(revisions) > 2 || (showBase && overlapOnly) {
		return &cmd.ErrExitCode{Code: 1, Err: fmt.Errorf("provide a working file, one or two revisions, and at most one marker style")}
	}
	progress := rt.stderr()
	if quietRevision != nil {
		progress = io.Discard
	}
	opts := mergeOptions{base: revisions[0], showBase: showBase, print: printRevision != nil, mode: mode, zone: zone}
	if len(revisions) == 2 {
		opts.incoming = revisions[1]
	}
	return runMerge(rt, rt.stdout(), progress, opts, files)
}

type mergeOptions struct {
	base, incoming string
	mode, zone     string
	showBase       bool
	print          bool
}

func runMerge(rt *Runtime, stdout, progress io.Writer, opts mergeOptions, files []string) error {
	working, archive, remaining, err := checkoutPaths(rt, files)
	if err != nil {
		return &cmd.ErrExitCode{Code: 2, Err: err}
	}
	if len(remaining) != 0 {
		return &cmd.ErrExitCode{Code: 1, Err: fmt.Errorf("merge accepts one working file and its archive")}
	}
	conflict, err := mergeArchive(rt, stdout, progress, opts, working, archive)
	if err != nil {
		var status *cmd.ErrExitCode
		if errors.As(err, &status) {
			return err
		}
		return &cmd.ErrExitCode{Code: 2, Err: err}
	}
	if conflict {
		return &cmd.ErrExitCode{Code: 1}
	}
	return nil
}

func mergeArchive(rt *Runtime, stdout, progress io.Writer, opts mergeOptions, working, archive string) (bool, error) {
	fsys := rt.fs()
	archiveTarget, err := fsys.EvalSymlinks(rt.path(archive))
	if err != nil {
		return false, err
	}
	archiveInfo, err := regularFileInfo(archiveTarget, fsys)
	if err != nil {
		return false, err
	}
	workPath := rt.path(working)
	workingInfo, err := regularFileInfo(workPath, fsys)
	if err != nil {
		return false, &cmd.ErrExitCode{Code: 1, Err: err}
	}
	original, err := fsys.ReadFile(workPath)
	if err != nil {
		return false, &cmd.ErrExitCode{Code: 1, Err: err}
	}
	parsed, archiveContents, err := readCheckoutArchive(fsys, archiveTarget, !opts.print)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", archive, err)
	}
	if archiveHasNoRevisions(parsed) {
		return false, &cmd.ErrExitCode{Code: 1, Err: fmt.Errorf("%s: no revisions present", archive)}
	}
	if opts.base == "$" || opts.incoming == "$" {
		keywords, err := workingRevisionAt(working, string(original))
		if err != nil {
			return false, err
		}
		opts.base = keywords.resolve(opts.base)
		opts.incoming = keywords.resolve(opts.incoming)
	}
	if _, err := fmt.Fprintf(progress, "RCS file: %s\n", archive); err != nil {
		return false, err
	}
	base, err := checkoutComparisonRevision(rt, parsed, archive, opts.base, opts.mode, opts.zone)
	if err != nil {
		return false, err
	}
	incoming, err := checkoutComparisonRevision(rt, parsed, archive, opts.incoming, opts.mode, opts.zone)
	if err != nil {
		return false, err
	}
	if base.Revision == incoming.Revision {
		if opts.print {
			_, err = stdout.Write(original)
		}
		return false, err
	}
	if !opts.print {
		destination, err := checkWorkingFile(fsys, working, workPath, archiveInfo, true)
		if err != nil {
			return false, err
		}
		if destination == nil || !sameFileSnapshot(destination, workingInfo, fsys) {
			return false, fmt.Errorf("%s changed while preparing the update", working)
		}
		if destination.Mode().Perm()&0222 == 0 {
			return false, &cmd.ErrExitCode{Code: 1, Err: fmt.Errorf("write %s: %w", working, os.ErrPermission)}
		}
	}
	suffix := ""
	if opts.print {
		suffix = "; result to stdout"
	}
	if _, err := fmt.Fprintf(progress, "retrieving revision %s\nretrieving revision %s\nMerging differences between %s and %s into %s%s\n",
		base.Revision, incoming.Revision, base.Revision, incoming.Revision, working, suffix); err != nil {
		return false, err
	}
	labels := mergeLabels{working: working, base: base.Revision, incoming: incoming.Revision}
	result, conflict := mergeContents(string(original), base.Content, incoming.Content, labels, opts.showBase)
	if conflict {
		if _, err := fmt.Fprintln(progress, "rcsmerge: warning: conflicts during merge"); err != nil {
			return false, err
		}
	}
	if opts.print {
		_, err := io.WriteString(stdout, result)
		return conflict, err
	}
	if result == string(original) {
		return conflict, nil
	}
	if err := checkUnchangedContents(archiveTarget, archiveInfo, archiveContents, fsys); err != nil {
		return false, err
	}
	return conflict, installMergeResult(fsys, workPath, workingInfo, original, result)
}

func installMergeResult(fsys FileSystem, path string, info os.FileInfo, original []byte, content string) error {
	staged, err := stageContents(fsys, path, info.Mode().Perm(), content)
	if err != nil {
		return fmt.Errorf("stage %s: %w", path, err)
	}
	defer func() { _ = removeStagedFile(staged, fsys) }()
	if err := checkUnchangedContents(path, info, original, fsys); err != nil {
		return err
	}
	if err := replaceStagedFile(staged, path, fsys); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
