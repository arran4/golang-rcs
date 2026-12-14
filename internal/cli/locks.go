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
//	keepExisting: --keep-existing Keep other revisions locked by this user
//	files: ... Working files
func LocksLock(rt *Runtime, revision string, keepExisting bool, files ...string) error {
	return runLocks(rt, "lock", revision, keepExisting, files)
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
	return runLocks(rt, "unlock", revision, false, files)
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
	return runLocks(rt, "clean", revision, false, files)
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
	return runLocks(rt, "strict", revision, false, files)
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
	return runLocks(rt, "nonstrict", revision, false, files)
}

func runLocks(rt *Runtime, subCommand, revision string, keepExisting bool, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	return editLocks(rt, subCommand, revision, keepExisting, files)
}

func Locks(subCommand, revision string, files ...string) error {
	return editLocks(nil, subCommand, revision, false, files)
}

func editLocks(rt *Runtime, subCommand, revision string, keepExisting bool, files []string) error {
	for _, file := range files {
		if err := locksFile(rt, subCommand, revision, keepExisting, file); err != nil {
			return err
		}
	}
	return nil
}

func locksFile(rt *Runtime, subCommand, revision string, keepExisting bool, workingFile string) error {
	rcsFile := workingFile
	if !strings.HasSuffix(rcsFile, ",v") {
		rcsFile += ",v"
	}
	user := currentLoggedInUserWithRuntime(rt)

	if revision == "" && (subCommand == "lock" || subCommand == "unlock") {
		return fmt.Errorf("%s requires revision", subCommand)
	}
	return editArchiveFile(rcsFile, func(archive []byte) ([]byte, error) {
		switch subCommand {
		case "lock":
			return rcs.EditArchiveLocks(archive, rcs.LockRevision{User: user, Revision: revision, KeepExisting: keepExisting})
		case "unlock":
			return rcs.EditArchiveLocks(archive, rcs.UnlockRevision{User: user, Revision: revision})
		case "strict", "nonstrict":
			return rcs.EditArchiveLocks(archive, rcs.SetStrictLocking(subCommand == "strict"))
		case "clean", "clear":
			return unlockUnmodified(rt, archive, user, revision, workingFile)
		default:
			return nil, fmt.Errorf("unknown subcommand: %s", subCommand)
		}
	}, rt)
}

func unlockUnmodified(rt *Runtime, archive []byte, user, revision, workingFile string) ([]byte, error) {
	parsed, err := rcs.ParseFile(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	working, err := rt.fs().ReadFile(rt.path(workingFile))
	if err != nil {
		return nil, fmt.Errorf("read working file %s: %w", workingFile, err)
	}
	if revision == "" {
		revision = parsed.Head
	}
	verdict, err := parsed.Checkout(user, rcs.WithRevision(revision))
	if err != nil {
		return nil, fmt.Errorf("checkout for clean check: %w", err)
	}
	if string(working) != verdict.Content {
		return nil, fmt.Errorf("working file %s is modified", workingFile)
	}
	return rcs.EditArchiveLocks(archive, rcs.UnlockRevision{User: user, Revision: revision})
}
