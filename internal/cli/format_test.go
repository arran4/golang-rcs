package cli

import (
	"bytes"
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed testdata/truncated_date.go,v
var truncatedDateTestFile []byte

func TestFormat_KeepTruncatedYears(t *testing.T) {
	// Prepare stdin (input) and stdout (output capture)
	r := bytes.NewReader(truncatedDateTestFile)
	var buf bytes.Buffer

	// Run Format with keepTruncatedYears=true, stdout=true
	// Signature: func runFormat(stdin io.Reader, stdout io.Writer, output string, force, overwrite, stdout, keepTruncatedYears, useMmap bool, files ...string)
	if err := runFormat(r, &buf, "", false, false, true, true, false, "-"); err != nil {
		t.Errorf("runFormat failed: %v", err)
	}

	output := buf.String()

	// Check output for 2-digit year (99)
	if !strings.Contains(output, "date\t99.01.01.00.00.00;") {
		t.Errorf("Expected 2-digit year in output when keepTruncatedYears=true, got:\n%s", output)
	}

	// Prepare stdin (input) and stdout (output capture) for second run
	r = bytes.NewReader(truncatedDateTestFile)
	buf.Reset()

	// Run Format with keepTruncatedYears=false (default), stdout=true
	if err := runFormat(r, &buf, "", false, false, true, false, false, "-"); err != nil {
		t.Errorf("runFormat failed: %v", err)
	}

	output = buf.String()

	// Check output for 4-digit year (1999) - Default behavior matches backward compatibility (Normalize)
	if !strings.Contains(output, "date\t1999.01.01.00.00.00;") {
		t.Errorf("Expected 4-digit year in output when keepTruncatedYears=false (default), got:\n%s", output)
	}
}

func TestFormatReportsStdoutWriteFailure(t *testing.T) {
	writeErr := errors.New("stdout is full")
	err := runFormat(bytes.NewReader(truncatedDateTestFile), formatWriterFunc(func([]byte) (int, error) {
		return 0, writeErr
	}), "-", false, false, false, false, false, "-")
	if !errors.Is(err, writeErr) {
		t.Fatalf("runFormat error = %v, want %v", err, writeErr)
	}
}

func TestFormatPreservesOutputChangedWhileReading(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing bool
	}{
		{name: "existing file", existing: true},
		{name: "new file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output,v")
			if tc.existing {
				if err := os.WriteFile(output, []byte("original output"), 0600); err != nil {
					t.Fatal(err)
				}
			}

			const newer = "written while the formatter reads the original"
			input := bytes.NewReader(truncatedDateTestFile)
			changed := false
			stdin := formatReaderFunc(func(buf []byte) (int, error) {
				if !changed {
					changed = true
					if err := os.WriteFile(output, []byte(newer), 0600); err != nil {
						return 0, err
					}
				}
				return input.Read(buf)
			})

			err := runFormat(stdin, io.Discard, output, true, false, false, false, false, "-")
			if err == nil {
				t.Error("format overwrote an output changed during input processing")
			}
			data, err := os.ReadFile(output)
			if err != nil || string(data) != newer {
				t.Errorf("output = %q, %v, want %q", data, err, newer)
			}
		})
	}
}

type formatWriterFunc func([]byte) (int, error)

func (f formatWriterFunc) Write(data []byte) (int, error) { return f(data) }

type formatReaderFunc func([]byte) (int, error)

func (f formatReaderFunc) Read(data []byte) (int, error) { return f(data) }
