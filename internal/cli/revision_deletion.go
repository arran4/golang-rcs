package cli

import (
	"fmt"

	rcs "github.com/arran4/golang-rcs"
)

// DeleteRevisions is a subcommand `gorcs revisions delete` -- Delete revisions from an RCS archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	selector: (required) -o --range Revision, branch, or inclusive revision range
//	files: ... Working files or RCS archives
func DeleteRevisions(rt *Runtime, selector string, files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	for len(files) > 0 {
		_, archive, remaining, err := checkoutPaths(rt, files)
		if err != nil {
			return err
		}
		if err := editArchiveFile(archive, func(original []byte) ([]byte, error) {
			return rcs.DeleteArchiveRevisions(original, selector)
		}, rt); err != nil {
			return err
		}
		files = remaining
	}
	return nil
}
