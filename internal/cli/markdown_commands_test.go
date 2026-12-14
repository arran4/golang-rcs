package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestMarkdownQuotedBytes(t *testing.T) {
	t.Parallel()
	input := strings.NewReplacer(
		"@# @", "@# \t@",
		"@Description\n@", "@\r\n  description \t\n\n@",
		"@Initial revision\n@", "@  log\r\n> quoted line \r\n\r\n@",
		"@Content\n@", "@raw \xff\x00 and @@\r\n## Header\n\nno final LF \t@",
	).Replace(string(truncatedDateTestFile))
	archive, err := rcs.ParseFile(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var document bytes.Buffer
	if err := runToMarkdown(strings.NewReader(input), &document, "", false, "-"); err != nil {
		t.Fatal(err)
	}

	documents := map[string]string{
		"LF document":   document.String(),
		"CRLF document": strings.ReplaceAll(document.String(), "\n", "\r\n"),
		"no final LF":   strings.TrimSuffix(document.String(), "\n"),
	}
	for name, input := range documents {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			if err := runFromMarkdown(strings.NewReader(input), &output, "", false, false, "-"); err != nil {
				t.Fatal(err)
			}
			restored, err := rcs.ParseFile(&output)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(archive.Description, restored.Description); diff != "" {
				t.Errorf("description changed (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(archive.Comment, restored.Comment); diff != "" {
				t.Errorf("comment leader changed (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(archive.RevisionContents, restored.RevisionContents,
				cmpopts.IgnoreFields(rcs.RevisionContent{}, "RevisionContentFormattingOptions")); diff != "" {
				t.Errorf("revision contents changed (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMarkdownLongQuotedLine(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("x", 10*1024*1024+1)
	input := bytes.Replace(truncatedDateTestFile, []byte("@Content\n@"), []byte("@"+line+"@"), 1)
	archive, err := rcs.ParseFile(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	document, err := rcsFileToMarkdown(archive)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := parseMarkdownFile(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.RevisionContents) != 1 || restored.RevisionContents[0].Text != line {
		t.Fatal("round trip changed the long revision line")
	}
}

func TestMarkdownReadError(t *testing.T) {
	t.Parallel()
	readErr := errors.New("read failed")
	var document bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(truncatedDateTestFile), &document, "", false, "-"); err != nil {
		t.Fatal(err)
	}
	assertMarkdownFailure(t, readErr, func(output io.Writer) error {
		input := io.MultiReader(&document, iotest.ErrReader(readErr))
		return runFromMarkdown(input, output, "", false, false, "-")
	})
	assertMarkdownFailure(t, readErr, func(output io.Writer) error {
		input := io.MultiReader(bytes.NewReader(truncatedDateTestFile), iotest.ErrReader(readErr))
		return runToMarkdown(input, output, "", false, "-")
	})
}

func assertMarkdownFailure(t *testing.T, want error, run func(io.Writer) error) {
	t.Helper()
	var output bytes.Buffer
	if err := run(&output); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
	if output.Len() != 0 {
		t.Errorf("wrote %d bytes after input failure", output.Len())
	}
}

type markdownErrorWriter struct {
	err error
}

func (w markdownErrorWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestMarkdownStdoutError(t *testing.T) {
	t.Parallel()
	writeErr := errors.New("write failed")
	writer := markdownErrorWriter{err: writeErr}
	var document bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(truncatedDateTestFile), &document, "", false, "-"); err != nil {
		t.Fatal(err)
	}
	if err := runToMarkdown(bytes.NewReader(truncatedDateTestFile), writer, "", false, "-"); !errors.Is(err, writeErr) {
		t.Errorf("to-markdown error = %v, want %v", err, writeErr)
	}
	if err := runFromMarkdown(&document, writer, "", false, false, "-"); !errors.Is(err, writeErr) {
		t.Errorf("from-markdown error = %v, want %v", err, writeErr)
	}
}
