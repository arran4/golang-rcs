package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/checkout"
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
	revision            string
	lock                rcs.WithLock
	user                string
	force               bool
	quiet               bool
	print               bool
	date                time.Time
	state               string
	zone                *time.Location
	mode                string
	mtime               bool
	preserveArchiveTime bool
	native              bool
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
//	mtimeRevision: (optional value) -M Set the working file modification time to the selected revision
//	preserveArchiveTime: -T Preserve the archive modification time
//	quiet: -q --quiet Suppress status output
//	state: -s Select revisions with this state
//	date: -d Select the most recent revision at or before this date
//	zone: -z Time zone for dates and keyword substitutions
//	mode: -k Keyword mode (kv, kvl, k, o, b, or v)
//	files: ... Working files or RCS archives
func CheckoutCommand(rt *Runtime, revision string, lock, unlock, printRevision *string, user string, forceRevision *string, force bool, mtimeRevision *string, preserveArchiveTime, quiet bool, date, zone, mode, state string, files ...string) error {
	if err := validateKeywordMode(mode); err != nil {
		return err
	}
	opts := checkoutOptions{
		revision: revision, user: user, force: force || forceRevision != nil, quiet: quiet, print: printRevision != nil,
		mode: mode, state: state, mtime: mtimeRevision != nil, preserveArchiveTime: preserveArchiveTime, native: true,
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
	for _, rev := range []*string{lock, unlock, printRevision, forceRevision, mtimeRevision} {
		if rev != nil && *rev != "" {
			if opts.revision != "" && opts.revision != *rev {
				return fmt.Errorf("conflicting checkout revisions %q and %q", opts.revision, *rev)
			}
			opts.revision = *rev
		}
	}
	if err := opts.setTimeSelectors(rt, date, zone); err != nil {
		return err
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
	}
	if lock {
		opts.lock = rcs.WithSetLock
	}
	if unlock {
		opts.lock = rcs.WithClearLock
	}
	if err := opts.setTimeSelectors(nil, checkoutDate, checkoutZone); err != nil {
		return err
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
	var failures []error
	for len(files) > 0 {
		working, archive, tail, err := checkoutPaths(rt, files)
		var result COVerdict
		if err == nil {
			result, err = checkoutFile(rt, opts, working, archive)
		}
		files = tail
		if err != nil {
			if !opts.native {
				return err
			}
			failures = append(failures, err)
			var refused *checkout.Refusal
			if !errors.As(err, &refused) {
				break
			}
			continue
		}
		if !opts.quiet && !opts.print {
			_, _ = fmt.Fprintf(rt.stdout(), "co %s: rev=%s bytes=%d lock-set=%t lock-cleared=%t rcs-updated=%t\n",
				filepath.Base(result.File), result.Revision, result.CheckedOutLen,
				result.LockSet, result.LockCleared, result.FileModified)
		}
	}
	return errors.Join(failures...)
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
			return "", "", files[1:], &checkout.Refusal{Err: fmt.Errorf("access %s: %w", candidate, err)}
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
		return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("open %s: %w", archive, err)}
	}
	archiveInfo, err := fsys.Stat(target)
	if err != nil {
		return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("stat %s: %w", archive, err)}
	}
	if !archiveInfo.Mode().IsRegular() {
		return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("archive %s is not a regular file", archive)}
	}

	var workingInfo os.FileInfo
	var workingErr error
	workPath := rt.path(working)
	if !opts.print {
		workingInfo, workingErr = checkWorkingFile(fsys, working, workPath, archiveInfo, opts.force)
		if workingErr != nil && !opts.native {
			return COVerdict{}, workingErr
		}
	}
	parsed, original, err := readCheckoutArchive(fsys, target, opts.lock != rcs.WithNoLockChange)
	if err != nil {
		return COVerdict{}, fmt.Errorf("parse %s: %w", archive, err)
	}
	// A malformed archive aborts the batch even if its working file is protected.
	if workingErr != nil {
		return COVerdict{}, workingErr
	}
	empty := opts.native && archiveHasNoRevisions(parsed)
	fromWorking := opts.native && !empty && opts.revision == "$"
	if opts.print && fromWorking {
		if opts.lock == rcs.WithNoLockChange {
			workingInfo, err = regularFileInfo(workPath, fsys)
		} else {
			workingInfo, err = checkWorkingFile(fsys, working, workPath, archiveInfo, true)
		}
		if err != nil {
			return COVerdict{}, &checkout.Refusal{Err: err}
		}
	}

	var existing fileContentsSnapshot
	switch {
	case fromWorking:
		if workingInfo == nil {
			return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("read %s: %w", working, os.ErrNotExist)}
		}
		content, err := fsys.ReadFile(workPath)
		if err != nil {
			return COVerdict{}, &checkout.Refusal{Err: err}
		}
		keywords, err := workingRevisionAt(working, string(content))
		if err != nil {
			return COVerdict{}, &checkout.Refusal{Err: err}
		}
		opts.revision = keywords.revision
		if !opts.print || opts.lock != rcs.WithNoLockChange {
			digest := sha256.Sum256(content)
			existing = fileContentsSnapshot{info: workingInfo, digest: &digest}
		}
	case workingInfo != nil:
		existing, err = captureFileContents(workPath, workingInfo, fsys)
		if err != nil {
			return COVerdict{}, fmt.Errorf("read working file %s: %w", working, err)
		}
	}
	if opts.native && !empty && opts.lock != rcs.WithNoLockChange {
		locked, err := soleOwnedLock(parsed, opts.user)
		if err != nil {
			return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("co %s: %w", archive, err)}
		}
		if opts.revision == "" {
			opts.revision = locked
		}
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
	var verdict *rcs.COVerdict
	if empty {
		verdict = &rcs.COVerdict{}
		if opts.mode == "" {
			if err := validateKeywordMode(parsed.Expand); err != nil {
				return COVerdict{}, err
			}
		}
	} else {
		verdict, err = parsed.Checkout(opts.user, ops...)
		if err != nil {
			return COVerdict{}, fmt.Errorf("co %s: %w", archive, err)
		}
	}
	for _, entry := range otherLocks {
		if entry.Revision == verdict.Revision {
			return COVerdict{}, &checkout.Refusal{Err: fmt.Errorf("co %s: revision %s is already locked by %s", archive, entry.Revision, entry.User)}
		}
	}
	var updated []byte
	archiveModified := false
	if verdict.FileModified {
		var edit any = rcs.UnlockRevision{User: opts.user, Revision: verdict.Revision}
		if opts.lock == rcs.WithSetLock {
			edit = rcs.LockRevision{User: opts.user, Revision: verdict.Revision, KeepExisting: opts.native}
		}
		updated, err = rcs.EditArchiveLocks(original, edit)
		if err != nil {
			return COVerdict{}, fmt.Errorf("edit locks in %s: %w", archive, err)
		}
		archiveModified = !bytes.Equal(original, updated)
	}

	var install func() error
	if opts.print {
		install = func() error {
			if fromWorking && archiveModified {
				if err := existing.recheck(workPath, fsys); err != nil {
					return err
				}
			}
			_, err := io.WriteString(rt.stdout(), verdict.Content)
			return err
		}
	} else {
		var modified []time.Time
		if opts.mtime && !empty {
			index := slices.IndexFunc(parsed.RevisionHeads, func(head *rcs.RevisionHead) bool {
				return head.Revision.String() == verdict.Revision
			})
			if index < 0 {
				return COVerdict{}, fmt.Errorf("%s: missing metadata for revision %s", archive, verdict.Revision)
			}
			stamp, err := parsed.RevisionHeads[index].Date.DateTime()
			if err != nil {
				return COVerdict{}, fmt.Errorf("%s: parse date for revision %s: %w", archive, verdict.Revision, err)
			}
			modified = append(modified, stamp)
		}
		mode := archiveInfo.Mode().Perm() &^ 0222
		valueOnly := !empty && (opts.mode == "v" || (opts.mode == "" && parsed.Expand == "v"))
		writable := isLockedBy(parsed, opts.user, verdict.Revision)
		if opts.native {
			writable = !parsed.Strict || opts.lock == rcs.WithSetLock
		}
		if !valueOnly && writable {
			mode |= 0200
		}
		if existing.info == nil {
			install = func() error {
				return installNewWorkingFile(fsys, workPath, verdict.Content, mode, modified...)
			}
		} else {
			staged, err := stageContents(fsys, workPath, mode, verdict.Content, modified...)
			if err != nil {
				return COVerdict{}, fmt.Errorf("stage %s: %w", working, err)
			}
			defer func() { _ = removeStagedFile(staged, fsys) }()
			install = func() error {
				return installExistingWorkingFile(fsys, staged, workPath, existing)
			}
		}
	}
	if err := checkUnchanged(target, archiveInfo, fsys); err != nil {
		return COVerdict{}, err
	}
	if archiveModified {
		err = commitCheckout(fsys, target, archiveInfo, original, updated, opts.preserveArchiveTime, install)
	} else {
		err = install()
	}
	if err != nil {
		return COVerdict{}, fmt.Errorf("write checkout %s: %w", working, err)
	}
	return COVerdict{
		File: working, RCSFile: archive, Revision: verdict.Revision,
		FileModified: archiveModified, LockSet: archiveModified && verdict.LockSet,
		LockCleared: archiveModified && verdict.LockCleared, CheckedOutLen: len(verdict.Content),
	}, nil
}

