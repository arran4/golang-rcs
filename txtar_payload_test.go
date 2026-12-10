package rcs

import (
	"embed"
	"strings"
	"testing"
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
			parts, err := readFixtureParts([]byte(strings.ReplaceAll(string(raw), "\n", ending)))
			if err != nil {
				t.Fatal(err)
			}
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
		{name: "duplicate", want: `duplicate entry "payload"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := fixturePayloadTests.ReadFile("testdata/txtar-payload/" + tc.name + ".txtar")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readFixtureParts(raw); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("readFixtureParts error = %v, want %q", err, tc.want)
			}
		})
	}
}
