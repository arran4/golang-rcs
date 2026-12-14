package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

type COVerdict struct {
	File          string
	RCSFile       string
	Revision      string
	FileModified  bool
	LockSet       bool
	LockCleared   bool
	CheckedOutLen int
}

type checkoutOptions struct {
	revision string
	lock     rcs.WithLock
	user     string
	force    bool
	quiet    bool
	print    bool
	date     string
	state    string
	zone     string
	mode     string
	native   bool
}

// CheckoutCommand is a subcommand `gorcs co` -- Check out an RCS revision
// Aliases: checkout
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: -r Select a revision or symbolic name
//	lock: (optional value) -l Lock the selected revision
//	unlock: (optional value) -u Unlock the selected revision
//	printRevision: (optional value) -p Print the revision to stdout
//	user: -w User for lock operations
//	forceRevision: (optional value) -f Replace a writable working file, optionally selecting a revision
//	force: --force Replace a writable working file
//	quiet: -q --quiet Suppress status output
//	state: -s Select revisions with this state
//	date: -d Select the most recent revision at or before this date
//	zone: -z Time zone for dates and keyword substitutions
//	mode: -k Keyword mode (kv, kvl, k, o, b, or v)
//	files: ... Working files or RCS archives
func CheckoutCommand(rt *Runtime, revision string, lock, unlock, printRevision *string, user string, forceRevision *string, force, quiet bool, date, zone, mode, state string, files ...string) error {
	opts := checkoutOptions{
		revision: revision, user: user, force: force || forceRevision != nil, quiet: quiet, print: printRevision != nil,
		date: date, zone: zone, mode: mode, state: state, native: true,
	}
	if lock != nil && unlock != nil {
		return fmt.Errorf("cannot combine -l and -u")
	}
	if lock != nil {
		opts.lock = rcs.WithSetLock
	}
	if unlock != nil {
		opts.lock = rcs.WithClearLock
	}
	for _, rev := range []*string{lock, unlock, printRevision, forceRevision} {
		if rev != nil && *rev != "" {
			if opts.revision != "" && opts.revision != *rev {
				return fmt.Errorf("conflicting checkout revisions %q and %q", opts.revision, *rev)
			}
			opts.revision = *rev
		}
	}
	return runCheckout(rt, opts, files)
}

// Co is the internal entry point used by existing callers. It retains raw
// content and permits replacing a writable file, as before.
func Co(revision string, lock, unlock bool, user string, quiet bool, checkoutDate, checkoutZone string, files ...string) error {
	if lock && unlock {
		return fmt.Errorf("cannot combine -l and -u")
	}
	opts := checkoutOptions{
		revision: revision, user: user, quiet: quiet, force: true,
		date: checkoutDate, zone: checkoutZone,
	}
	if lock {
		opts.lock = rcs.WithSetLock
	}
	if unlock {
		opts.lock = rcs.WithClearLock
	}
	return runCheckout(nil, opts, files)
}

func runCheckout(rt *Runtime, opts checkoutOptions, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	if opts.user == "" {
		opts.user = currentLoggedInUserWithRuntime(rt)
	}
	for len(files) > 0 {
		working, archive, tail, err := checkoutPaths(rt, files)
		if err != nil {
			return err
		}
		files = tail
		result, err := checkoutFile(rt, opts, working, archive)
		if err != nil {
			return err
		}
		if !opts.quiet && !opts.print {
			_, _ = fmt.Fprintf(rt.stdout(), "co %s: rev=%s bytes=%d lock-set=%t lock-cleared=%t rcs-updated=%t\n",
				filepath.Base(result.File), result.Revision, result.CheckedOutLen,
				result.LockSet, result.LockCleared, result.FileModified)
		}
	}
	return nil
}

func checkoutPaths(rt *Runtime, files []string) (working, archive string, tail []string, err error) {
	fsys := rt.fs()
	first := files[0]
	firstArchive := isCheckoutArchive(first)
	if len(files) > 1 && firstArchive != isCheckoutArchive(files[1]) {
		archive, working := first, files[1]
		if !firstArchive {
			archive, working = working, archive
		}
		if strings.TrimSuffix(filepath.Base(archive), ",v") == filepath.Base(working) {
			return working, archive, files[2:], nil
		}
	}
	if firstArchive {
		return strings.TrimSuffix(filepath.Base(first), ",v"), first, files[1:], nil
	}
	base := filepath.Base(first)
	rcsDir := filepath.Join(filepath.Dir(first), "RCS")
	sidecar := first + ",v"
	// GNU RCS tries the suffixed locations before the suffixless archive.
	for _, candidate := range []string{filepath.Join(rcsDir, base+",v"), sidecar, filepath.Join(rcsDir, base)} {
		_, err := fsys.Lstat(rt.path(candidate))
		if err == nil {
			return first, candidate, files[1:], nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", "", nil, fmt.Errorf("access %s: %w", candidate, err)
		}
	}
	return first, sidecar, files[1:], nil
}

