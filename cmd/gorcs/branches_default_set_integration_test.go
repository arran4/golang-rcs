package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

func TestBranchesDefaultSet_FromOperation3049(t *testing.T) {
	archivePath := filepath.Join("..", "..", "testdata", "txtar", "operations", "rcs-b.txtar")
	content, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	ar, err := txtarfixture.Parse(content)
	if err != nil {
		t.Fatal(err)
	}

	mem := cli.NewMemFS(fstest.MapFS{
		"work/input.txt":   &fstest.MapFile{Data: ar.MustBytes(t, "input.txt"), Mode: 0o644},
		"work/input.txt,v": &fstest.MapFile{Data: ar.MustBytes(t, "input.txt,v"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	status := generatedRunWithRuntime(
		[]string{"branches", "default", "set", "-name", "1.1.1.1", "input.txt"},
		&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
	)
	if status != 0 {
		t.Fatalf("execute branches default set status=%d stderr=%q", status, stderr.String())
	}

	got, err := mem.ReadFile("work/input.txt,v")
	if err != nil {
		t.Fatalf("read updated rcs: %v", err)
	}
	want := strings.TrimSpace(ar.MustString(t, "expected.txt,v"))
	if !bytes.Equal([]byte(strings.TrimSpace(string(got))), []byte(want)) {
		t.Fatalf("updated rcs does not match expected\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestBranchesDefaultSet_InvalidBranch(t *testing.T) {
	var stderr bytes.Buffer
	status := generatedRunWithRuntime([]string{"branches", "default", "set", "-name", "main", "input.txt"}, &cli.Runtime{Stderr: &stderr})
	if status == 0 {
		t.Fatal("expected error for invalid branch name")
	}
	if !strings.Contains(stderr.String(), "invalid default branch name") {
		t.Fatalf("unexpected error: %q", stderr.String())
	}
}

func TestBranchesDefaultSetExactArchive(t *testing.T) {
	ar, err := txtarfixture.Parse(symbolFixture)
	if err != nil {
		t.Fatal(err)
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
			original, want := ar.MustBytes(t, tc.before), ar.MustBytes(t, tc.after)
			if tc.legacyLayout {
				original, want = legacyBranchArchive(original), legacyBranchArchive(want)
			}
			workBytes := ar.MustBytes(t, "working.txt")
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: original, Mode: 0o600},
				"work/input.txt":   &fstest.MapFile{Data: workBytes, Mode: 0o600},
			})
			if tc.noWrite {
				mem.FailRename = errors.New("unexpected write")
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				[]string{"branches", "default", "set", "-name", tc.selector, "input.txt"},
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			if tc.invalid {
				if status == 0 || !strings.Contains(stderr.String(), "invalid default branch name") {
					t.Fatalf("set status=%d, stderr=%q, want invalid selector error", status, stderr.String())
				}
			} else if status != 0 || stdout.String() != "set default branch for input.txt to "+tc.branch+"\n" {
				t.Fatalf("set status=%d, stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
			got, err := mem.ReadFile("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(got)); diff != "" {
				t.Errorf("archive (-want +got):\n%s", diff)
			}
			afterWork, err := mem.ReadFile("work/input.txt")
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
