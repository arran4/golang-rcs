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

//go:embed testdata/lock-administration.txtar
var lockAdministrationFixture []byte

func TestLockAdministration(t *testing.T) {
	t.Setenv("USER", "tester")
	fixture := make(map[string][]byte)
	for _, part := range txtar.Parse(lockAdministrationFixture).Files {
		fixture[part.Name] = part.Data
	}
	legacyLayout := func(data []byte) []byte {
		data = bytes.ReplaceAll(data, []byte("head\t"), []byte("head  \t"))
		data = bytes.ReplaceAll(data, []byte("@tip\n@"), []byte("@tip\x00\xff\n@"))
		return bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	}
	for _, tc := range []struct {
		name, before, after, working string
		args                         []string
		status                       int
		layout                       func([]byte) []byte
	}{
		{name: "move", before: "input", after: "move", args: []string{"lock", "--revision", "1.3"}},
		{name: "first lock", before: "empty", after: "single", args: []string{"lock", "--revision", "1.1"}},
		{name: "keep existing", before: "single", after: "keep", args: []string{"lock", "--keep-existing", "--revision", "1.3"}},
		{name: "repeat additional lock", before: "keep", after: "keep", args: []string{"lock", "--keep-existing", "--revision", "1.3"}},
		{name: "repeat first owned lock", before: "keep", after: "keep", args: []string{"lock", "--revision", "1.1"}},
		{name: "unknown revision", before: "input", after: "input", args: []string{"lock", "--revision", "9.9"}, status: 1},
		{name: "occupied revision", before: "input", after: "input", args: []string{"lock", "--revision", "1.2"}, status: 1},
		{name: "missing revision", before: "input", after: "input", args: []string{"lock"}, status: 1},
		{name: "unlock one of two", before: "keep", after: "single", args: []string{"unlock", "--revision", "1.3"}},
		{name: "preserve foreign lock", before: "input", after: "input", args: []string{"unlock", "--revision", "1.2"}},
		{name: "enable strict locking", before: "nonstrict", after: "single", args: []string{"strict"}},
		{name: "repeat strict", before: "single", after: "single", args: []string{"strict"}},
		{name: "disable strict locking", before: "single", after: "nonstrict", args: []string{"nonstrict"}},
		{name: "repeat nonstrict", before: "nonstrict", after: "nonstrict", args: []string{"nonstrict"}},
		{name: "move with mixed spacing and binary data", before: "input", after: "move", args: []string{"lock", "--revision", "1.3"}, layout: legacyLayout},
		{name: "unlock with inline locks", before: "keep", after: "single", args: []string{"unlock", "--revision", "1.3"}, layout: func(data []byte) []byte {
			return bytes.ReplaceAll(data, []byte("\n\ttester:"), []byte(" \ttester:"))
		}},
		{name: "remove standalone strict", before: "single", after: "nonstrict", args: []string{"nonstrict"}, layout: func(data []byte) []byte {
			return legacyLayout(bytes.ReplaceAll(data, []byte("; strict;"), []byte(";\n \tstrict; \t")))
		}},
		{name: "insert missing locks field", before: "empty", after: "single", args: []string{"lock", "--revision", "1.1"}, layout: func(data []byte) []byte {
			data = bytes.ReplaceAll(data, []byte("locks; strict;"), []byte("strict;"))
			return bytes.ReplaceAll(data, []byte("tester:1.1; strict;"), []byte("tester:1.1;\nstrict;"))
		}},
		{name: "clean preserves working file", before: "keep", after: "single", args: []string{"clean"}},
		{name: "clear alias preserves working file", before: "keep", after: "single", args: []string{"clear"}},
		{name: "clean modified file", before: "keep", after: "keep", working: "modified.work", args: []string{"clean"}, status: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "work.c,v")
			work := archive[:len(archive)-2]
			before, want := fixture[tc.before+".rcs"], fixture[tc.after+".rcs"]
			working := tc.working
			if working == "" {
				working = "tip.work"
			}
			wantWork := fixture[working]
			if before == nil || want == nil || wantWork == nil {
				t.Fatal("missing archive or working fixture")
			}
			if tc.layout != nil {
				before, want = tc.layout(before), tc.layout(want)
			}
			if err := os.WriteFile(archive, before, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(work, wantWork, 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			args := append([]string{"locks"}, tc.args...)
			args = append(args, work)
			if status := generatedRunWithStreams(args, &stdout, &stderr); status != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", status, tc.status, stderr.String())
			}
			got, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
			gotWork, err := os.ReadFile(work)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(wantWork, gotWork) {
				t.Error("working file was modified")
			}
		})
	}
}
