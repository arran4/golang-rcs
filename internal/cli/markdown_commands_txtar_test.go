package cli

import (
	"bytes"
	"embed"
	"io/fs"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/markdown_*.txtar
var markdownFixtures embed.FS

func TestMarkdownTxtar(t *testing.T) {
	files, err := fs.Glob(markdownFixtures, "testdata/markdown_*.txtar")
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			data, err := markdownFixtures.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var inputRCS, legacyMD []byte
			for _, file := range txtar.Parse(data).Files {
				switch file.Name {
				case "input.rcs":
					inputRCS = file.Data
				case "expected.md":
					legacyMD = file.Data
				}
			}
			if inputRCS == nil || legacyMD == nil {
				t.Fatal("missing input.rcs or expected.md in txtar")
			}

			t.Run("legacy Markdown", func(t *testing.T) {
				parsed, err := parseMarkdownFile(bytes.NewReader(legacyMD))
				if err != nil {
					t.Fatal(err)
				}
				document, err := rcsFileToMarkdown(parsed)
				if err != nil {
					t.Fatal(err)
				}
				if diff := cmp.Diff(normalizeMarkdownLayout(string(legacyMD)), normalizeMarkdownLayout(document)); diff != "" {
					t.Errorf("legacy Markdown import changed (-want +got):\n%s", diff)
				}
			})

			t.Run("archive round trip", func(t *testing.T) {
				original, err := rcs.ParseFile(bytes.NewReader(inputRCS))
				if err != nil {
					t.Fatal(err)
				}
				var document, output bytes.Buffer
				if err := runToMarkdown(bytes.NewReader(inputRCS), &document, "", false, "-"); err != nil {
					t.Fatal(err)
				}
				if err := runFromMarkdown(&document, &output, "", false, false, "-"); err != nil {
					t.Fatal(err)
				}
				restored, err := rcs.ParseFile(&output)
				if err != nil {
					t.Fatal(err)
				}
				if diff := cmp.Diff(original, restored,
					cmpopts.IgnoreFields(rcs.File{}, "Access", "FileFormattingOptions"),
					cmpopts.IgnoreFields(rcs.RevisionHead{}, "RevisionHeadFormattingOptions"),
					cmpopts.IgnoreFields(rcs.RevisionContent{}, "RevisionContentFormattingOptions"),
					cmpopts.EquateEmpty(),
				); diff != "" {
					t.Errorf("archive round trip changed fields (-want +got):\n%s", diff)
				}
			})
		})
	}
}

func normalizeMarkdownLayout(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return strings.TrimRight(s, "\n")
}
