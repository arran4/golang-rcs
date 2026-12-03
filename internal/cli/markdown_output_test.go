package cli

import (
	"bytes"
	"io"
	"testing"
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
