package rcs

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

func TestJSONPhraseArchives(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"badmasters_hardlinks", "json_cvs_phrases"} {
		t.Run(name, func(t *testing.T) {
			fixture, err := txtarTests.ReadFile("testdata/txtar/" + name + ".txtar")
			if err != nil {
				t.Fatal(err)
			}
			ar, err := txtarfixture.Parse(fixture)
			if err != nil {
				t.Fatal(err)
			}
			originalArchive := ar.MustBytes(t, "input.rcs")
			originalJSON := ar.MustBytes(t, "expected.json")

			var restored File
			if err := json.Unmarshal(originalJSON, &restored); err != nil {
				t.Fatal(err)
			}
			reparsed, err := ParseFile(strings.NewReader(restored.String()))
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(reparsed)
			if err != nil {
				t.Fatal(err)
			}
			var want, got any
			if err := json.Unmarshal(originalJSON, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("restored archive changed JSON (-want +got):\n%s", diff)
			}
			if name == "json_cvs_phrases" {
				if diff := cmp.Diff(string(originalArchive), restored.String()); diff != "" {
					t.Errorf("restored archive bytes differ (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestJSONPhraseValuesRejectInvalidInput(t *testing.T) {
	t.Parallel()
	for _, input := range []string{`"word"`, `["word",null]`, `["word",12]`, `["word",{}]`} {
		values := PhraseValues{SimpleString("original")}
		if err := json.Unmarshal([]byte(input), &values); err == nil {
			t.Errorf("accepted malformed phrase values %s", input)
		}
		if diff := cmp.Diff(PhraseValues{SimpleString("original")}, values); diff != "" {
			t.Errorf("failed import changed values for %s (-want +got):\n%s", input, diff)
		}
	}
}
