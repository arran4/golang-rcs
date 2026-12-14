package cli

import (
	"errors"
	"fmt"
	"io"

	rcs "github.com/arran4/golang-rcs"
)

// Format is a subcommand `gorcs format` -- Format an RCS archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	keepTruncatedYears: --keep-truncated-years Keep truncated years (do not expand to 4 digits)
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func Format(rt *Runtime, output string, force, keepTruncatedYears, useMmap, globalMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	return runFormatWithRuntime(rt, output, force, false, false, keepTruncatedYears, useMmap || globalMmap, files...)
}

func runFormat(stdin io.Reader, stdout io.Writer, output string, force, overwrite, stdoutFlag, keepTruncatedYears, useMmap bool, files ...string) error {
	return runFormatWithRuntime(&Runtime{Stdin: stdin, Stdout: stdout}, output, force, overwrite, stdoutFlag, keepTruncatedYears, useMmap, files...)
}

func runFormatWithRuntime(rt *Runtime, output string, force, overwrite, stdoutFlag, keepTruncatedYears, useMmap bool, files ...string) error {
	if output != "" && output != "-" && len(files) > 1 {
		return fmt.Errorf("cannot specify output file with multiple input files")
	}
	if overwrite && output != "" {
		return fmt.Errorf("cannot specify both overwrite and output file")
	}
	if overwrite && stdoutFlag {
		return fmt.Errorf("cannot specify both overwrite and stdout")
	}
	if output != "" && stdoutFlag {
		return fmt.Errorf("cannot specify both output and stdout")
	}

	for _, fn := range files {
		destination := output
		if destination == "" {
			destination = fn
		}
		toStdout := output == "-" || (output == "" && !force && (stdoutFlag || fn == "-"))
		if !toStdout && destination == "-" {
			return fmt.Errorf("cannot overwrite stdin")
		}

		readPath := fn
		var forced forcedFileOutput
		if force && !toStdout {
			var err error
			forced, err = prepareForcedFileOutput(destination, rt)
			if err != nil {
				return fmt.Errorf("prepare output %s: %w", destination, err)
			}
			if destination == fn && forced.previous.info != nil {
				readPath = forced.target
			}
		}
		content, err := readFormatInput(rt, readPath, keepTruncatedYears, useMmap)
		if err != nil {
			return err
		}
		switch {
		case toStdout:
			if _, err := io.WriteString(rt.stdout(), content); err != nil {
				return fmt.Errorf("write formatted archive to stdout: %w", err)
			}
		case force:
			if err := forced.write([]byte(content)); err != nil {
				return fmt.Errorf("write %s: %w", destination, err)
			}
			if output != "" {
				_, _ = fmt.Fprintf(rt.stdout(), "Wrote: %s\n", destination)
			}
		default:
			if err := writeOutput(destination, []byte(content), false, rt); err != nil {
				return err
			}
		}
	}
	return nil
}

func readFormatInput(rt *Runtime, fn string, keepTruncatedYears, useMmap bool) (string, error) {
	if fn == "-" {
		content, err := processReader(rt.stdin(), keepTruncatedYears)
		if err != nil {
			return "", fmt.Errorf("error parsing stdin: %w", err)
		}
		return content, nil
	}
	f, err := OpenFile(fn, useMmap, rt)
	if err != nil {
		return "", fmt.Errorf("error opening file %s: %w", fn, err)
	}
	content, parseErr := processReader(f, keepTruncatedYears)
	if err := errors.Join(parseErr, f.Close()); err != nil {
		return "", fmt.Errorf("error reading file %s: %w", fn, err)
	}
	return content, nil
}

func processReader(r io.Reader, keepTruncatedYears bool) (string, error) {
	parsedFile, err := rcs.ParseFile(r)
	if err != nil {
		return "", err
	}
	if !keepTruncatedYears {
		parsedFile.DateYearPrefixTruncated = false
		for _, h := range parsedFile.RevisionHeads {
			if h.YearTruncated {
				if t, err := h.Date.DateTime(); err == nil {
					h.Date = rcs.DateTime(t.Format(rcs.DateFormat))
					h.YearTruncated = false
				}
			}
		}
	}
	return parsedFile.String(), nil
}
