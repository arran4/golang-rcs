package cli

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

//go:embed testdata/markdown_metadata.go,v
var markdownMetadataArchive []byte

func TestMarkdownMetadata(t *testing.T) {
	t.Parallel()
	original, err := rcs.ParseFile(bytes.NewReader(markdownMetadataArchive))
	if err != nil {
		t.Fatal(err)
	}
	var document bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(markdownMetadataArchive), &document, "-", false, "-"); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{document.String(), strings.ReplaceAll(document.String(), "\n", "\r\n")} {
		var output bytes.Buffer
		if err := runFromMarkdown(strings.NewReader(input), &output, "-", false, false, "-"); err != nil {
			t.Fatal(err)
		}
		restored, err := rcs.ParseFile(&output)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(original.Integrity, restored.Integrity); diff != "" {
			t.Errorf("integrity changed (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(original.RevisionHeads, restored.RevisionHeads,
			cmpopts.IgnoreFields(rcs.RevisionHead{}, "RevisionHeadFormattingOptions"),
		); diff != "" {
			t.Errorf("revision metadata changed (-want +got):\n%s", diff)
		}
	}
}

func TestMarkdownRejectsMalformedRevisionPhrases(t *testing.T) {
	t.Parallel()
	var document bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(markdownMetadataArchive), &document, "-", false, "-"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, before, after, want string
	}{
		{"missing terminator", "> empty-extension;", "> empty-extension @unfinished", "phrase \"empty-extension\""},
		{"reserved header", "> owner 640;", "> next 1.3;", "reserved revision key \"next\""},
		{"duplicate known phrase", "> owner 640;", "> owner 640;\n> owner 100;", "duplicate phrase \"owner\""},
		{"empty block", "> owner;\n> extra @first revision@;\n", "", "missing revision phrase block"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(document.String(), tc.before) {
				t.Fatalf("export did not contain %q", tc.before)
			}
			input := strings.Replace(document.String(), tc.before, tc.after, 1)
			var output bytes.Buffer
			err := runFromMarkdown(strings.NewReader(input), &output, "-", false, false, "-")
			if err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 {
				t.Errorf("import error = %v, output size = %d, want %q and no output", err, output.Len(), tc.want)
			}
		})
	}
}
