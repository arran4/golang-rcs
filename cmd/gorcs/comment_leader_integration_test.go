package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/comment-leader.txtar
var commentLeaderFixture []byte

func TestCommentLeaderEdits(t *testing.T) {
	legacyLayout := func(data []byte) []byte {
		data = bytes.ReplaceAll(data, []byte("head\t1.1;"), []byte("head \t 1.1;"))
		data = bytes.ReplaceAll(data, []byte("comment\t"), []byte("comment \t "))
		data = bytes.ReplaceAll(data, []byte("example"), []byte("example\x00\xff"))
		return bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	}
	inlineLayout := func(data []byte) []byte {
		data = bytes.ReplaceAll(data, []byte(";\ncomment\t"), []byte("; comment\t"))
		return bytes.ReplaceAll(data, []byte(";\nexpand\t"), []byte("; expand\t"))
	}

	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(commentLeaderFixture).Files {
		parts[entry.Name] = entry.Data
	}
	path := filepath.Join(t.TempDir(), "example.sh,v")
	for _, tc := range []struct {
		name   string
		source string
		args   []string
		want   string
		status int
		layout func([]byte) []byte
	}{
		{name: "set", args: []string{"-c", "@rem; "}, want: "set.rcs"},
		{name: "clear", source: "set.rcs", args: []string{"--leader="}, want: "clear.rcs"},
		{name: "hash", args: []string{"-c# "}, want: "hash.rcs"},
		{name: "hash without trailing space", args: []string{"-c#"}, want: "tight-hash.rcs"},
		{name: "C style", args: []string{"--leader", "/* "}, want: "c-style.rcs"},
		{name: "slashes", args: []string{"-c// "}, want: "slash.rcs"},
		{name: "replace existing leader", source: "c-style.rcs", args: []string{"-c// "}, want: "replace.rcs"},
		{name: "REM", args: []string{"-cREM "}, want: "rem.rcs"},
		{name: "semicolons", args: []string{"-c;; "}, want: "semicolon.rcs"},
		{name: "single quote", args: []string{"-c' "}, want: "single-quote.rcs"},
		{name: "replace in legacy layout", args: []string{"-c", "@rem; "}, want: "set.rcs", layout: legacyLayout},
		{name: "clear in legacy layout", source: "set.rcs", args: []string{"--leader="}, want: "clear.rcs", layout: legacyLayout},
		{name: "repeat in legacy layout", args: []string{"-c# "}, want: "input.rcs", layout: legacyLayout},
		{name: "clear absent leader", source: "clear.rcs", args: []string{"--leader="}, want: "clear.rcs", layout: legacyLayout},
		{name: "clear an explicit empty leader", args: []string{"--leader="}, want: "clear.rcs", layout: func(data []byte) []byte {
			return bytes.ReplaceAll(data, []byte("comment\t@# @;"), []byte("comment\t@@;"))
		}},
		{name: "insert at the end of the header", source: "clear.rcs", args: []string{"-c# "}, want: "input.rcs"},
		{name: "insert before expand", source: "expand.rcs", args: []string{"-c# "}, want: "insert.rcs"},
		{name: "insert before inline expand", source: "expand.rcs", args: []string{"-c# "}, want: "insert.rcs", layout: inlineLayout},
		{name: "clear inline comment", source: "set.rcs", args: []string{"--leader="}, want: "clear.rcs", layout: func(data []byte) []byte {
			return bytes.ReplaceAll(data, []byte(";\ncomment\t"), []byte(";comment\t"))
		}},
		{name: "malformed comment", args: []string{"-c# "}, want: "input.rcs", status: 1, layout: func(data []byte) []byte {
			return bytes.ReplaceAll(data, []byte("comment\t@"), []byte("comment\t!"))
		}},
		{name: "missing leader", want: "input.rcs", status: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.source
			if input == "" {
				input = "input.rcs"
			}
			original, want := parts[input], parts[tc.want]
			if original == nil || want == nil {
				t.Fatalf("missing fixture snapshot %s or %s", input, tc.want)
			}
			if tc.layout != nil {
				original, want = tc.layout(original), tc.layout(want)
			}
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"comment", "leader", "set"}, tc.args...)
			args = append(args, path)
			var stdout, stderr bytes.Buffer
			if status := generatedRunWithStreams(args, &stdout, &stderr); status != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", status, tc.status, stderr.String())
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(data)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
