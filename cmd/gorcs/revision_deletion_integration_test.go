package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/revision-deletion.txtar
var revisionDeletionFixture []byte

func TestRevisionDeletionAgainstGNU(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, entry := range txtar.Parse(revisionDeletionFixture).Files {
		name, encoded := strings.CutSuffix(entry.Name, ".base64")
		if !encoded {
			fixture[name] = entry.Data
			continue
		}
		contents, err := base64.StdEncoding.DecodeString(string(entry.Data))
		if err != nil {
			t.Fatalf("decode %s: %v", entry.Name, err)
		}
		fixture[name] = contents
	}
	for _, line := range strings.Split(strings.TrimSpace(string(fixture["cases.txt"])), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || len(fields) > 4 {
			t.Fatalf("invalid fixture case %q", line)
		}
		name, source, selector := fields[0], fields[1], fields[2]
		t.Run(name, func(t *testing.T) {
			working := filepath.Join(t.TempDir(), "input.txt")
			archive := working + ",v"
			original, ok := fixture[source+".rcs"]
			if !ok {
				t.Fatalf("missing %s.rcs", source)
			}
			wantArchive := original
			wantError := len(fields) == 4
			if !wantError {
				wantArchive, ok = fixture[name+".rcs"]
				if !ok {
					t.Fatalf("missing %s.rcs", name)
				}
			}
			for path, data := range map[string][]byte{archive: original, working: fixture["work.txt"]} {
				if err := os.WriteFile(path, data, 0640); err != nil {
					t.Fatal(err)
				}
			}
			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(working, old, old); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(archive, old, old); err != nil {
				t.Fatal(err)
			}
			originalInfo, err := os.Stat(archive)
			if err != nil {
				t.Fatal(err)
			}
			root, err := NewRoot("gorcs", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			err = root.Execute([]string{"revisions", "delete", "-o" + selector, working})
			if (err != nil) != wantError {
				t.Fatalf("delete %q = %v, want error = %v", selector, err, wantError)
			}
			if content, err := os.ReadFile(working); err != nil || !bytes.Equal(content, fixture["work.txt"]) {
				t.Fatalf("working content = %q, %v", content, err)
			}
			if info, err := os.Stat(working); err != nil || !info.ModTime().Equal(old) {
				t.Fatalf("working file metadata = %v, %v", info, err)
			}

			actual, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			if delta := cmp.Diff(string(wantArchive), string(actual)); delta != "" {
				t.Errorf("archive bytes (-GNU +gorcs):\n%s", delta)
			}
			info, err := os.Stat(archive)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != originalInfo.Mode().Perm() {
				t.Errorf("archive mode = %o, want %o", info.Mode().Perm(), originalInfo.Mode().Perm())
			}
			if bytes.Equal(wantArchive, original) && !info.ModTime().Equal(old) {
				t.Errorf("archive was rewritten without an edit: modification time = %v", info.ModTime())
			}
			got := parseArchive(t, archive)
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
				expected, ok := fixture[name+"."+id]
				if !ok {
					t.Errorf("unexpected surviving revision %s", id)
					continue
				}
				co, err := got.Checkout("", rcs.WithRevision(id))
				if err != nil || co.Content != string(expected) {
					t.Errorf("checkout %s = %+v, %v, want %q", id, co, err, expected)
				}
			}
		})
	}
	t.Run("preserve mixed header layout", func(t *testing.T) {
		// Introduce identical formatting to the before and after native
		// archives. Only deletion-related spans should change.
		legacyLayout := func(data []byte) []byte {
			data = bytes.Replace(data, []byte("head\t"), []byte("head  \t"), 1)
			return bytes.Replace(data, []byte("access;\n"), []byte("access\n\talice\r\n\tbob;\r\n"), 1)
		}
		archive := filepath.Join(t.TempDir(), "input.txt,v")
		if err := os.WriteFile(archive, legacyLayout(fixture["trunk.rcs"]), 0600); err != nil {
			t.Fatal(err)
		}
		root, err := NewRoot("gorcs", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := root.Execute([]string{"revisions", "delete", "--range", "1.5", archive}); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(archive); err != nil || !bytes.Equal(got, legacyLayout(fixture["head.rcs"])) {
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
			archive := filepath.Join(t.TempDir(), "input.txt,v")
			source := fixture["trunk.rcs"]
			damaged := bytes.Replace(source, []byte(tc.field), []byte(tc.invalid), 1)
			if bytes.Equal(source, damaged) {
				t.Fatalf("fixture has no %q field", tc.field)
			}
			if err := os.WriteFile(archive, damaged, 0600); err != nil {
				t.Fatal(err)
			}
			root, err := NewRoot("gorcs", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			err = root.Execute([]string{"revisions", "delete", "-o1.5", archive})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("delete error = %v, want %q", err, tc.wantError)
			}
			if got, err := os.ReadFile(archive); err != nil || !bytes.Equal(got, damaged) {
				t.Errorf("archive changed after refusing edit: %v", err)
			}
		})
	}
}
