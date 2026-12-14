package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
)

func TestMemoryMappedInputFlags(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "file,v")
	if err := os.WriteFile(archive, []byte(rcs.NewFile().String()), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--mmap", "list-heads", archive},
		{"-m", "list-heads", archive},
		{"list-heads", "--use-mmap", archive},
	} {
		var stdout, stderr bytes.Buffer
		if status := generatedRunWithRuntime(args, &cli.Runtime{Stdout: &stdout, Stderr: &stderr}); status != 0 {
			t.Errorf("gorcs %v exited %d: %s", args, status, stderr.String())
		}
	}
	var stderr bytes.Buffer
	if status := generatedRunWithRuntime([]string{"--mmap=bogus", "list-heads", archive}, &cli.Runtime{Stderr: &stderr}); status == 0 {
		t.Fatal("gorcs accepted an invalid mmap value")
	}
	if !strings.Contains(stderr.String(), "globalMmap") && !strings.Contains(stderr.String(), "mmap") {
		t.Errorf("error does not identify mmap flag: %s", stderr.String())
	}
}
