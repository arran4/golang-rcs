package main

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-batch.txtar
var checkoutBatchFixture []byte

func TestCheckoutBatch(t *testing.T) {
	parts := map[string][]byte{}
	for _, part := range txtar.Parse(checkoutBatchFixture).Files {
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
	both := []string{"first.txt", "later.txt"}
	for _, tc := range []struct {
		name, first string
		edited      bool
		args        []string
		diagnostics []string
	}{
		{name: "success"},
		{name: "missing-pair", args: []string{"first.txt", "missing.txt,v", "out/missing.txt", "later.txt"}, diagnostics: []string{"missing.txt,v"}},
		{name: "multiple-missing", args: []string{"missing.txt", "absent.txt", "first.txt", "later.txt"}, diagnostics: []string{"missing.txt,v", "absent.txt,v"}},
		{name: "writable-refusal", edited: true, diagnostics: []string{"writable first.txt"}},
		{name: "directory-refusal", first: "directory", diagnostics: []string{"not a regular file"}},
		{name: "foreign-lock", first: "foreign", args: append([]string{"-l"}, both...), diagnostics: []string{"locked by other"}},
		{name: "foreign-unlock", first: "foreign", args: append([]string{"-u"}, both...), diagnostics: []string{"locked by other"}},
		{name: "archive-permission", first: "read-only-directory", args: append([]string{"-l"}, both...), diagnostics: []string{"write checkout first"}},
		{name: "value-only-lock", first: "value-only", args: append([]string{"-l"}, both...), diagnostics: []string{"cannot be combined with locking"}},
		{name: "missing-symbol", args: append([]string{"-pTARGET"}, both...), diagnostics: []string{"TARGET"}},
		{name: "missing-state", args: append([]string{"-sRel"}, both...), diagnostics: []string{"state", "Rel"}},
		{name: "missing-date", args: append([]string{"-d2026/01/02 03:04:05"}, both...), diagnostics: []string{"no revision"}},
		{name: "invalid-date", args: append([]string{"-d2026-02-29", "missing.txt"}, both...), diagnostics: []string{"invalid date"}},
		{name: "invalid-mode", args: append([]string{"-kinvalid", "missing.txt"}, both...), diagnostics: []string{"unknown keyword mode"}},
		{name: "corrupt-header", first: "malformed", edited: true, args: append([]string{"missing.txt"}, both...), diagnostics: []string{"missing.txt,v", "parse first.txt,v"}},
		{name: "corrupt-delta", first: "bad-delta", args: append([]string{"-r1.1"}, both...), diagnostics: []string{"apply delta"}},
		{name: "protected-corrupt-delta", first: "bad-delta", edited: true, args: append([]string{"-r1.1"}, both...), diagnostics: []string{"writable first.txt"}},
		{name: "failed-output", args: []string{"-l", "first.txt,v", "missing/first.txt", "later.txt"}, diagnostics: []string{"write checkout"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			inputs := map[string][]byte{"later.txt,v": fixture(t, "later.rcs")}
			first := tc.first
			if first == "" {
				first = "first"
			}
			if first == "directory" {
				if err := os.Mkdir(filepath.Join(dir, "first.txt,v"), 0700); err != nil {
					t.Fatal(err)
				}
			} else if first == "read-only-directory" {
				if err := os.Mkdir(filepath.Join(dir, "RCS"), 0700); err != nil {
					t.Fatal(err)
				}
				inputs["RCS/first.txt,v"] = fixture(t, "first.rcs")
			} else {
				inputs["first.txt,v"] = fixture(t, first+".rcs")
			}
			if tc.edited {
				inputs["first.txt"] = fixture(t, "edited.txt")
			}
			for path, data := range inputs {
				if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if first == "read-only-directory" {
				rcsDir := filepath.Join(dir, "RCS")
				if err := os.Chmod(rcsDir, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(rcsDir, 0700); err != nil {
						t.Error(err)
					}
				})
				probe, err := os.CreateTemp(rcsDir, ".permission-check-*")
				if err == nil {
					name := probe.Name()
					if err := errors.Join(probe.Close(), os.Remove(name)); err != nil {
						t.Fatal(err)
					}
					t.Skip("the running user can create files in a read-only directory")
				}
				if !errors.Is(err, os.ErrPermission) {
					t.Fatal(err)
				}
			}
			args := []string{"co", "-q", "-wtester"}
			operands := tc.args
			if operands == nil {
				operands = both
			}
			command := exec.Command(binary, append(args, operands...)...)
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
			wantStatus, err := strconv.Atoi(strings.TrimSpace(string(fixture(t, tc.name+".status"))))
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := fixture(t, tc.name+".out"); !bytes.Equal(stdout, want) {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			for _, want := range tc.diagnostics {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, missing %q", stderr.String(), want)
				}
			}

			delete(inputs, "first.txt")
			for part, data := range parts {
				if path, ok := strings.CutPrefix(part, tc.name+"/"); ok {
					inputs[path] = data
				}
			}
			root := os.DirFS(dir)
			err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				got, err := fs.ReadFile(root, path)
				want, ok := inputs[path]
				if !ok || err != nil || !bytes.Equal(got, want) {
					t.Errorf("file %s = %q, %v, want %q", path, got, err, want)
				}
				delete(inputs, path)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for missing := range inputs {
				t.Errorf("missing file %s", missing)
			}
		})
	}
}
