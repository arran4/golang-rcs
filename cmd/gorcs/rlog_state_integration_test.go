package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/rlog-state.txtar
var rlogStateFixture []byte

func TestStateLogCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(rlogStateFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		entry, ok := parts[name+".base64"]
		if !ok {
			t.Fatalf("missing fixture member %s", name)
		}
		decoded, err := base64.StdEncoding.DecodeString(string(entry))
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		return decoded
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name, archive, file, filter string
	}{
		{"single", "trunk.rcs", "input.txt", "-sRel"},
		{"multiple", "trunk.rcs", "input.txt", "-sRel,Exp"},
		{"unmatched", "trunk.rcs", "input.txt", "-sMissing"},
		{"explicit-archive", "trunk.rcs", "input.txt,v", "-sRel"},
		{"branched", "branch.rcs", "input.txt", "-sRel,Prod,Exp"},
		{"selected-branch", "branch.rcs", "input.txt", "-sRel"},
		{"no-final-lf", "no-final-lf.rcs", "input.txt", "-sExp"},
		{"empty-message", "empty-log.rcs", "input.txt", "-sRel,Exp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "input.txt,v")
			original := fixture(t, tc.archive)
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(binary, "log", tc.filter, tc.file)
			command.Dir = dir
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			if err := command.Run(); err != nil || stderr.Len() != 0 {
				t.Fatalf("gorcs log: %v, stderr = %q", err, stderr.String())
			}
			if diff := cmp.Diff(string(fixture(t, tc.name+".stdout")), stdout.String()); diff != "" {
				t.Errorf("stdout (-want +got):\n%s", diff)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(original, after) {
				t.Errorf("archive was modified: %v", err)
			}
		})
	}

	t.Run("missing archive", func(t *testing.T) {
		command := exec.Command(binary, "log", "-sRel", "missing.txt")
		command.Dir = t.TempDir()
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err, ok := command.Run().(*exec.ExitError)
		if !ok || err.ExitCode() != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("error = %v, stdout = %q, stderr = %q", err, stdout.String(), stderr.String())
		}
	})
}
