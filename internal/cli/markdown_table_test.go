package cli

import (
	"bytes"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
)

func TestMarkdownRevisionTableEscapes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, author, state, commitID string
	}{
		{"pipes", "us|er", "Exp|Review", "ab|cd"},
		{"slashes and pipes", "us\\|er", "x\\\\|y|", "ab\\\\|cd"},
		{"legacy literal slashes", "us\\\\er", "E\\xp", "ab\\cd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.NewReplacer(
				"author user;", "author "+tc.author+";",
				"state Exp;", "state "+tc.state+";",
				"next\t;", "next\t;\ncommitid\t"+tc.commitID+";",
			).Replace(string(truncatedDateTestFile))
			var document, archive bytes.Buffer
			if err := runToMarkdown(strings.NewReader(input), &document, "-", false, "-"); err != nil {
				t.Fatal(err)
			}
			if err := runFromMarkdown(&document, &archive, "-", false, false, "-"); err != nil {
				t.Fatal(err)
			}
			restored, err := rcs.ParseFile(&archive)
			if err != nil {
				t.Fatal(err)
			}
			h := restored.RevisionHeads[0]
			if h.Author.String() != tc.author || h.State.String() != tc.state || h.CommitID.String() != tc.commitID {
				t.Errorf("metadata after round trip = %q, %q, %q, want %q, %q, %q",
					h.Author, h.State, h.CommitID, tc.author, tc.state, tc.commitID)
			}
		})
	}
}

func TestMarkdownRejectsExtraRevisionTableColumns(t *testing.T) {
	t.Parallel()
	var document, archive bytes.Buffer
	if err := runToMarkdown(bytes.NewReader(truncatedDateTestFile), &document, "-", false, "-"); err != nil {
		t.Fatal(err)
	}
	input := strings.Replace(document.String(), " | user | ", " | us|er | ", 1)
	err := runFromMarkdown(strings.NewReader(input), &archive, "-", false, false, "-")
	if err == nil || !strings.Contains(err.Error(), "too many revision table columns") || archive.Len() != 0 {
		t.Fatalf("error = %v, output size = %d, want malformed table error and no output", err, archive.Len())
	}
}
