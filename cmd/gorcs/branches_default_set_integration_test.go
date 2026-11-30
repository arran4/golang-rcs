package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

func TestBranchesDefaultSet_FromOperation3049(t *testing.T) {
	archivePath := filepath.Join("..", "..", "testdata", "txtar", "operations", "rcs-b.txtar")
	content, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	archive := txtar.Parse(content)
	parts := map[string]string{}
	for _, f := range archive.Files {
		parts[f.Name] = string(f.Data)
	}

	tmp := t.TempDir()
	workingPath := filepath.Join(tmp, "input.txt")
	rcsPath := workingPath + ",v"
	if err := os.WriteFile(workingPath, []byte(parts["input.txt"]), 0644); err != nil {
		t.Fatalf("write working file: %v", err)
	}
	if err := os.WriteFile(rcsPath, []byte(parts["input.txt,v"]), 0644); err != nil {
		t.Fatalf("write rcs file: %v", err)
	}

	cmd, err := NewRoot("gorcs", "", "", "")
	if err != nil {
		t.Fatalf("NewRoot error: %v", err)
	}
	if err := cmd.Execute([]string{"branches", "default", "set", "-name", "1.1.1.1", workingPath}); err != nil {
		t.Fatalf("execute branches default set: %v", err)
	}

	got, err := os.ReadFile(rcsPath)
	if err != nil {
		t.Fatalf("read updated rcs: %v", err)
	}
	want := strings.TrimSpace(parts["expected.txt,v"])
	if diff := bytes.Compare([]byte(strings.TrimSpace(string(got))), []byte(want)); diff != 0 {
		t.Fatalf("updated rcs does not match expected")
	}
}

func TestBranchesDefaultSet_InvalidBranch(t *testing.T) {
	cmd, err := NewRoot("gorcs", "", "", "")
	if err != nil {
		t.Fatalf("NewRoot error: %v", err)
	}
	err = cmd.Execute([]string{"branches", "default", "set", "-name", "main", "input.txt"})
	if err == nil {
		t.Fatal("expected error for invalid branch name")
	}
	if !strings.Contains(err.Error(), "invalid default branch name") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBranchesDefaultSetExactArchive(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(symbolFixture).Files {
		parts[entry.Name] = entry.Data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name, before, after, selector, branch string
		legacyLayout, noWrite, invalid        bool
	}{
		{name: "insert branch", before: "trunk.rcs", after: "input.rcs", selector: "1.1.2", branch: "1.1.2"},
		{name: "normalize explicit revision", before: "trunk.rcs", after: "input.rcs", selector: "1.1.2.2", branch: "1.1.2"},
		{name: "replace branch in a CRLF archive", before: "dangling.rcs", after: "input.rcs", selector: "1.1.2", branch: "1.1.2", legacyLayout: true},
		{name: "allow a dangling branch", before: "input.rcs", after: "dangling.rcs", selector: "1.1.8", branch: "1.1.8"},
		{name: "same branch leaves file intact", before: "input.rcs", after: "input.rcs", selector: "1.1.2", branch: "1.1.2", noWrite: true},
		{name: "reject positive sign", before: "input.rcs", after: "input.rcs", selector: "1.1.+2", invalid: true, noWrite: true},
		{name: "reject negative sign", before: "input.rcs", after: "input.rcs", selector: "1.1.-2", invalid: true, noWrite: true},
		{name: "reject signed revision component", before: "input.rcs", after: "input.rcs", selector: "1.1.2.+1", invalid: true, noWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "input.txt,v")
			original, want := parts[tc.before], parts[tc.after]
			if original == nil || want == nil {
				t.Fatal("missing archive fixture")
			}
			if tc.legacyLayout {
				original, want = legacyBranchArchive(original), legacyBranchArchive(want)
			}
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			working := filepath.Join(dir, "input.txt")
			workBytes := parts["working.txt"]
			if err := os.WriteFile(working, workBytes, 0600); err != nil {
				t.Fatal(err)
			}
			oldTime := time.Unix(946684800, 0)
			if err := os.Chtimes(path, oldTime, oldTime); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(binary, "branches", "default", "set", "-name", tc.selector, "input.txt")
			command.Dir = dir
			out, err := command.CombinedOutput()
			if tc.invalid {
				if err == nil || !strings.Contains(string(out), "invalid default branch name") {
					t.Fatalf("set: %v, output = %q, want invalid selector error", err, out)
				}
			} else if err != nil || string(out) != "set default branch for input.txt to "+tc.branch+"\n" {
				t.Fatalf("set: %v, output = %q", err, out)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("archive (-want +got):\n%s", diff)
			}
			if tc.noWrite {
				info, err := os.Stat(path)
				if err != nil || !info.ModTime().Equal(oldTime) {
					t.Errorf("archive was rewritten, stat error = %v", err)
				}
			}
			afterWork, err := os.ReadFile(working)
			if err != nil || !bytes.Equal(workBytes, afterWork) {
				t.Errorf("working file was modified: %v", err)
			}
			if !tc.invalid {
				parsed, err := rcs.ParseFile(bytes.NewReader(got))
				if err != nil {
					t.Fatal(err)
				}
				if parsed.Branch != tc.branch {
					t.Errorf("default branch = %q, want %q", parsed.Branch, tc.branch)
				}
				if tc.branch == "1.1.2" {
					symbols, err := rcs.EditSymbols(got, rcs.AddSymbol{Name: "TIP"})
					if err != nil {
						t.Fatal(err)
					}
					result, err := rcs.ParseFile(bytes.NewReader(symbols))
					if err != nil {
						t.Fatal(err)
					}
					if tip := result.SymbolMap()["TIP"]; tip != "1.1.2.2" {
						t.Errorf("default branch tip = %q, want 1.1.2.2", tip)
					}
				}
			}
		})
	}
}

func legacyBranchArchive(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("head\t"), []byte("head \t "), 1)
	archive = bytes.Replace(archive, []byte("branch\t"), []byte("branch \t "), 1)
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
