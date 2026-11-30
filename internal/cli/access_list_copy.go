package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// AccessListCopy is a subcommand `gorcs access-list copy` -- Copy access list from one file to others
//
// Flags:
//
//	fromFile: -from Source RCS file to copy access list from
//	toFiles: ... List of target files
func AccessListCopy(fromFile string, toFiles ...string) error {
	archive, err := readAccessSource(fromFile)
	if err != nil {
		return err
	}
	return editAccessFiles(toFiles, rcs.ReplaceAccessUsers{Users: archive.AccessUsers, Present: archive.Access})
}

// AccessListAppend is a subcommand `gorcs access-list append` -- Append access list from one file to others
//
// Flags:
//
//	fromFile: -from Source RCS file to append access list from
//	toFiles: ... List of target files
func AccessListAppend(fromFile string, toFiles ...string) error {
	archive, err := readAccessSource(fromFile)
	if err != nil {
		return err
	}
	return editAccessFiles(toFiles, rcs.AddAccessUsers(archive.AccessUsers))
}

// AccessListShow is a subcommand `gorcs access-list show` -- Print permitted users
//
// Flags:
//
//	files: ... RCS archives
func AccessListShow(files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no archives provided")
	}
	for _, file := range files {
		archive, err := readAccessSource(file)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s: %s\n", file, strings.Join(archive.AccessUsers, " ")); err != nil {
			return err
		}
	}
	return nil
}

// AccessListAdd is a subcommand `gorcs access-list add` -- Grant access to users
//
// Flags:
//
//	users: -u --user User to add, repeat for additional users
//	files: ... RCS archives
func AccessListAdd(users []string, files ...string) error {
	if len(users) == 0 || len(files) == 0 {
		return fmt.Errorf("provide at least one user and archive")
	}
	return editAccessFiles(files, rcs.AddAccessUsers(users))
}

// AccessListRemove is a subcommand `gorcs access-list remove` -- Remove users or clear the access list
//
// Flags:
//
//	users: -u --user User to remove, repeat for additional users
//	all: --all Remove all users
//	files: ... RCS archives
func AccessListRemove(users []string, all bool, files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no archives provided")
	}
	if all == (len(users) != 0) {
		return fmt.Errorf("provide either --all or one or more --user options")
	}
	return editAccessFiles(files, rcs.RemoveAccessUsers(users))
}

func readAccessSource(path string) (*rcs.File, error) {
	file, err := os.Open(path)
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

func editAccessFiles(files []string, operation any) error {
	for _, path := range files {
		original, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read access list from %s: %w", path, err)
		}
		updated, err := rcs.EditAccessList(original, operation)
		if err != nil {
			return fmt.Errorf("edit access list in %s: %w", path, err)
		}
		if !bytes.Equal(original, updated) {
			if err := writeOutput(path, updated, true); err != nil {
				return err
			}
		}
	}
	return nil
}
