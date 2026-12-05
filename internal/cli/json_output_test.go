package cli

import (
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJSONForcedOutputPreservesConcurrentChanges(t *testing.T) {
	t.Parallel()
	archive, err := base64.StdEncoding.DecodeString(jsonBinaryArchiveBase64)
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := runToJSON(bytes.NewReader(archive), &encoded, "-", false, false, false, "-"); err != nil {
		t.Fatal(err)
	}
	for _, conversion := range []struct {
		name  string
		input []byte
		want  []byte
		run   func(io.Reader, string) error
	}{
		{"to-json", archive, encoded.Bytes(), func(in io.Reader, output string) error {
			return runToJSON(in, io.Discard, output, true, false, false, "-")
		}},
		{"from-json", encoded.Bytes(), archive, func(in io.Reader, output string) error {
			return runFromJSON(in, io.Discard, output, true, false, "-")
		}},
	} {
		t.Run(conversion.name, func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				start string
				edit  string
			}{
				{name: "unchanged", start: "before"},
				{name: "same size edit", start: "before", edit: "edited"},
				{name: "created during conversion", edit: "appeared"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					output := filepath.Join(dir, "output")
					stamp := time.Unix(1700000000, 0)
					write := func(content string) error {
						if err := os.WriteFile(output, []byte(content), 0600); err != nil {
							return err
						}
						return os.Chtimes(output, stamp, stamp)
					}
					if tc.start != "" {
						if err := write(tc.start); err != nil {
							t.Fatal(err)
						}
					}
					var input io.Reader = bytes.NewReader(conversion.input)
					if tc.edit != "" {
						beforeRead := formatReaderFunc(func([]byte) (int, error) {
							if err := write(tc.edit); err != nil {
								return 0, err
							}
							return 0, io.EOF
						})
						input = io.MultiReader(beforeRead, input)
					}

					err := conversion.run(input, output)
					if tc.edit == "" {
						if err != nil {
							t.Fatal(err)
						}
						assertFileContent(t, output, string(conversion.want))
					} else {
						if err == nil || !strings.Contains(err.Error(), "while preparing the update") {
							t.Errorf("conversion error = %v, want a destination change error", err)
						}
						assertFileContent(t, output, tc.edit)
					}
					entries, err := os.ReadDir(dir)
					if err != nil || len(entries) != 1 {
						t.Errorf("directory after conversion = %v, %v", entries, err)
					}
				})
			}
		})
	}
}
