package cli

import (
	"fmt"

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
	return accessListTransform(rt, fromFile, toFiles, (*rcs.File).CopyAccessList, "copy")
}

// AccessListAppend is a subcommand `gorcs access-list append` -- Append access list from one file to others
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	fromFile: -from Source RCS file to append access list from
//	toFiles: ... List of target files
func AccessListAppend(rt *Runtime, fromFile string, toFiles ...string) error {
	return accessListTransform(rt, fromFile, toFiles, (*rcs.File).AppendAccessList, "append")
}

func accessListTransform(rt *Runtime, fromFile string, toFiles []string, apply func(dst, src *rcs.File), op string) error {
	fromF, err := OpenFile(fromFile, false, rt)
	if err != nil {
		return fmt.Errorf("failed to open from file %s: %w", fromFile, err)
	}
	defer func() {
		_ = fromF.Close()
	}()

	fromRCS, err := rcs.ParseFile(fromF)
	if err != nil {
		return fmt.Errorf("failed to parse from file %s: %w", fromFile, err)
	}

	for _, toFile := range toFiles {
		if err := applyAccessListTo(rt, fromRCS, toFile, apply); err != nil {
			return fmt.Errorf("failed to %s to %s: %w", op, toFile, err)
		}
	}
	return nil
}

func applyAccessListTo(rt *Runtime, fromRCS *rcs.File, toFile string, apply func(dst, src *rcs.File)) error {
	f, err := rt.fs().Open(rt.path(toFile))
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", toFile, err)
	}

	toRCS, err := rcs.ParseFile(f)
	if closeErr := f.Close(); closeErr != nil {
		return fmt.Errorf("failed to close file %s: %w", toFile, closeErr)
	}
	if err != nil {
		return fmt.Errorf("failed to parse file %s: %w", toFile, err)
	}

	apply(toRCS, fromRCS)

	if err := writeOutput(toFile, []byte(toRCS.String()), true, rt); err != nil {
		return fmt.Errorf("failed to write output to %s: %w", toFile, err)
	}
	return nil
}
