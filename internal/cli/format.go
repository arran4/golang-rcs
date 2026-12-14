package cli

import (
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
		var content string
		var err error

		if fn == "-" {
			content, err = processReader(rt.stdin(), keepTruncatedYears)
			if err != nil {
				return fmt.Errorf("error parsing stdin: %w", err)
			}
		} else {
			// Using closure to ensure Close is called immediately after use
			err = func() error {
				f, openErr := OpenFile(fn, useMmap, rt)
				if openErr != nil {
					return fmt.Errorf("error opening file %s: %w", fn, openErr)
				}
				defer func() {
					_ = f.Close()
				}()

				content, err = processReader(f, keepTruncatedYears)
				return err
			}()
			if err != nil {
				return fmt.Errorf("error parsing file %s: %w", fn, err)
			}
		}

		if output == "" && force {
			if fn == "-" {
				return fmt.Errorf("cannot overwrite stdin")
			}
			if err := replaceArchive(fn, []byte(content), rt); err != nil {
				return fmt.Errorf("error writing file %s: %w", fn, err)
			}
		} else if output != "" && output != "-" {
			if err := writeOutput(output, []byte(content), force, rt); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(rt.stdout(), "Wrote: %s\n", fn)
		} else if output == "-" || stdoutFlag || fn == "-" {
			_, _ = fmt.Fprint(rt.stdout(), content)
		} else {
			if err := writeOutput(fn, []byte(content), force, rt); err != nil {
				return err
			}
		}
	}
	return nil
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
