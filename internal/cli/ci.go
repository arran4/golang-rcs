package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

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

	if user == "" {
		user = currentLoggedInUser()
	}
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	for _, file := range files {
		result, err := ciFile(revision, disposition, user, quiet, message, force, state, ciDate, ciZone, file)
		if err != nil {
			return err
		}
		if result.AppendedNewline {
			fmt.Fprintf(os.Stderr, "gorcs: %s: warning: file did not end with a newline; one was appended\n",
				filepath.Base(result.File))
		}
		if !quiet {
			if result.Created {
				fmt.Printf("%s  <--  %s\ninitial revision: %s\n",
					filepath.Base(result.RCSFile),
					filepath.Base(result.File),
					result.Revision,
				)
			} else {
				fmt.Printf("%s  <--  %s\nnew revision: %s\n",
					filepath.Base(result.RCSFile),
					filepath.Base(result.File),
					result.Revision,
				)
			}
			fmt.Printf("done\n")
		}
	}
	return nil
}

func ciFile(revision string, disposition CiDisposition, user string, quiet bool,
	message string, force bool, state string, ciDate, ciZone string,
	workingFile string) (CIVerdict, error) {

	// Determine RCS archive path.
	rcsFile := workingFile
	if strings.HasSuffix(rcsFile, ",v") {
		// Argument is the archive — derive working file.
		workingFile = strings.TrimSuffix(rcsFile, ",v")
	} else {
		rcsFile += ",v"
	}

	// Read working file content.
	content, err := os.ReadFile(workingFile)
	if err != nil {
		return CIVerdict{}, fmt.Errorf("read %s: %w", workingFile, err)
	}
	text := string(content)

	// Capture the working file's mode so the checkin can preserve its base
	// permissions (execute/group/other bits) and toggle only the write bits,
	// instead of forcing 0644/0444.
	workingPerm := os.FileMode(0644)
	if wfInfo, statErr := os.Stat(workingFile); statErr == nil {
		workingPerm = wfInfo.Mode().Perm()
	}

	// Parse existing archive, or create new file.
	var parsed *rcs.File
	initial := false
	target := rcsFile
	var archiveInfo os.FileInfo
	var original []byte
	resolved, err := filepath.EvalSymlinks(rcsFile)
	switch {
	case err == nil:
		target = resolved
		archiveInfo, err = os.Stat(target)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("stat %s: %w", rcsFile, err)
		}
		if !archiveInfo.Mode().IsRegular() {
			return CIVerdict{}, fmt.Errorf("%s is not a regular file", rcsFile)
		}
		original, err = os.ReadFile(target)
		if err != nil {
			return CIVerdict{}, fmt.Errorf("read %s: %w", rcsFile, err)
		}
		parsed, err = rcs.ParseFile(bytes.NewReader(original))
		if err != nil {
			return CIVerdict{}, fmt.Errorf("parse %s: %w", rcsFile, err)
		}
	case errors.Is(err, os.ErrNotExist):
		if _, lerr := os.Lstat(rcsFile); lerr == nil {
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
		t, err := rcs.ParseDate(ciDate, time.Now(), zone)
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
	if err := commitCheckinArchive(target, archiveInfo, original, updated, archiveRO, func() error {
		return applyCiDisposition(workingFile, workingPerm, disposition)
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

func commitCheckinArchive(target string, previous os.FileInfo, original, updated []byte, mode os.FileMode, applyWorking func() error) error {
	pending, err := stageFile(target, mode, func(w io.Writer) error {
		_, err := w.Write(updated)
		return err
	})
	if err != nil {
		return fmt.Errorf("stage %s: %w", target, err)
	}
	defer func() { _ = removeStagedFile(pending) }()

	var backup string
	keepBackup := false
	if previous != nil {
		backup, err = stageFile(target, mode, func(w io.Writer) error {
			_, err := w.Write(original)
			return err
		})
		if err != nil {
			return fmt.Errorf("stage backup %s: %w", target, err)
		}
		defer func() {
			if !keepBackup {
				_ = removeStagedFile(backup)
			}
		}()
		if err := checkUnchangedContents(target, previous, original); err != nil {
			return err
		}
	} else if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("%s already exists", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("recheck %s: %w", target, err)
	}

	if err := replaceStagedFile(pending, target); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	if err := applyWorking(); err != nil {
		if previous == nil {
			return errors.Join(err, removeStagedFile(target))
		}
		restoreErr := replaceStagedFile(backup, target)
		if restoreErr != nil {
			keepBackup = true
		}
		return errors.Join(err, restoreErr)
	}
	return nil
}

func applyCiDisposition(workingFile string, workingPerm os.FileMode, disposition CiDisposition) error {
	switch disposition {
	case CiLock:
		if err := os.Chmod(workingFile, workingPerm|0200); err != nil {
			return fmt.Errorf("chmod %s: %w", workingFile, err)
		}
	case CiUnlock:
		if err := os.Chmod(workingFile, workingPerm&^0222); err != nil {
			return fmt.Errorf("chmod %s: %w", workingFile, err)
		}
	default:
		if err := os.Remove(workingFile); err != nil {
			return fmt.Errorf("remove %s: %w", workingFile, err)
		}
	}
	return nil
}
