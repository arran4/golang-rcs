package rcs

import (
	"embed"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"

	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/txtar-payload/*.txtar
var fixturePayloadTests embed.FS

func TestReadFixtureParts(t *testing.T) {
	t.Run("preserves entry bytes", func(t *testing.T) {
		raw, err := fixturePayloadTests.ReadFile("testdata/txtar-payload/valid.txtar")
		if err != nil {
			t.Fatal(err)
		}
		for _, ending := range []string{"\n", "\r\n"} {
			archive, err := txtarfixture.Parse([]byte(strings.ReplaceAll(string(raw), "\n", ending)))
			if err != nil {
				t.Fatal(err)
			}
			parts := archive.StringMap()
			if got, want := parts["plain.txt"], "line"+ending+ending; got != want {
				t.Errorf("plain.txt = %q, want %q", got, want)
			}
			if got, want := parts["binary"], "a\r\n\n\x00\xff@b"; got != want {
				t.Errorf("binary = %q, want %q", got, want)
			}
		}
	})

	for _, tc := range []struct {
		name string
		want string
	}{
		{name: "malformed", want: `decode "binary.base64"`},
		{name: "duplicate", want: `duplicate logical entry "payload"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := fixturePayloadTests.ReadFile("testdata/txtar-payload/" + tc.name + ".txtar")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := txtarfixture.Parse(raw); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("txtarfixture.Parse error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTxtarJSONRepresentationEquivalence(t *testing.T) {
	inputRCS := "head\t1.1;\naccess;\nsymbols;\nlocks; strict;\ncomment\t@# @;\n\n\n1.1\ndate\t2020.01.01.00.00.00;\tauthor tester;\tstate Exp;\nbranches;\nnext\t;\n\n\ndesc\n@@\n\n\n1.1\nlog\n@initial\n@\ntext\n@hello\n@\n"
	expectedJSON := `{"Access":true,"AccessUsers":null,"Branch":"","Comment":"# ","Description":"","EndOfFileNewLineOffset":-1,"Expand":"","Head":"1.1","Integrity":"","Locks":[],"NewLine":"\n","RevisionContents":[{"Log":"initial\n","Revision":"1.1","Text":"hello\n"}],"RevisionHeads":[{"Author":"tester","Branches":[],"CommitID":"","Date":"2020.01.01.00.00.00","NextRevision":"","Revision":"1.1","State":"Exp"}],"Strict":true,"Symbols":[]}` + "\n"

	cases := []struct {
		section string
		body    string
	}{
		{section: "expected.json", body: expectedJSON},
		{section: "expected.json.quote", body: strconv.Quote(expectedJSON) + "\n"},
		{section: "expected.json.base64", body: base64.StdEncoding.EncodeToString([]byte(expectedJSON)) + "\n"},
	}

	for _, tc := range cases {
		t.Run(tc.section, func(t *testing.T) {
			payload := "-- input,v --\n" + inputRCS + "-- tests.txt --\nrcs to json\n-- " + tc.section + " --\n" + tc.body
			ar, err := txtarfixture.Parse([]byte(payload))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			testRCSToJSON(t, ar.StringMap(), map[string]bool{})
		})
	}
}
