package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestMarkdownForcedOutputPreservesConcurrentChanges(t *testing.T) {
	t.Parallel()
	var encoded, decoded bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(truncatedDateTestFile), &encoded, "-", false, "-"); err != nil {
		t.Fatal(err)
	}
	if err := runFromMarkdown(bytes.NewReader(encoded.Bytes()), &decoded, "-", false, false, "-"); err != nil {
		t.Fatal(err)
	}
	testForcedConversionOutput(t, []forcedOutputConversion{
		{"to-markdown", truncatedDateTestFile, encoded.Bytes(), func(in io.Reader, output string) error {
			return runToMarkdown(in, io.Discard, output, true, "-")
		}},
		{"from-markdown", encoded.Bytes(), decoded.Bytes(), func(in io.Reader, output string) error {
			return runFromMarkdown(in, io.Discard, output, true, false, "-")
		}},
	})
}

func TestMarkdownForcedOutputMemFSDetectsConcurrentChange(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	mem := NewMemFS(fstest.MapFS{
		"out.md": &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: stamp},
	})
	mutated := false
	rt := &Runtime{
		FS:     mem,
		Stdout: io.Discard,
		Stdin: io.MultiReader(formatReaderFunc(func([]byte) (int, error) {
			if !mutated {
				mutated = true
				mem.Files["out.md"] = &fstest.MapFile{Data: []byte("edited"), Mode: 0o600, ModTime: stamp}
			}
			return 0, io.EOF
		}), bytes.NewReader(truncatedDateTestFile)),
	}
	if err := runToMarkdownWithRuntime(rt, "out.md", true, "-"); err == nil || !strings.Contains(err.Error(), "while preparing the update") {
		t.Fatalf("runToMarkdownWithRuntime error = %v, want destination change error", err)
	}
	got, _ := mem.ReadFile("out.md")
	if string(got) != "edited" {
		t.Fatalf("out.md = %q, want %q", got, "edited")
	}
}
