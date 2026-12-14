package main

import (
	"bytes"
	_ "embed"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/lock-administration.txtar
var lockAdministrationFixture []byte

func TestLockAdministration(t *testing.T) {
	ar, err := txtarfixture.Parse(lockAdministrationFixture)
	if err != nil {
		t.Fatal(err)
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
			before, want := ar.MustBytes(t, tc.before+".rcs"), ar.MustBytes(t, tc.after+".rcs")
			working := tc.working
			if working == "" {
				working = "tip.work"
			}
			wantWork := ar.MustBytes(t, working)
			if tc.layout != nil {
				before, want = tc.layout(before), tc.layout(want)
			}
			mem := cli.NewMemFS(fstest.MapFS{
				"work/work.c,v": &fstest.MapFile{Data: before, Mode: 0o600},
				"work/work.c":   &fstest.MapFile{Data: wantWork, Mode: 0o600},
			})
			var stdout, stderr bytes.Buffer
			args := append([]string{"locks"}, tc.args...)
			args = append(args, "work.c")
			rt := &cli.Runtime{
				FS:     mem,
				Dir:    "work",
				Stdout: &stdout,
				Stderr: &stderr,
				Getenv: func(k string) string {
					if k == "USER" {
						return "tester"
					}
					return ""
				},
			}
			if status := generatedRunWithRuntime(args, rt); status != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", status, tc.status, stderr.String())
			}
			got, err := mem.ReadFile("work/work.c,v")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
			gotWork, err := mem.ReadFile("work/work.c")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(wantWork, gotWork) {
				t.Error("working file was modified")
			}
		})
	}
}
