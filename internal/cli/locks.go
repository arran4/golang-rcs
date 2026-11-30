package cli

import (
	"fmt"
	"os"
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
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksLock(revision string, files ...string) error {
	return runLocks("lock", revision, files)
}

// LocksUnlock is a subcommand `gorcs locks unlock` -- Unlock a revision
// CLI-Parser: go-flag
//
// Flags:
//
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksUnlock(revision string, files ...string) error {
	return runLocks("unlock", revision, files)
}

// LocksClean is a subcommand `gorcs locks clean` -- Unlock an unmodified working file
// Aliases: clear
// This command preserves the working file.
// CLI-Parser: go-flag
//
// Flags:
//
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksClean(revision string, files ...string) error {
	return runLocks("clean", revision, files)
}

// LocksStrict is a subcommand `gorcs locks strict` -- Enable strict locking
// CLI-Parser: go-flag
//
// Flags:
//
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksStrict(revision string, files ...string) error {
	return runLocks("strict", revision, files)
}

// LocksNonstrict is a subcommand `gorcs locks nonstrict` -- Disable strict locking
// CLI-Parser: go-flag
//
// Flags:
//
//	revision: --revision --rev Revision to operate on
//	files: ... Working files
func LocksNonstrict(revision string, files ...string) error {
	return runLocks("nonstrict", revision, files)
}

func runLocks(subCommand, revision string, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	return Locks(subCommand, revision, files...)
}

func Locks(subCommand, revision string, files ...string) error {
	for _, file := range files {
		if err := locksFile(subCommand, revision, file); err != nil {
			return err
		}
	}
	return nil
}

func locksFile(subCommand, revision string, workingFile string) error {
	rcsFile := workingFile
	if !strings.HasSuffix(rcsFile, ",v") {
		rcsFile += ",v"
	}
	b, err := os.ReadFile(rcsFile)
	if err != nil {
		return fmt.Errorf("read %s: %w", rcsFile, err)
	}
	parsed, err := rcs.ParseFile(strings.NewReader(string(b)))
	if err != nil {
		return fmt.Errorf("parse %s: %w", rcsFile, err)
	}

	changed := false
	user := currentLoggedInUser()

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
		wb, err := os.ReadFile(workingFile)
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
		if err := os.WriteFile(rcsFile, []byte(parsed.String()), 0644); err != nil {
			return fmt.Errorf("write %s: %w", rcsFile, err)
		}
	}
	return nil
}
