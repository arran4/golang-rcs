package cli

import (
	"bytes"
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// AccessListCopy is a subcommand `gorcs access-list copy` -- Copy access list from one file to others
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	fromFile: -from Source RCS file to copy access list from
//	toFiles: ... List of target files
func AccessListCopy(rt *Runtime, fromFile string, toFiles ...string) error {
	archive, err := readAccessSource(rt, fromFile)
	if err != nil {
		return err
	}
	return editAccessFiles(rt, toFiles, rcs.ReplaceAccessUsers{Users: archive.AccessUsers, Present: archive.Access})
}

// AccessListAppend is a subcommand `gorcs access-list append` -- Append access list from one file to others
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	fromFile: -from Source RCS file to append access list from
//	toFiles: ... List of target files
func AccessListAppend(rt *Runtime, fromFile string, toFiles ...string) error {
	archive, err := readAccessSource(rt, fromFile)
	if err != nil {
		return err
	}
	return editAccessFiles(rt, toFiles, rcs.AddAccessUsers(archive.AccessUsers))
}

// AccessListShow is a subcommand `gorcs access-list show` -- Print permitted users
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	files: ... RCS archives
func AccessListShow(rt *Runtime, files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no archives provided")
	}
	for _, file := range files {
		archive, err := readAccessSource(rt, file)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(rt.stdout(), "%s: %s\n", file, strings.Join(archive.AccessUsers, " ")); err != nil {
			return err
		}
	}
	return nil
}

// AccessListAdd is a subcommand `gorcs access-list add` -- Grant access to users
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	users: -u --user User to add, repeat for additional users
//	files: ... RCS archives
func AccessListAdd(rt *Runtime, users []string, files ...string) error {
	if len(users) == 0 || len(files) == 0 {
		return fmt.Errorf("provide at least one user and archive")
	}
	return editAccessFiles(rt, files, rcs.AddAccessUsers(users))
}

// AccessListRemove is a subcommand `gorcs access-list remove` -- Remove users or clear the access list
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	users: -u --user User to remove, repeat for additional users
//	all: --all Remove all users
//	files: ... RCS archives
func AccessListRemove(rt *Runtime, users []string, all bool, files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no archives provided")
	}
	if all == (len(users) != 0) {
		return fmt.Errorf("provide either --all or one or more --user options")
	}
	return editAccessFiles(rt, files, rcs.RemoveAccessUsers(users))
}

func readAccessSource(rt *Runtime, path string) (*rcs.File, error) {
	file, err := OpenFile(path, false, rt)
	if err != nil {
		return nil, fmt.Errorf("failed to open from file %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	parsed, err := rcs.ParseFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to parse from file %s: %w", path, err)
	}
	return parsed, nil
}

func editAccessFiles(rt *Runtime, files []string, operation any) error {
	for _, path := range files {
		changed := false
		err := editArchiveFile(path, func(original []byte) ([]byte, error) {
			updated, err := rcs.EditAccessList(original, operation)
			changed = err == nil && !bytes.Equal(original, updated)
			return updated, err
		}, rt)
		if err != nil {
			return err
		}
		if changed {
			_, _ = fmt.Fprintf(rt.stdout(), "Wrote: %s\n", path)
		}
	}
	return nil
}
