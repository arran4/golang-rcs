package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
)

func TestGeneratedDispatchDoesNotRunActionsOnHelpOrUsageErrors(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source,v")
	destination := filepath.Join(dir, "destination,v")
	original := rcs.NewFile().String()
	from := rcs.NewFile()
	from.Access = true
	from.AccessUsers = []string{"alice"}
	if err := os.WriteFile(source, []byte(from.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		args   []string
		status int
		output string
	}{
		{"nested help", []string{"help", "access-list", "copy"}, 0, "Copy access list"},
		{"late help", []string{"access-list", "copy", "-from", source, destination, "--help"}, 0, "Copy access list"},
		{"late invalid flag", []string{"access-list", "copy", "-from", source, destination, "--unknown"}, 1, "unknown flag"},
		{"bad archive path", []string{"access-list", "copy", "-from", source + ".missing", destination}, 1, "failed to open from file"},
		{"branch help", []string{"help", "branches", "default", "set"}, 0, "Set the default branch"},
		{"lock alias help", []string{"help", "locks", "clear"}, 0, "preserves the working file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := generatedRunWithStreams(tc.args, &stdout, &stderr); got != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", got, tc.status, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.output) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.output)
			}
			saved, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}
			if string(saved) != original {
				t.Errorf("command changed the target archive")
			}
		})
	}
}

func TestGeneratedDispatchKeepsSingleDashLongFlags(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source,v")
	destination := filepath.Join(dir, "destination,v")
	from := rcs.NewFile()
	from.Access = true
	from.AccessUsers = []string{"alice"}
	if err := os.WriteFile(source, []byte(from.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte(rcs.NewFile().String()), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	args := []string{"access-list", "copy", destination, "-from", source}
	if got := generatedRunWithStreams(args, &stdout, &stderr); got != 0 {
		t.Fatalf("status = %d, stderr = %q", got, stderr.String())
	}
	saved, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	reparsed, err := rcs.ParseFile(bytes.NewReader(saved))
	if err != nil {
		t.Fatal(err)
	}
	if len(reparsed.AccessUsers) != 1 || reparsed.AccessUsers[0] != "alice" {
		t.Errorf("access list = %q, want [alice]", reparsed.AccessUsers)
	}
}