func installExistingWorkingFile(fsys FileSystem, staged, working string, existing fileContentsSnapshot) error {
	if err := existing.recheck(working, fsys); err != nil {
		return err
	}
	return replaceStagedFile(staged, working, fsys)
}

func installNewWorkingFile(fsys FileSystem, destination, content string, mode os.FileMode, modified ...time.Time) error {
	file, err := fsys.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(file, content)
	err = errors.Join(writeErr, file.Close())
	if err == nil && len(modified) != 0 {
		err = fsys.Chtimes(destination, time.Time{}, modified[0])
	}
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
		return nil, &checkout.Refusal{Err: fmt.Errorf("refusing to replace %s: not a separate regular working file", working)}
	}
	if !force && info.Mode().Perm()&0222 != 0 {
		return nil, &checkout.Refusal{Err: fmt.Errorf("writable %s exists; use -f to replace it", working)}
	}
	return info, nil
}

func readCheckoutArchive(fsys FileSystem, path string, saveOriginal bool) (*rcs.File, []byte, error) {
	if saveOriginal {
		content, err := fsys.ReadFile(path)
		if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
			return nil, nil, &checkout.Refusal{Err: err}
		}
		if err != nil {
			return nil, nil, err
		}
		parsed, err := rcs.ParseFile(bytes.NewReader(content))
		return parsed, content, err
	}
	input, err := fsys.Open(path)
	if err != nil {
		return nil, nil, &checkout.Refusal{Err: err}
	}
	parsed, err := rcs.ParseFile(input)
	return parsed, nil, errors.Join(err, input.Close())
}

