package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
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

	mem := cli.NewMemFS(fstest.MapFS{
		"work/input.txt":   &fstest.MapFile{Data: []byte(parts["input.txt"]), Mode: 0o644},
		"work/input.txt,v": &fstest.MapFile{Data: []byte(parts["input.txt,v"]), Mode: 0o644},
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
	want := strings.TrimSpace(parts["expected.txt,v"])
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
