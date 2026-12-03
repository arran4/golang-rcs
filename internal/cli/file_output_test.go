package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type forcedOutputConversion struct {
	name  string
	input []byte
	want  []byte
	run   func(io.Reader, string) error
}

func testForcedConversionOutput(t *testing.T, conversions []forcedOutputConversion) {
	t.Helper()
	for _, conversion := range conversions {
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
