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

//go:embed testdata/clean-zone.txtar
var cleanZoneFixture []byte

func TestCleanKeywordZone(t *testing.T) {
	parts := map[string][]byte{}
	for _, part := range txtar.Parse(cleanZoneFixture).Files {
		parts[part.Name] = part.Data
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
	check := func(t *testing.T, content []byte, args []string, wantStatus int, wantStdout []byte, workingRemains bool) {
		t.Helper()
		dir := t.TempDir()
		archivePath := filepath.Join(dir, "input.txt,v")
		workingPath := filepath.Join(dir, "input.txt")
		archive := fixture(t, "input.rcs")
		if err := os.WriteFile(archivePath, archive, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(workingPath, content, 0600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(binary, append(append([]string{"clean"}, args...), "input.txt")...)
		command.Dir = dir
		var stderr bytes.Buffer
		command.Stderr = &stderr
		stdout, err := command.Output()
		status := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			status = exit.ExitCode()
		}
		if status != wantStatus {
			t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
		}
		if !bytes.Equal(stdout, wantStdout) {
			t.Errorf("stdout = %q, want %q", stdout, wantStdout)
		}
		if got, err := os.ReadFile(archivePath); err != nil || !bytes.Equal(got, archive) {
			t.Errorf("clean changed the archive, read error = %v", err)
		}
		got, err := os.ReadFile(workingPath)
		if workingRemains {
			if err != nil || !bytes.Equal(got, content) {
				t.Errorf("working file = %q, %v, want %q", got, err, content)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected clean to remove the working file, read error = %v", err)
		}
	}
	for _, tc := range []struct {
		name, input string
		args        []string
	}{
		{"east-remove", "east.txt", []string{"-z+0230"}},
		{"west-preview", "west.txt", []string{"-n", "-z", "-05"}},
		{"default-remove", "default.txt", nil},
		{"modified-text", "edited.txt", []string{"-z+0230"}},
		{"invalid-zone", "east.txt", []string{"-zUnknownZone"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := strconv.Atoi(strings.TrimSpace(string(fixture(t, tc.name+".status"))))
			if err != nil {
				t.Fatal(err)
			}
			exists := strings.TrimSpace(string(fixture(t, tc.name+".exists")))
			if exists != "yes" && exists != "no" {
				t.Fatalf("unexpected native working file state %q", exists)
			}
			check(t, fixture(t, tc.input), tc.args, status, fixture(t, tc.name+".stdout"), exists == "yes")
		})
	}
	t.Run("edited-date-value", func(t *testing.T) {
		original := fixture(t, "east.txt")
		edited := bytes.Replace(original, []byte("Date: 2026-01-02 05:34:05"), []byte("Date: 2026-01-02 05:34:06"), 1)
		if bytes.Equal(edited, original) {
			t.Fatal("fixture does not contain the date value to edit")
		}
		check(t, edited, []string{"-z+0230"}, 0, nil, true)
	})
}
