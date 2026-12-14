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
	"testing/fstest"
	"time"
)

//go:embed testdata/truncated_date.go,v
var truncatedDateTestFile []byte

func TestFormat_KeepTruncatedYears(t *testing.T) {
	r := bytes.NewReader(truncatedDateTestFile)
	var buf bytes.Buffer

	if err := runFormat(r, &buf, "", false, false, true, true, false, "-"); err != nil {
		t.Errorf("runFormat failed: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "date\t99.01.01.00.00.00;") {
		t.Errorf("Expected 2-digit year in output when keepTruncatedYears=true, got:\n%s", output)
	}

	r = bytes.NewReader(truncatedDateTestFile)
	buf.Reset()
	if err := runFormat(r, &buf, "", false, false, true, false, false, "-"); err != nil {
		t.Errorf("runFormat failed: %v", err)
	}
	output = buf.String()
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
		name        string
		original    string
		newer       string
		restoreTime bool
	}{
		{name: "existing file", original: "original output", newer: "longer output"},
		{name: "new file", newer: "output appeared"},
		{name: "same size and time", original: "before", newer: "edited", restoreTime: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output,v")
			stamp := time.Unix(1700000000, 0)
			write := func(content string) error {
				if err := os.WriteFile(output, []byte(content), 0600); err != nil {
					return err
				}
				if tc.restoreTime {
					return os.Chtimes(output, stamp, stamp)
				}
				return nil
			}
			if tc.original != "" {
				if err := write(tc.original); err != nil {
					t.Fatal(err)
				}
			}

			input := bytes.NewReader(truncatedDateTestFile)
			changed := false
			stdin := formatReaderFunc(func(buf []byte) (int, error) {
				if !changed {
					changed = true
					if err := write(tc.newer); err != nil {
						return 0, err
					}
				}
				return input.Read(buf)
			})

			err := runFormat(stdin, io.Discard, output, true, false, false, false, false, "-")
			if err == nil || !strings.Contains(err.Error(), "while preparing the update") {
				t.Errorf("format error = %v, want a destination change error", err)
			}
			assertFileContent(t, output, tc.newer)
			entries, err := os.ReadDir(filepath.Dir(output))
			if err != nil || len(entries) != 1 {
				t.Errorf("directory after refused format = %v, %v", entries, err)
			}
		})
	}
}

func TestFormatMemFSDetectsConcurrentChange(t *testing.T) {
	stamp := time.Unix(1700000000, 0)
	mem := NewMemFS(fstest.MapFS{
		"output,v": &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: stamp},
	})
	input := bytes.NewReader(truncatedDateTestFile)
	mutated := false
	rt := &Runtime{
		FS:     mem,
		Stdout: io.Discard,
		Stdin: formatReaderFunc(func(buf []byte) (int, error) {
			if !mutated {
				mutated = true
				mem.Files["output,v"] = &fstest.MapFile{Data: []byte("edited"), Mode: 0o600, ModTime: stamp}
			}
			return input.Read(buf)
		}),
	}
	err := runFormatWithRuntime(rt, "output,v", true, false, false, false, false, "-")
	if err == nil || !strings.Contains(err.Error(), "while preparing the update") {
		t.Fatalf("format error = %v, want destination change error", err)
	}
	got, _ := mem.ReadFile("output,v")
	if string(got) != "edited" {
		t.Fatalf("output,v = %q, want %q", got, "edited")
	}
	for name := range mem.Files {
		if strings.Contains(name, ".gorcs-") {
			t.Fatalf("leaked staged temp file %q", name)
		}
	}
}

func TestFormatCanReplaceWriteOnlyOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "output,v")
	if err := os.WriteFile(output, []byte("before"), 0200); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(output)
	if err == nil {
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Skip("test environment can read a write-only file")
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	if err := runFormat(bytes.NewReader(truncatedDateTestFile), io.Discard, output, true, false, false, true, false, "-"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0200 {
		t.Errorf("output mode = %o, want 0200", got)
	}
	if err := os.Chmod(output, 0600); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, output, string(truncatedDateTestFile))
}

type formatWriterFunc func([]byte) (int, error)

func (f formatWriterFunc) Write(data []byte) (int, error) { return f(data) }

type formatReaderFunc func([]byte) (int, error)

func (f formatReaderFunc) Read(data []byte) (int, error) { return f(data) }
