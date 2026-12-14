package txtarfixture

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
)

func TestParseRepresentationsAndExactBytes(t *testing.T) {
	raw := strings.Join([]string{
		"-- plain.txt --",
		"line  ",
		"\tindented\t",
		"-- quoted.txt.quote --",
		`"first\r\n-- fake.txt --\r\nlast"`,
		"-- multiline.txt.quote --",
		`"row1\r\n"`,
		`"row2"`,
		"-- empty.txt --",
		"-- empty.quote --",
		`""`,
		"-- binary.bin.base64 --",
		"YQr/AA==",
		"-- expected.json.base64 --",
		"eyJvayI6dHJ1ZX0K",
		"-- exit.status --",
		"2",
		"-- expected_generator.txt --",
		"GNU RCS 5.10.1",
		"",
	}, "\n")

	for _, eol := range []string{"\n", "\r\n"} {
		t.Run("eol="+strings.ReplaceAll(strings.ReplaceAll(eol, "\r", "CR"), "\n", "LF"), func(t *testing.T) {
			ar, err := Parse([]byte(strings.ReplaceAll(raw, "\n", eol)))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			// Note: TXTAR container replaces \n with eol in literal entries when tested across line endings.
			if got, ok := ar.Bytes("plain.txt"); !ok || string(got) != "line  "+eol+"\tindented\t"+eol {
				t.Fatalf("plain.txt = %q (ok=%v)", got, ok)
			}
			if got := ar.MustBytes(t, "quoted.txt"); string(got) != "first\r\n-- fake.txt --\r\nlast" {
				t.Fatalf("quoted.txt = %q", got)
			}
			if got := ar.MustBytes(t, "multiline.txt"); string(got) != "row1\r\nrow2" {
				t.Fatalf("multiline.txt = %q", got)
			}
			if got, ok := ar.Bytes("empty.txt"); !ok || len(got) != 0 {
				t.Fatalf("empty.txt = %q (ok=%v), want empty", got, ok)
			}
			if got, ok := ar.Bytes("empty"); !ok || len(got) != 0 {
				t.Fatalf("empty = %q (ok=%v), want empty", got, ok)
			}
			if got := ar.MustBytes(t, "binary.bin"); !bytes.Equal(got, []byte{'a', '\n', 0xff, 0x00}) {
				t.Fatalf("binary.bin = %v", got)
			}
			if got := ar.MustBytes(t, "expected.json"); string(got) != "{\"ok\":true}\n" {
				t.Fatalf("expected.json = %q", got)
			}
			if code, err := ar.OptionalStatus("exit.status"); err != nil || code != 2 {
				t.Fatalf("OptionalStatus(exit.status) = %d, %v", code, err)
			}
			if code, err := ar.OptionalStatus("missing.status"); err != nil || code != 0 {
				t.Fatalf("OptionalStatus(missing.status) = %d, %v", code, err)
			}
			if got := ar.OptionalBytes("stdout", "expected.out"); got != nil {
				t.Fatalf("OptionalBytes missing = %v, want nil", got)
			}
			if name, gen, ok := ar.Generator(); !ok || name != "expected_generator.txt" || !strings.Contains(string(gen), "GNU RCS") {
				t.Fatalf("Generator() = %q, %q, %v", name, gen, ok)
			}

			mfs := ar.MapFS()
			data, err := fs.ReadFile(mfs, "quoted.txt")
			if err != nil || string(data) != "first\r\n-- fake.txt --\r\nlast" {
				t.Fatalf("MapFS ReadFile(quoted.txt) = %q, %v", data, err)
			}
		})
	}
}

func TestParseChainedSuffixes(t *testing.T) {
	raw := "-- data.json.base64.quote --\n\"ZXhhbXBsZQo=\"\n"
	ar, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got := ar.MustString(t, "data.json"); got != "example\n" {
		t.Fatalf("data.json = %q, want %q", got, "example\n")
	}
}

func TestParseSubMapFSAndRepresentationEquivalence(t *testing.T) {
	literal := "-- input/a.txt --\nalpha\n"
	quoted := "-- input/a.txt.quote --\n\"alpha\\n\"\n"
	b64 := "-- input/a.txt.base64 --\nYWxwaGEK\n"

	var decoded [][]byte
	for _, raw := range []string{literal, quoted, b64} {
		ar, err := Parse([]byte(raw))
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", raw, err)
		}
		sub := ar.SubMapFS("input/")
		got, err := fs.ReadFile(sub, "a.txt")
		if err != nil {
			t.Fatalf("ReadFile failed: %v", err)
		}
		decoded = append(decoded, got)
	}
	if !bytes.Equal(decoded[0], decoded[1]) || !bytes.Equal(decoded[0], decoded[2]) {
		t.Fatalf("representation mismatch: %q vs %q vs %q", decoded[0], decoded[1], decoded[2])
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "malformed base64",
			raw:  "-- payload.base64 --\nnot-valid!\n",
			want: `decode "payload.base64"`,
		},
		{
			name: "malformed quote",
			raw:  "-- payload.quote --\nunquoted text\n",
			want: `decode "payload.quote"`,
		},
		{
			name: "single rune quote rejected",
			raw:  "-- payload.quote --\n'a'\n",
			want: `decode "payload.quote"`,
		},
		{
			name: "empty quote section rejected",
			raw:  "-- payload.quote --\n   \n",
			want: `empty quoted payload`,
		},
		{
			name: "exact duplicate",
			raw:  "-- dup.txt --\na\n-- dup.txt --\nb\n",
			want: `duplicate logical entry "dup.txt"`,
		},
		{
			name: "suffix collision literal vs base64",
			raw:  "-- payload --\na\n-- payload.base64 --\nYQ==\n",
			want: `duplicate logical entry "payload"`,
		},
		{
			name: "suffix collision quote vs base64",
			raw:  "-- payload.quote --\n\"a\"\n-- payload.base64 --\nYQ==\n",
			want: `duplicate logical entry "payload"`,
		},
		{
			name: "missing logical name",
			raw:  "-- .base64 --\nYQ==\n",
			want: `missing logical name`,
		},
		{
			name: "parent traversal",
			raw:  "-- ../escape.txt --\na\n",
			want: `invalid path`,
		},
		{
			name: "nested traversal",
			raw:  "-- dir/../escape.txt --\na\n",
			want: `invalid path`,
		},
		{
			name: "absolute path",
			raw:  "-- /etc/passwd --\na\n",
			want: `invalid path`,
		},
		{
			name: "backslash path",
			raw:  "-- a\\b.txt --\na\n",
			want: `invalid path`,
		},
		{
			name: "empty path segment",
			raw:  "-- a//b.txt --\na\n",
			want: `invalid path`,
		},
		{
			name: "trailing slash",
			raw:  "-- dir/ --\na\n",
			want: `invalid path`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Parse error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOptionalStatusInvalid(t *testing.T) {
	ar, err := Parse([]byte("-- status --\nabc\n-- empty.status --\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ar.OptionalStatus("status"); err == nil {
		t.Fatal("expected error for non-integer status")
	}
	if _, err := ar.OptionalStatus("empty.status"); err == nil {
		t.Fatal("expected error for empty status entry")
	}
}
