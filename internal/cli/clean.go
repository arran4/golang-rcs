package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	rcs "github.com/arran4/golang-rcs"
)

// Clean is a subcommand `gorcs clean` -- Remove unmodified working files
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: (optional value) -r Select a revision or symbolic name
//	unlock: (optional value) -u Unlock the selected revision if owned by the current user
//	preview: (optional value) -n Show what would be removed without changing anything
//	mode: -k Keyword substitution mode for the comparison
//	zone: -z Time zone for keyword dates in the comparison
//	quiet: -q Suppress status output, with an attached revision selector
//	quietRevision: --quiet-revision Select a revision and suppress status output
//	files: ... Working files or RCS archives (defaults to the current directory)
func Clean(rt *Runtime, revision, unlock, preview *string, mode, zone string, quiet bool, quietRevision *string, files ...string) error {
	if quietRevision != nil && *quietRevision == "" {
		return fmt.Errorf("quiet revision must not be empty")
	}
	opts := cleanOptions{user: currentLoggedInUserWithRuntime(rt), mode: mode, unlock: unlock != nil, preview: preview != nil, quiet: quiet}
	if zone != "" {
		location, err := rcs.ParseZone(zone)
		if err != nil {
			return fmt.Errorf("invalid zone %q: %w", zone, err)
		}
		opts.zone = location
	}
	for _, rev := range []*string{revision, unlock, preview, quietRevision} {
		if rev != nil && *rev != "" {
			if opts.revision != "" && opts.revision != *rev {
				return fmt.Errorf("conflicting clean revisions %q and %q", opts.revision, *rev)
			}
			opts.revision = *rev
		}
	}
	return runClean(rt, opts, files)
}

// AttachedCleanQuietRevision recognizes -qREV while preserving short flag groups.
func AttachedCleanQuietRevision(arg, switches, valueFlags string) (string, bool) {
	revision, ok := strings.CutPrefix(arg, "-q")
	if !ok || revision == "" || strings.HasPrefix(revision, "=") {
		return "", false
	}
	for _, flag := range revision {
		if strings.ContainsRune(valueFlags, flag) {
			return "", false
		}
		if !strings.ContainsRune(switches, flag) {
			return revision, true
		}
	}
	return "", false
}

type cleanOptions struct {
	user     string
	revision string
	mode     string
	zone     *time.Location
	unlock   bool
	preview  bool
	quiet    bool
}

func runClean(rt *Runtime, opts cleanOptions, files []string) error {
	if len(files) == 0 {
		dir := rt.Dir
		if dir == "" {
			dir = "."
		}
		entries, err := rt.fs().ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && !strings.HasSuffix(entry.Name(), ",v") {
				files = append(files, entry.Name())
			}
		}
	}
	for len(files) > 0 {
		working, archive, tail, err := checkoutPaths(rt, files)
		if err != nil {
			return err
		}
		files = tail
		if err := cleanFile(rt, opts, working, archive); err != nil {
			return err
		}
	}
	return nil
}

func cleanFile(rt *Runtime, opts cleanOptions, working, archive string) error {
	fsys := rt.fs()
	target, err := fsys.EvalSymlinks(rt.path(archive))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	archiveInfo, err := fsys.Stat(target)
	if err != nil {
		return err
	}
	if !archiveInfo.Mode().IsRegular() {
		return fmt.Errorf("archive %s is not a regular file", archive)
	}
	workPath := rt.path(working)
	workingInfo, err := checkWorkingFile(fsys, working, workPath, archiveInfo, true)
	if err != nil || workingInfo == nil {
		return err
	}

	parsed, original, err := readCheckoutArchive(fsys, target, opts.unlock && !opts.preview)
	if err != nil {
		return fmt.Errorf("parse %s: %w", archive, err)
	}
	source := archive
	if _, isOS := fsys.(osFS); isOS {
		source, err = filepath.Abs(rt.path(archive))
		if err != nil {
			return err
		}
	}
	revision := opts.revision
	if revision == "" {
		revision = parsed.Branch
	}
	mode := opts.mode
	if mode == "" {
		mode = parsed.Expand
	}
	if mode == "" {
		mode = "kv"
	}

	content, err := fsys.ReadFile(workPath)
	if err != nil {
		return err
	}
	matches := func(mode string) (*rcs.COVerdict, bool, error) {
		args := []any{rcs.WithKeywordMode(mode), rcs.WithKeywordSource(source)}
		if opts.zone != nil {
			args = append(args, rcs.WithKeywordZone{Location: opts.zone})
		}
		if revision != "" {
			args = append(args, rcs.WithRevision(revision), rcs.WithRevisionCeiling(true))
		}
		result, err := parsed.Checkout(opts.user, args...)
		if err != nil {
			return nil, false, err
		}
		return result, bytes.Equal(content, []byte(result.Content)), nil
	}
	result, unchanged, err := matches(mode)
	if err != nil {
		return fmt.Errorf("compare checkout of %s: %w", archive, err)
	}

	unlock := false
	for _, entry := range parsed.Locks {
		if entry.Revision == result.Revision {
			if !opts.unlock || entry.User != opts.user {
				return nil
			}
			unlock = true
		}
	}
	if !unchanged && unlock && mode == "kv" {
		_, unchanged, err = matches("kvl")
		if err != nil {
			return err
		}
	}
	if !unchanged {
		return nil
	}

	if !opts.preview {
		remove := func() error {
			if err := checkUnchanged(workPath, workingInfo, fsys); err != nil {
				return err
			}
			return fsys.Remove(workPath)
		}
		if err := checkUnchanged(target, archiveInfo, fsys); err != nil {
			return err
		}
		if unlock {
			parsed.ClearLock(opts.user, result.Revision)
			err = commitCheckout(fsys, target, archiveInfo, original, parsed.String(), remove)
		} else {
			err = remove()
		}
		if err != nil {
			return fmt.Errorf("clean %s: %w", working, err)
		}
	}
	if !opts.quiet {
		out := rt.stdout()
		if unlock {
			if _, err := fmt.Fprintf(out, "rcs -u%s %s\n", result.Revision, archive); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintf(out, "rm -f %s\n", working)
		return err
	}
	return nil
}
