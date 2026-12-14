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

type CIVerdict struct {
	File            string
	RCSFile         string
	Revision        string
	FileModified    bool
	LockSet         bool
	LockCleared     bool
	Created         bool
	AppendedNewline bool
}

// CiDisposition controls what happens to the working file after checkin.
type CiDisposition int

const (
	CiRemove CiDisposition = iota // default: remove working file
	CiLock                        // -l: keep writable (locked)
	CiUnlock                      // -u: keep read-only (unlocked)
)

// Ci performs checkin operations over one or more working files.
//
// Flags:
//
//	revision: -r explicit revision number
//	disposition: CiRemove (default), CiLock (-l), CiUnlock (-u)
//	user: -w override author
//	quiet: -q suppress status output
//	message: -m log message
//	force: -f force even if unchanged
//	state: -s set revision state
//	date: -d override checkin date
//	zone: -z zone for date parsing
//	files: ... List of working files to process
func Ci(revision string, disposition CiDisposition, user string, quiet bool,
	message string, force bool, state string, ciDate, ciZone string,
	files ...string) error {
	return ciWithRuntime(nil, revision, disposition, user, quiet, message, force, state, ciDate, ciZone, files...)
}

func ciWithRuntime(rt *Runtime, revision string, disposition CiDisposition, user string, quiet bool,
	message string, force bool, state string, ciDate, ciZone string,
	files ...string) error {

	if user == "" {
		user = currentLoggedInUserWithRuntime(rt)
	}
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	stdout := rt.stdout()
	stderr := rt.stderr()
	for _, file := range files {
		result, err := ciFile(rt, revision, disposition, user, quiet, message, force, state, ciDate, ciZone, file)
		if err != nil {
			return err
		}
		if result.AppendedNewline {
			_, _ = fmt.Fprintf(stderr, "gorcs: %s: warning: file did not end with a newline; one was appended\n",
				filepath.Base(result.File))
		}
		if !quiet {
			if result.Created {
				_, _ = fmt.Fprintf(stdout, "%s  <--  %s\ninitial revision: %s\n",
					filepath.Base(result.RCSFile),
					filepath.Base(result.File),
					result.Revision,
				)
			} else {
				_, _ = fmt.Fprintf(stdout, "%s  <--  %s\nnew revision: %s\n",
					filepath.Base(result.RCSFile),
					filepath.Base(result.File),
					result.Revision,
				)
			}
			_, _ = fmt.Fprintf(stdout, "done\n")
		}
	}
	return nil
}

