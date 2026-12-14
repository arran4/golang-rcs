package cli

import (
	"bytes"
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// StateAlter is a subcommand `gorcs state alter` -- Change the state of a revision
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	state: -state new state (defaults to Exp if not provided and resetting)
//	revision: -rev revision to change
//	files: ... List of working files to process
func StateAlter(rt *Runtime, state string, revision string, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		b, err := rt.fs().ReadFile(rt.path(rcsFile))
		if err != nil {
			return fmt.Errorf("read %s: %w", rcsFile, err)
		}

		parsedFile, err := rcs.ParseFile(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("parse %s: %w", rcsFile, err)
		}

		rev := revision
		if rev == "" {
			rev = parsedFile.Head
		}

		st := state
		if st == "" {
			st = "Exp"
		}

		if err := parsedFile.SetState(rev, st); err != nil {
			return fmt.Errorf("set state in %s: %w", rcsFile, err)
		}

		if err := replaceArchive(rcsFile, []byte(parsedFile.String()), rt); err != nil {
			return fmt.Errorf("write %s: %w", rcsFile, err)
		}
	}
	return nil
}

// StateGet is a subcommand `gorcs state get` -- Print the state of a revision
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: -rev revision to get
//	files: ... List of working files to process
func StateGet(rt *Runtime, revision string, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		rev := revision
		if rev == "" {
			rev = parsedFile.Head
		}

		st, err := parsedFile.GetState(rev)
		if err != nil {
			return fmt.Errorf("get state in %s: %w", rcsFile, err)
		}

		_, _ = fmt.Fprintln(rt.stdout(), st)
	}
	return nil
}

// StateLs is a subcommand `gorcs state ls` -- List revision states
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	files: ... List of working files to process
func StateLs(rt *Runtime, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		if len(files) > 1 {
			_, _ = fmt.Fprintf(rt.stdout(), "File: %s\n", file)
		}
		states := parsedFile.ListStates()
		for _, s := range states {
			_, _ = fmt.Fprintf(rt.stdout(), "%s %s\n", s.Revision, s.State)
		}
		if len(files) > 1 {
			_, _ = fmt.Fprintln(rt.stdout())
		}
	}
	return nil
}
