package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// ToJsonCommand is a subcommand `gorcs to-json` -- Convert an RCS archive to JSON
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	indent: -I --indent Indent JSON output
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func ToJsonCommand(rt *Runtime, output string, force, indent, useMmap, globalMmap bool, files ...string) error {
	return toJsonWithRuntime(rt, output, force, indent, useMmap || globalMmap, files...)
}

func ToJson(output string, force, indent, useMmap bool, files ...string) error {
	return toJsonWithRuntime(nil, output, force, indent, useMmap, files...)
}

func toJsonWithRuntime(rt *Runtime, output string, force, indent, useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	return runToJSONWithRuntime(rt, output, force, indent, useMmap, files...)
}

func runToJSON(stdin io.Reader, stdout io.Writer, output string, force, indent, useMmap bool, files ...string) error {
	return runToJSONWithRuntime(&Runtime{Stdin: stdin, Stdout: stdout}, output, force, indent, useMmap, files...)
}

func runToJSONWithRuntime(rt *Runtime, output string, force, indent, useMmap bool, files ...string) error {
	if output != "" && output != "-" && len(files) > 1 {
		return fmt.Errorf("cannot specify output file with multiple input files")
	}
	for _, fn := range files {
		if err := processFileToJson(rt, fn, output, force, indent, useMmap); err != nil {
			return err
		}
	}
	return nil
}

func processFileToJson(rt *Runtime, fn string, output string, force, indent, useMmap bool) error {
	f, err := openJSONInput(rt, fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	defer func() {
		_ = f.Close()
	}()
	r, err := rcs.ParseFile(f)
	if err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}
	var b []byte
	if indent {
		b, err = json.MarshalIndent(r, "", "  ")
	} else {
		b, err = json.Marshal(r)
	}
	if err != nil {
		return fmt.Errorf("error serializing %s: %w", fn, err)
	}

	if output == "-" || (output == "" && fn == "-") {
		_, err := rt.stdout().Write(b)
		return err
	}
	if output == "" {
		output = fn + ".json"
	}
	return writeOutput(output, b, force, rt)
}

// FromJsonCommand is a subcommand `gorcs from-json` -- Convert JSON to an RCS archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func FromJsonCommand(rt *Runtime, output string, force, useMmap, globalMmap bool, files ...string) error {
	return fromJsonWithRuntime(rt, output, force, useMmap || globalMmap, files...)
}

func FromJson(output string, force, useMmap bool, files ...string) error {
	return fromJsonWithRuntime(nil, output, force, useMmap, files...)
}

func fromJsonWithRuntime(rt *Runtime, output string, force, useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	return runFromJSONWithRuntime(rt, output, force, useMmap, files...)
}

func runFromJSON(stdin io.Reader, stdout io.Writer, output string, force, useMmap bool, files ...string) error {
	return runFromJSONWithRuntime(&Runtime{Stdin: stdin, Stdout: stdout}, output, force, useMmap, files...)
}

func runFromJSONWithRuntime(rt *Runtime, output string, force, useMmap bool, files ...string) error {
	if output != "" && output != "-" && len(files) > 1 {
		return fmt.Errorf("cannot specify output file with multiple input files")
	}
	for _, fn := range files {
		if err := processFileFromJson(rt, fn, output, force, useMmap); err != nil {
			return err
		}
	}
	return nil
}

func processFileFromJson(rt *Runtime, fn string, output string, force, useMmap bool) error {
	f, err := openJSONInput(rt, fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	defer func() {
		_ = f.Close()
	}()
	var r rcs.File
	if err := json.NewDecoder(f).Decode(&r); err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}

	if output == "-" || (output == "" && fn == "-") {
		_, err := io.WriteString(rt.stdout(), r.String())
		return err
	}
	if output == "" {
		output = strings.TrimSuffix(fn, ".json")
		if !strings.HasSuffix(output, ",v") {
			output += ",v"
		}
	}
	return writeOutput(output, []byte(r.String()), force, rt)
}

func openJSONInput(rt *Runtime, filename string, useMmap bool) (io.ReadCloser, error) {
	return OpenFile(filename, useMmap, rt)
}