func isCheckoutArchive(path string) bool {
	unqualified := path[len(filepath.VolumeName(path)):]
	return strings.HasSuffix(path, ",v") || strings.Contains("/"+filepath.ToSlash(unqualified), "/RCS/")
}

func checkoutFile(rt *Runtime, opts checkoutOptions, working, archive string) (COVerdict, error) {
	fsys := rt.fs()
	target, err := fsys.EvalSymlinks(rt.path(archive))
	if err != nil {
		return COVerdict{}, fmt.Errorf("open %s: %w", archive, err)
	}
	archiveInfo, err := fsys.Stat(target)
	if err != nil {
		return COVerdict{}, fmt.Errorf("stat %s: %w", archive, err)
	}
	if !archiveInfo.Mode().IsRegular() {
		return COVerdict{}, fmt.Errorf("archive %s is not a regular file", archive)
	}

	var workingInfo os.FileInfo
	workPath := rt.path(working)
	if !opts.print {
		workingInfo, err = checkWorkingFile(fsys, working, workPath, archiveInfo, opts.force)
		if err != nil {
			return COVerdict{}, err
		}
	}
	parsed, original, err := readCheckoutArchive(fsys, target, opts.lock != rcs.WithNoLockChange)
	if err != nil {
		return COVerdict{}, fmt.Errorf("parse %s: %w", archive, err)
	}
	if opts.native && opts.revision == "" {
		opts.revision = parsed.Branch
	}
	ops, err := opts.checkoutArgs(rt, archive, parsed.Expand)
	if err != nil {
		return COVerdict{}, err
	}
	// Inspect locks before Checkout mutates its in-memory copy.
	var otherLocks []*rcs.Lock
	if opts.lock == rcs.WithSetLock || (opts.native && opts.lock == rcs.WithClearLock) {
		for _, entry := range parsed.Locks {
			if entry.User != opts.user {
				otherLocks = append(otherLocks, entry)
			}
		}
	}
	verdict, err := parsed.Checkout(opts.user, ops...)
	if err != nil {
		return COVerdict{}, fmt.Errorf("co %s: %w", archive, err)
	}
	for _, entry := range otherLocks {
		if entry.Revision == verdict.Revision {
			return COVerdict{}, fmt.Errorf("revision %s is already locked by %s", entry.Revision, entry.User)
		}
	}

	var install func() error
	if opts.print {
		install = func() error {
			_, err := io.WriteString(rt.stdout(), verdict.Content)
			return err
		}
	} else {
		mode := archiveInfo.Mode().Perm() &^ 0222
		valueOnly := opts.mode == "v" || (opts.mode == "" && parsed.Expand == "v")
		writable := isLockedBy(parsed, opts.user, verdict.Revision)
		if opts.native {
			writable = !parsed.Strict || opts.lock == rcs.WithSetLock
		}
		if !valueOnly && writable {
			mode |= 0200
		}
		if workingInfo == nil {
			install = func() error {
				return installNewWorkingFile(fsys, workPath, verdict.Content, mode)
			}
		} else {
			staged, err := stageContents(fsys, workPath, mode, verdict.Content)
			if err != nil {
				return COVerdict{}, fmt.Errorf("stage %s: %w", working, err)
			}
			defer func() { _ = removeStagedFile(staged, fsys) }()
			install = func() error {
				if err := checkUnchanged(workPath, workingInfo, fsys); err != nil {
					return err
				}
				return replaceStagedFile(staged, workPath, fsys)
			}
		}
	}
	if err := checkUnchanged(target, archiveInfo, fsys); err != nil {
		return COVerdict{}, err
	}
	if verdict.FileModified {
		err = commitCheckout(fsys, target, archiveInfo, original, parsed.String(), install)
	} else {
		err = install()
	}
	if err != nil {
		return COVerdict{}, fmt.Errorf("write checkout %s: %w", working, err)
	}
	return COVerdict{
		File: working, RCSFile: archive, Revision: verdict.Revision,
		FileModified: verdict.FileModified, LockSet: verdict.LockSet,
		LockCleared: verdict.LockCleared, CheckedOutLen: len(verdict.Content),
	}, nil
}

func installNewWorkingFile(fsys FileSystem, destination, content string, mode os.FileMode) error {
	file, err := fsys.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(file, content)
	err = errors.Join(writeErr, file.Close())
	if err == nil {
		err = fsys.Chmod(destination, mode)
	}
	if err != nil {
		return errors.Join(err, removeStagedFile(destination, fsys))
	}
	return nil
}

