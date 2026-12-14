package cli

import (
	"bytes"
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// LocksCommand is a command `gorcs locks` -- Manage revision locks
// Lock and unlock revisions, clear locks for unmodified files, or change strict locking.

// LocksLock is a subcommand `gorcs locks lock` -- Lock a revision
// CLI-Parser: go-flag
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksLock(rt *Runtime, revision string, files ...string) error {
	return runLocks(rt, "lock", revision, files)
}

// LocksUnlock is a subcommand `gorcs locks unlock` -- Unlock a revision
// CLI-Parser: go-flag
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksUnlock(rt *Runtime, revision string, files ...string) error {
	return runLocks(rt, "unlock", revision, files)
}

// LocksClean is a subcommand `gorcs locks clean` -- Unlock an unmodified working file
// Aliases: clear
// This command preserves the working file.
// CLI-Parser: go-flag
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksClean(rt *Runtime, revision string, files ...string) error {
	return runLocks(rt, "clean", revision, files)
}

// LocksStrict is a subcommand `gorcs locks strict` -- Enable strict locking
// CLI-Parser: go-flag
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksStrict(rt *Runtime, revision string, files ...string) error {
	return runLocks(rt, "strict", revision, files)
}

// LocksNonstrict is a subcommand `gorcs locks nonstrict` -- Disable strict locking
// CLI-Parser: go-flag
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksNonstrict(rt *Runtime, revision string, files ...string) error {
	return runLocks(rt, "nonstrict", revision, files)
}

func runLocks(rt *Runtime, subCommand, revision string, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	return locksWithRuntime(rt, subCommand, revision, files...)
}

func Locks(subCommand, revision string, files ...string) error {
	return locksWithRuntime(nil, subCommand, revision, files...)
}

func locksWithRuntime(rt *Runtime, subCommand, revision string, files ...string) error {
	for _, file := range files {
		if err := locksFile(rt, subCommand, revision, file); err != nil {
			return err
		}
	}
	return nil
}

func locksFile(rt *Runtime, subCommand, revision string, workingFile string) error {
	rcsFile := workingFile
	if !strings.HasSuffix(rcsFile, ",v") {
		rcsFile += ",v"
	}
	b, err := rt.fs().ReadFile(rt.path(rcsFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", rcsFile, err)
	}
	parsed, err := rcs.ParseFile(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("parse %s: %w", rcsFile, err)
	}

	changed := false
	user := currentLoggedInUserWithRuntime(rt)

	switch subCommand {
	case "lock":
		if revision == "" {
			return fmt.Errorf("lock requires revision")
		}
		if parsed.SetLock(user, revision) {
			changed = true
		}
	case "unlock":
		if revision == "" {
			return fmt.Errorf("unlock requires revision")
		}
		if parsed.ClearLock(user, revision) {
			changed = true
		}
	case "strict":
		if !parsed.Strict {
			parsed.Strict = true
			changed = true
		}
	case "nonstrict":
		if parsed.Strict {
			parsed.Strict = false
			changed = true
		}
	case "clean", "clear":
		wb, err := rt.fs().ReadFile(rt.path(workingFile))
		if err != nil {
			return fmt.Errorf("read working file %s: %w", workingFile, err)
		}

		targetRev := revision
		if targetRev == "" {
			targetRev = parsed.Head
		}

		verdict, err := parsed.Checkout(user, rcs.WithRevision(targetRev))
		if err != nil {
			return fmt.Errorf("checkout for clean check: %w", err)
		}

		if string(wb) == verdict.Content {
			if parsed.ClearLock(user, targetRev) {
				changed = true
			}
		} else {
			return fmt.Errorf("working file %s is modified", workingFile)
		}

	default:
		return fmt.Errorf("unknown subcommand: %s", subCommand)
	}

	if changed {
		if err := replaceArchive(rcsFile, []byte(parsed.String()), rt); err != nil {
			return fmt.Errorf("write %s: %w", rcsFile, err)
		}
	}
	return nil
}