func archiveHasNoRevisions(file *rcs.File) bool {
	return file.Head == "" && len(file.RevisionHeads) == 0 && len(file.RevisionContents) == 0
}

func validateKeywordMode(mode string) error {
	switch mode {
	case "", "kv", "kvl", "k", "o", "b", "v":
		return nil
	default:
		return fmt.Errorf("unknown keyword mode %q", mode)
	}
}

func (opts *checkoutOptions) setTimeSelectors(rt *Runtime, date, zone string) error {
	if zone != "" {
		location, err := rcs.ParseZone(zone)
		if err != nil {
			return fmt.Errorf("invalid zone %q: %w", zone, err)
		}
		opts.zone = location
	}
	if date != "" {
		limit, err := rcs.ParseDate(date, rt.now(), opts.zone)
		if err != nil {
			return fmt.Errorf("invalid date %q: %w", date, err)
		}
		opts.date = limit
	}
	return nil
}

func (opts checkoutOptions) checkoutArgs(rt *Runtime, archive, archiveMode string) ([]any, error) {
	ops := []any{opts.lock}
	if opts.revision != "" {
		ops = append(ops, rcs.WithRevision(opts.revision))
	}
	if opts.state != "" {
		ops = append(ops, rcs.WithState(opts.state))
	}
	if !opts.date.IsZero() {
		ops = append(ops, rcs.WithDate(opts.date))
	}
	if opts.native {
		source := archive
		if _, isOS := rt.fs().(osFS); isOS {
			var err error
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
		if opts.zone != nil {
			ops = append(ops, rcs.WithKeywordZone{Location: opts.zone})
		}
	}
	return ops, nil
}

func checkoutComparisonRevision(rt *Runtime, file *rcs.File, archive, revision, mode, zone string) (*rcs.COVerdict, error) {
	if revision == "" {
		revision = file.Branch
	}
	checkout := checkoutOptions{native: true, revision: revision, mode: mode}
	if err := checkout.setTimeSelectors(rt, "", zone); err != nil {
		return nil, err
	}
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

func stageContents(fsys FileSystem, path string, mode os.FileMode, content string, modified ...time.Time) (string, error) {
	ops := []any{fsys}
	if len(modified) != 0 {
		ops = append(ops, withModTime{mtime: modified[0]})
	}
	return stageFile(path, mode, func(w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}, ops...)
}

func commitCheckout(fsys FileSystem, archive string, previous os.FileInfo, original, updated []byte, preserveArchiveTime bool, install func() error) error {
	mode := previous.Mode().Perm()
	stageOps := []any{fsys}
	if preserveArchiveTime {
		stageOps = append(stageOps, withModTime{mtime: previous.ModTime()})
	}
	stageArchive := func(content []byte) (string, error) {
		return stageFile(archive, mode, func(w io.Writer) error {
			_, err := w.Write(content)
			return err
		}, stageOps...)
	}
	pending, err := stageArchive(updated)
	if err != nil {
		// A denied open refuses the lock before any output is written.
		var pathErr *os.PathError
		if errors.As(err, &pathErr) && pathErr.Op == "open" && errors.Is(pathErr, os.ErrPermission) {
			return &checkout.Refusal{Err: err}
		}
		return err
	}
	defer func() { _ = removeStagedFile(pending, fsys) }()
	backup, err := stageArchive(original)
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			_ = removeStagedFile(backup, fsys)
		}
	}()
	if err := checkUnchangedContents(archive, previous, original, fsys); err != nil {
		return err
	}
	if err := replaceStagedFile(pending, archive, fsys); err != nil {
		return err
	}
	if err := install(); err != nil {
		current, readErr := fsys.ReadFile(archive)
		if readErr != nil || !bytes.Equal(current, updated) {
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

func soleOwnedLock(f *rcs.File, user string) (string, error) {
	revision := ""
	for _, lock := range f.Locks {
		if lock.User != user {
			continue
		}
		if revision != "" {
			return "", fmt.Errorf("multiple revisions locked by %s", user)
		}
		revision = lock.Revision
	}
	return revision, nil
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
