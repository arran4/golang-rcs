package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// LogMessageChange is a subcommand `gorcs log message change` -- Change the log message for a revision
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: -rev revision to change
//	message: -m new log message
//	files: ... List of working files to process
func LogMessageChange(rt *Runtime, revision, message string, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		if err := parsedFile.ChangeLogMessage(revision, message); err != nil {
			return fmt.Errorf("change log message in %s: %w", rcsFile, err)
		}

		if err := replaceArchive(rcsFile, []byte(parsedFile.String()), rt); err != nil {
			return fmt.Errorf("write %s: %w", rcsFile, err)
		}
	}
	return nil
}

// LogMessagePrint is a subcommand `gorcs log message print` -- Print the log message for a revision
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	revision: -rev revision to print
//	files: ... List of working files to process
func LogMessagePrint(rt *Runtime, revision string, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		msg, err := parsedFile.GetLogMessage(revision)
		if err != nil {
			return fmt.Errorf("get log message in %s: %w", rcsFile, err)
		}

		_, _ = fmt.Fprintf(rt.stdout(), "File: %s Revision: %s\n%s\n", file, revision, msg)
	}
	return nil
}

// LogMessageList is a subcommand `gorcs log message list` -- List revision log messages
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	files: ... List of working files to process
func LogMessageList(rt *Runtime, files ...string) error {
	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		_, _ = fmt.Fprintf(rt.stdout(), "File: %s\n", file)
		logs := parsedFile.ListLogMessages()
		for _, log := range logs {
			_, _ = fmt.Fprintf(rt.stdout(), "Revision: %s\n%s\n", log.Revision, log.Log)
		}
		_, _ = fmt.Fprintln(rt.stdout())
	}
	return nil
}

// Log is a subcommand `gorcs log` -- Print revision history
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	filterStr: -F --filter filter string
//	stateFilter: -s Filter by state and use GNU rlog output
//	files: ... List of working files to process
func Log(rt *Runtime, filterStr string, stateFilter string, files ...string) error {
	if len(files) > 0 && files[0] == "filter-reference" {
		printFilterReference(rt.stdout())
		return nil
	}

	var filters []rcs.Filter

	if filterStr != "" {
		f, err := rcs.ParseFilter(filterStr)
		if err != nil {
			return fmt.Errorf("parse filter %q: %w", filterStr, err)
		}
		filters = append(filters, f)
	}

	var allowedStates []string
	if stateFilter != "" {
		states := strings.Split(stateFilter, ",")
		for _, state := range states {
			state = strings.TrimSpace(state)
			if state != "" {
				allowedStates = append(allowedStates, state)
			}
		}
	}

	if len(allowedStates) > 0 {
		var sFilters []rcs.Filter
		for _, state := range allowedStates {
			sFilters = append(sFilters, &rcs.StateFilter{State: state})
		}
		filters = append(filters, &rcs.OrFilter{Filters: sFilters})
	}

	var combinedFilter rcs.Filter
	if len(filters) > 0 {
		combinedFilter = &rcs.AndFilter{Filters: filters}
	}

	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}

		parsedFile, err := parseArchiveFromRuntime(rt, rcsFile)
		if err != nil {
			return err
		}

		working := file
		if stateFilter != "" {
			working = strings.TrimSuffix(filepath.Base(file), ",v")
		}
		if err := parsedFile.WriteRLog(rt.stdout(), rcsFile, working, combinedFilter, rcs.WithNativeRLogFormat(stateFilter != "")); err != nil {
			return fmt.Errorf("print rlog %s: %w", rcsFile, err)
		}
	}
	return nil
}

func parseArchiveFromRuntime(rt *Runtime, rcsFile string) (*rcs.File, error) {
	f, err := rt.fs().Open(rt.path(rcsFile))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", rcsFile, err)
	}
	parsedFile, err := rcs.ParseFile(f)
	if closeErr := f.Close(); closeErr != nil {
		return nil, fmt.Errorf("close %s: %w", rcsFile, closeErr)
	}
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", rcsFile, err)
	}
	return parsedFile, nil
}

func printFilterReference(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Filter Reference:")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Filtering allows selecting specific revisions based on criteria.")
	_, _ = fmt.Fprintln(w, "Syntax:")
	_, _ = fmt.Fprintln(w, "  state=<value>       Select revisions with the given state.")
	_, _ = fmt.Fprintln(w, "  s=<value>           Alias for state.")
	_, _ = fmt.Fprintln(w, "  state in (val ...)  Select revisions where state matches one of the values.")
	_, _ = fmt.Fprintln(w, "  <expr> OR <expr>    Logical OR.")
	_, _ = fmt.Fprintln(w, "  <expr> || <expr>    Logical OR.")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Examples:")
	_, _ = fmt.Fprintln(w, "  state=Rel")
	_, _ = fmt.Fprintln(w, "  s=Exp || s=Prod")
	_, _ = fmt.Fprintln(w, "  state in (Rel Prod)")
}