func ciFile(rt *Runtime, revision string, disposition CiDisposition, user string, quiet bool,
	message string, force bool, state string, ciDate, ciZone string,
	workingFile string) (CIVerdict, error) {

	fsys := rt.fs()

	// Determine RCS archive path.
	rcsFile := workingFile
	if strings.HasSuffix(rcsFile, ",v") {
		// Argument is the archive — derive working file.
		workingFile = strings.TrimSuffix(rcsFile, ",v")
	} else {
		rcsFile += ",v"
	}
	workPath := rt.path(workingFile)
	rcsPath := rt.path(rcsFile)

	// Read working file content.
	content, err := fsys.ReadFile(workPath)
	if err != nil {
		return CIVerdict{}, fmt.Errorf("read %s: %w", workingFile, err)
	}
	text := string(content)

	// Capture the working file's mode so the checkin can preserve its base
	// permissions (execute/group/other bits) and toggle only the write bits,
	// instead of forcing 0644/0444.
	workingPerm := os.FileMode(0644)
	if wfInfo, statErr := fsys.Stat(workPath); statErr == nil {
		workingPerm = wfInfo.Mode().Perm()
	}

	// Parse existing archive, or create new file.
	var parsed *rcs.File
	initial := false
	target := rcsPath
	var archiveInfo os.FileInfo
	var original []byte
	resolved, err := fsys.EvalSymlinks(rcsPath)
	switch {
	case err == nil:
		target = resolved
		archiveInfo, err = fsys.Stat(target)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("stat %s: %w", rcsFile, err)
		}
		if !archiveInfo.Mode().IsRegular() {
			return CIVerdict{}, fmt.Errorf("%s is not a regular file", rcsFile)
		}
		original, err = fsys.ReadFile(target)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("read %s: %w", rcsFile, err)
		}
		parsed, err = rcs.ParseFile(bytes.NewReader(original))
		if err != nil {
			return CIVerdict{}, fmt.Errorf("parse %s: %w", rcsFile, err)
		}
	case errors.Is(err, os.ErrNotExist):
		if _, lerr := fsys.Lstat(rcsPath); lerr == nil {
			return CIVerdict{}, fmt.Errorf("%s is a dangling symlink", rcsFile)
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return CIVerdict{}, fmt.Errorf("stat %s: %w", rcsFile, lerr)
		}
		parsed = rcs.NewFile()
		initial = true
	default:
		return CIVerdict{}, fmt.Errorf("resolve %s: %w", rcsFile, err)
	}

	// Build checkin options.
	ops := make([]any, 0, 6)
	if revision != "" {
		ops = append(ops, rcs.WithRevision(revision))
	}
	if ciDate != "" {
		zone, err := rcs.ParseZone(ciZone)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("invalid zone %q: %w", ciZone, err)
		}
		t, err := rcs.ParseDate(ciDate, rt.now(), zone)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("invalid date %q: %w", ciDate, err)
		}
		ops = append(ops, rcs.WithDate(t))
	}
	if force {
		ops = append(ops, rcs.WithForce{})
	}
	if state != "" {
		ops = append(ops, rcs.WithState(state))
	}
	if initial {
		ops = append(ops, rcs.WithInitial{})
	}
	switch disposition {
	case CiLock:
		ops = append(ops, rcs.WithSetLock)
	case CiUnlock:
		ops = append(ops, rcs.WithClearLock)
	}

	verdict, err := parsed.Checkin(user, message, text, ops...)
	if err != nil {
		return CIVerdict{}, fmt.Errorf("ci %s: %w", workingFile, err)
	}

	// Stage the updated archive before replacing the original so write failures
	// (e.g. RLIMIT_FSIZE or ENOSPC) cannot truncate or corrupt the archive.
	basePerm := workingPerm
	if archiveInfo != nil {
		basePerm = archiveInfo.Mode().Perm()
	}
	archiveRO := basePerm &^ 0222
	updated := []byte(parsed.String())
	if err := commitCheckinArchive(fsys, target, archiveInfo, original, updated, archiveRO, func() error {
		return applyCiDisposition(fsys, workingFile, workPath, workingPerm, disposition)
	}); err != nil {
		return CIVerdict{}, err
	}

	return CIVerdict{
		File:            workingFile,
		RCSFile:         rcsFile,
		Revision:        verdict.Revision,
		FileModified:    verdict.FileModified,
		LockSet:         verdict.LockSet,
		LockCleared:     verdict.LockCleared,
		Created:         verdict.Created,
		AppendedNewline: verdict.AppendedNewline,
	}, nil
}

func commitCheckinArchive(fsys FileSystem, target string, previous os.FileInfo, original, updated []byte, mode os.FileMode, applyWorking func() error) error {
	pending, err := stageFile(target, mode, func(w io.Writer) error {
		_, err := w.Write(updated)
		return err
	}, fsys)
	if err != nil {
		return fmt.Errorf("stage %s: %w", target, err)
	}
	defer func() { _ = removeStagedFile(pending, fsys) }()

	var backup string
	keepBackup := false
	if previous != nil {
		backup, err = stageFile(target, mode, func(w io.Writer) error {
			_, err := w.Write(original)
			return err
		}, fsys)
		if err != nil {
			return fmt.Errorf("stage backup %s: %w", target, err)
		}
		defer func() {
			if !keepBackup {
				_ = removeStagedFile(backup, fsys)
			}
		}()
		if err := checkUnchangedContents(target, previous, original, fsys); err != nil {
			return err
		}
	} else if _, err := fsys.Lstat(target); err == nil {
		return fmt.Errorf("%s already exists", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("recheck %s: %w", target, err)
	}

	if err := replaceStagedFile(pending, target, fsys); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	if err := applyWorking(); err != nil {
		if previous == nil {
			return errors.Join(err, removeStagedFile(target, fsys))
		}
		restoreErr := replaceStagedFile(backup, target, fsys)
		if restoreErr != nil {
			keepBackup = true
		}
		return errors.Join(err, restoreErr)
	}
	return nil
}

func applyCiDisposition(fsys FileSystem, workingFile, workPath string, workingPerm os.FileMode, disposition CiDisposition) error {
	switch disposition {
	case CiLock:
		if err := fsys.Chmod(workPath, workingPerm|0200); err != nil {
			return fmt.Errorf("chmod %s: %w", workingFile, err)
		}
	case CiUnlock:
		if err := fsys.Chmod(workPath, workingPerm&^0222); err != nil {
			return fmt.Errorf("chmod %s: %w", workingFile, err)
		}
	default:
		if err := fsys.Remove(workPath); err != nil {
			return fmt.Errorf("remove %s: %w", workingFile, err)
		}
	}
	return nil
}
