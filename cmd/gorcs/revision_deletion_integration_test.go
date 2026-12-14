package main

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/revision-deletion.txtar
var revisionDeletionFixture []byte

func TestRevisionDeletionAgainstGNU(t *testing.T) {
	ar, err := txtarfixture.Parse(revisionDeletionFixture)
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range strings.Split(strings.TrimSpace(ar.MustString(t, "cases.txt")), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || len(fields) > 4 {
			t.Fatalf("invalid fixture case %q", line)
		}
		name, source, selector := fields[0], fields[1], fields[2]
		t.Run(name, func(t *testing.T) {
			original := ar.MustBytes(t, source+".rcs")
			wantArchive := original
			wantError := len(fields) == 4
			if !wantError {
				wantArchive = ar.MustBytes(t, name+".rcs")
			}
			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			workingData := ar.MustBytes(t, "work.txt")
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: original, Mode: 0o640, ModTime: old},
				"work/input.txt":   &fstest.MapFile{Data: workingData, Mode: 0o640, ModTime: old},
			})
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				[]string{"revisions", "delete", "-o" + selector, "input.txt"},
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			if (status != 0) != wantError {
				t.Fatalf("delete %q status=%d stderr=%q, want error = %v", selector, status, stderr.String(), wantError)
			}
			if content, err := mem.ReadFile("work/input.txt"); err != nil || !bytes.Equal(content, workingData) {
				t.Fatalf("working content = %q, %v", content, err)
			}
			if info, err := mem.Stat("work/input.txt"); err != nil || !info.ModTime().Equal(old) {
				t.Fatalf("working file metadata = %v, %v", info, err)
			}

			actual, err := mem.ReadFile("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			if delta := cmp.Diff(string(wantArchive), string(actual)); delta != "" {
				t.Errorf("archive bytes (-GNU +gorcs):\n%s", delta)
			}
			info, err := mem.Stat("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o640 {
				t.Errorf("archive mode = %o, want 640", info.Mode().Perm())
			}
			if bytes.Equal(wantArchive, original) && !info.ModTime().Equal(old) {
				t.Errorf("archive was rewritten without an edit: modification time = %v", info.ModTime())
			}
			got := parseArchiveBytes(t, actual)
			want, err := rcs.ParseFile(bytes.NewReader(wantArchive))
			if err != nil {
				t.Fatalf("parse native result: %v", err)
			}
			if delta := cmp.Diff(want.RevisionHeads, got.RevisionHeads); delta != "" {
				t.Errorf("revision graph and metadata (-GNU +gorcs):\n%s", delta)
			}
			if delta := cmp.Diff(want.Symbols, got.Symbols); delta != "" {
				t.Errorf("symbols (-GNU +gorcs):\n%s", delta)
			}
			if got.Head != want.Head || got.Branch != want.Branch || got.Expand != want.Expand {
				t.Errorf("header head/branch/expand = %q/%q/%q, want %q/%q/%q", got.Head, got.Branch, got.Expand, want.Head, want.Branch, want.Expand)
			}
			for _, revision := range got.RevisionHeads {
				id := revision.Revision.String()
				expected := ar.MustString(t, name+"."+id)
				co, err := got.Checkout("", rcs.WithRevision(id))
				if err != nil || co.Content != expected {
					t.Errorf("checkout %s = %+v, %v, want %q", id, co, err, expected)
				}
			}
		})
	}

	t.Run("preserve mixed header layout", func(t *testing.T) {
		legacyLayout := func(data []byte) []byte {
			data = bytes.Replace(data, []byte("head\t"), []byte("head  \t"), 1)
			return bytes.Replace(data, []byte("access;\n"), []byte("access\n\talice\r\n\tbob;\r\n"), 1)
		}
		mem := cli.NewMemFS(fstest.MapFS{
			"work/input.txt,v": &fstest.MapFile{Data: legacyLayout(ar.MustBytes(t, "trunk.rcs")), Mode: 0o600},
		})
		var stdout, stderr bytes.Buffer
		if status := generatedRunWithRuntime(
			[]string{"revisions", "delete", "--range", "1.5", "input.txt,v"},
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
		); status != 0 {
			t.Fatalf("status=%d stderr=%q", status, stderr.String())
		}
		if got, err := mem.ReadFile("work/input.txt,v"); err != nil || !bytes.Equal(got, legacyLayout(ar.MustBytes(t, "head.rcs"))) {
			t.Errorf("unrelated archive formatting changed: %v", err)
		}
	})

	for _, tc := range []struct {
		name, field, invalid, wantError string
	}{
		{"invalid link", "next\t1.4;", "next\t1.5;", "invalid next link"},
		{"malformed affected delta", "text\n@d1 1\n", "text\n@x1 1\n", "invalid delta command"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := ar.MustBytes(t, "trunk.rcs")
			damaged := bytes.Replace(source, []byte(tc.field), []byte(tc.invalid), 1)
			if bytes.Equal(source, damaged) {
				t.Fatalf("fixture has no %q field", tc.field)
			}
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: damaged, Mode: 0o600},
			})
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				[]string{"revisions", "delete", "-o1.5", "input.txt,v"},
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			if status == 0 || !strings.Contains(stderr.String(), tc.wantError) {
				t.Fatalf("delete status=%d stderr=%q, want %q", status, stderr.String(), tc.wantError)
			}
			if got, err := mem.ReadFile("work/input.txt,v"); err != nil || !bytes.Equal(got, damaged) {
				t.Errorf("archive changed after refusing edit: %v", err)
			}
		})
	}
}