func checkWorkingFile(fsys FileSystem, working, workPath string, archiveInfo os.FileInfo, force bool) (os.FileInfo, error) {
	info, err := fsys.Lstat(workPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", working, err)
	}
	_, isOS := fsys.(osFS)
	if !info.Mode().IsRegular() || (isOS && os.SameFile(info, archiveInfo)) {
		return nil, fmt.Errorf("refusing to replace %s: not a separate regular working file", working)
	}
	if !force && info.Mode().Perm()&0222 != 0 {
		return nil, fmt.Errorf("writable %s exists; use -f to replace it", working)
	}
	return info, nil
}

func readCheckoutArchive(fsys FileSystem, path string, saveOriginal bool) (*rcs.File, []byte, error) {
	if saveOriginal {
		content, err := fsys.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		parsed, err := rcs.ParseFile(bytes.NewReader(content))
		return parsed, content, err
	}
	input, err := fsys.Open(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := rcs.ParseFile(input)
	return parsed, nil, errors.Join(err, input.Close())
}

func (opts checkoutOptions) checkoutArgs(rt *Runtime, archive, archiveMode string) ([]any, error) {
	ops := []any{opts.lock}
	if opts.revision != "" {
		ops = append(ops, rcs.WithRevision(opts.revision))
	}
	zone, err := rcs.ParseZone(opts.zone)
	if err != nil {
		return nil, fmt.Errorf("invalid zone %q: %w", opts.zone, err)
	}
	if opts.state != "" {
		ops = append(ops, rcs.WithState(opts.state))
	}
	if opts.date != "" {
		date, err := rcs.ParseDate(opts.date, rt.now(), zone)
		if err != nil {
			return nil, fmt.Errorf("invalid date %q: %w", opts.date, err)
		}
		ops = append(ops, rcs.WithDate(date))
	}
	if opts.native {
		source := archive
		if _, isOS := rt.fs().(osFS); isOS {
			source, err = filepath.Abs(rt.path(archive))
			if err != nil {
				return nil, err
			}
		}
		mode := opts.mode
		if mode == "" {
			mode = archiveMode
		}
		ops = append(ops, rcs.WithRevisionCeiling(true), rcs.WithKeywordMode(mode), rcs.WithKeywordSource(source))
		if opts.zone != "" {
			ops = append(ops, rcs.WithKeywordZone{Location: zone})
		}
	}
	return ops, nil
}

func checkoutComparisonRevision(rt *Runtime, file *rcs.File, archive, revision, mode, zone string) (*rcs.COVerdict, error) {
	if revision == "" {
		revision = file.Branch
	}
	checkout := checkoutOptions{native: true, revision: revision, mode: mode, zone: zone}
	operations, err := checkout.checkoutArgs(rt, archive, file.Expand)
	if err != nil {
		return nil, err
	}
	result, err := file.Checkout("", operations...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", archive, err)
	}
	return result, nil
}

func stageContents(fsys FileSystem, path string, mode os.FileMode, content string) (string, error) {
	return stageFile(path, mode, func(w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}, fsys)
}

func commitCheckout(fsys FileSystem, archive string, previous os.FileInfo, original []byte, updated string, install func() error) error {
	mode := previous.Mode().Perm()
	pending, err := stageContents(fsys, archive, mode, updated)
	if err != nil {
		return err
	}
	defer func() { _ = removeStagedFile(pending, fsys) }()
	backup, err := stageFile(archive, mode, func(w io.Writer) error {
		_, err := w.Write(original)
		return err
	}, fsys)
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			_ = removeStagedFile(backup, fsys)
		}
	}()
	if err := checkUnchanged(archive, previous, fsys); err != nil {
		return err
	}
	if err := replaceStagedFile(pending, archive, fsys); err != nil {
		return err
	}
	if err := install(); err != nil {
		current, readErr := fsys.ReadFile(archive)
		if readErr != nil || string(current) != updated {
			keepBackup = true
			return errors.Join(err, readErr, fmt.Errorf("archive changed during checkout; original kept at %s", backup))
		}
		if restoreErr := replaceStagedFile(backup, archive, fsys); restoreErr != nil {
			keepBackup = true
			return errors.Join(err, fmt.Errorf("restore archive from %s: %w", backup, restoreErr))
		}
		return err
	}
	return nil
}

func isLockedBy(f *rcs.File, user, revision string) bool {
	for _, l := range f.Locks {
		if l.User == user && l.Revision == revision {
			return true
		}
	}
	return false
}

func currentLoggedInUser() string {
	return currentLoggedInUserWithRuntime(nil)
}

func currentLoggedInUserWithRuntime(rt *Runtime) string {
	if u := strings.TrimSpace(rt.getenv("USER")); u != "" {
		return u
	}
	if u := strings.TrimSpace(rt.getenv("USERNAME")); u != "" {
		return u
	}
	return "unknown"
}
