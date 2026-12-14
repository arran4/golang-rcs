package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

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
	if output == "" {
		output = "-"
		if fn != "-" {
			output = fn + ".json"
		}
	}
	write, err := prepareConversionOutput(output, force, rt)
	if err != nil {
		return err
	}
	f, err := openJSONInput(rt, fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	input, err := io.ReadAll(f)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("error reading %s: %w", fn, err)
	}
	archive, err := rcs.ParseFile(bytes.NewReader(input))
	if err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}
	var document any = archive
	if !utf8.Valid(input) {
		// JSON strings cannot carry arbitrary bytes. Keep the source archive
		// intact, including any formatting that the parser normalizes.
		document = struct {
			Archive []byte `json:"$gorcs_archive_v1"`
		}{Archive: input}
	}
	var b []byte
	if indent {
		b, err = json.MarshalIndent(document, "", "  ")
	} else {
		b, err = json.Marshal(document)
	}
	if err != nil {
		return fmt.Errorf("error serializing %s: %w", fn, err)
	}
	return write(b)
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
	if output == "" {
		output = "-"
		if fn != "-" {
			output = strings.TrimSuffix(fn, ".json")
			if !strings.HasSuffix(output, ",v") {
				output += ",v"
			}
		}
	}
	write, err := prepareConversionOutput(output, force, rt)
	if err != nil {
		return err
	}
	f, err := openJSONInput(rt, fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	data, err := readArchiveJSON(f)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}
	return write(data)
}

func readArchiveJSON(input io.Reader) ([]byte, error) {
	var document struct {
		rcs.File
		Archive json.RawMessage `json:"$gorcs_archive_v1"`
	}
	decoder := json.NewDecoder(input)
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	if document.Archive == nil {
		return []byte(document.String()), nil
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after binary archive JSON")
	}
	var encoded string
	if err := json.Unmarshal(document.Archive, &encoded); err != nil {
		return nil, fmt.Errorf("binary archive must be a Base64 string: %w", err)
	}
	if encoded == "" {
		return nil, fmt.Errorf("binary archive is empty")
	}
	archive, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid Base64 archive: %w", err)
	}
	if _, err := rcs.ParseFile(bytes.NewReader(archive)); err != nil {
		return nil, fmt.Errorf("invalid RCS archive: %w", err)
	}
	return archive, nil
}

func openJSONInput(rt *Runtime, filename string, useMmap bool) (io.ReadCloser, error) {
	return OpenFile(filename, useMmap, rt)
}
