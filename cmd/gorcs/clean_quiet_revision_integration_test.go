package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/clean-quiet-revision.txtar
var cleanQuietRevisionFixture []byte

func TestCleanQuietRevision(t *testing.T) {
	parts := make(map[string][]byte)
	for _, file := range txtar.Parse(cleanQuietRevisionFixture).Files {
		parts[file.Name] = file.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}
	check := func(t *testing.T, input, filename string, args []string, status int, stdout []byte, remains bool) {
		t.Helper()
		dir := t.TempDir()
		archive := fixture(t, "input.rcs")
		original := fixture(t, input+".txt")
		archivePath := filepath.Join(dir, filename+",v")
		workingPath := filepath.Join(dir, filename)
		if err := os.WriteFile(archivePath, archive, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(workingPath, original, 0600); err != nil {
			t.Fatal(err)
		}

		command := exec.Command(binary, append(append([]string{"clean"}, args...), filename)...)
		command.Dir = dir
		var stderr bytes.Buffer
		command.Stderr = &stderr
		out, err := command.Output()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		if code != status {
			t.Errorf("exit = %d, want %d, stderr = %q", code, status, stderr.String())
		}
		if !bytes.Equal(out, stdout) {
			t.Errorf("stdout = %q, want %q", out, stdout)
		}
		if saved, err := os.ReadFile(archivePath); err != nil || !bytes.Equal(saved, archive) {
			t.Errorf("archive changed, read error = %v", err)
		}
		working, err := os.ReadFile(workingPath)
		if remains {
			if err != nil || !bytes.Equal(working, original) {
				t.Errorf("working file = %q, %v, want %q", working, err, original)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected removal, read error = %v", err)
		}
	}
	for _, tc := range []struct {
		name  string
		input string
		args  []string
	}{
		{"numeric", "old", []string{"-q1.1"}},
		{"symbolic", "old", []string{"-qREL"}},
		{"ambiguous-symbol", "old", []string{"--quiet-revision=n"}},
		{"symbol-starting-with-r", "old", []string{"--quiet-revision=release"}},
		{"bare-old", "old", []string{"-q"}},
		{"bare-head", "head", []string{"-q"}},
		{"noisy-head", "head", nil},
		{"quiet-unlock-group", "head", []string{"-quiet-revision"}},
		{"dry-run", "old", []string{"-q1.1", "-n"}},
		{"edited", "edited", []string{"-q1.1"}},
		{"unknown", "old", []string{"-qMISSING"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := strconv.Atoi(strings.TrimSpace(string(fixture(t, tc.name+".status"))))
			if err != nil {
				t.Fatal(err)
			}
			exists := strings.TrimSpace(string(fixture(t, tc.name+".exists")))
			if exists != "yes" && exists != "no" {
				t.Fatalf("invalid native working file status %q", exists)
			}
			check(t, tc.input, "input.txt", tc.args, status, fixture(t, tc.name+".stdout"), exists == "yes")
		})
	}
	for _, tc := range []struct {
		name    string
		input   string
		args    []string
		status  int
		noisy   bool
		remains bool
	}{
		{name: "short-preview-group", input: "head", args: []string{"-qn"}, remains: true},
		{name: "short-mode-group", input: "head", args: []string{"-qko"}},
		{name: "long-false", input: "head", args: []string{"--quiet=false"}, noisy: true},
		{name: "short-false", input: "head", args: []string{"-q=false"}, noisy: true},
		{name: "legacy-false", input: "head", args: []string{"-quiet=false"}, noisy: true},
		{name: "false-after-selection", input: "old", args: []string{"-q1.1", "--quiet=false"}, noisy: true},
		{name: "selection-after-false", input: "old", args: []string{"--quiet=false", "--quiet-revision=n"}},
		{name: "invalid-boolean", input: "head", args: []string{"--quiet=REL"}, status: 1, remains: true},
		{name: "empty-selector", input: "head", args: []string{"--quiet-revision="}, status: 1, remains: true},
		{name: "conflicting-selectors", input: "old", args: []string{"-qREL", "-r1.2"}, status: 1, remains: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout []byte
			if tc.noisy {
				stdout = fixture(t, "noisy-head.stdout")
			}
			check(t, tc.input, "input.txt", tc.args, tc.status, stdout, tc.remains)
		})
	}
	t.Run("literal-working-path", func(t *testing.T) {
		check(t, "head", "-q1.1", []string{"--"}, 0, []byte("rm -f -q1.1\n"), false)
	})
}
