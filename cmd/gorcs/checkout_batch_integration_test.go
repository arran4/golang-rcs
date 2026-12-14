package main

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-batch.txtar
var checkoutBatchFixture []byte

func TestCheckoutBatch(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutBatchFixture)
	if err != nil {
		t.Fatal(err)
	}

	both := []string{"first.txt", "later.txt"}
	for _, tc := range []struct {
		name, first string
		edited      bool
		args        []string
		diagnostics []string
		useOS       bool
	}{
		{name: "success"},
		{name: "missing-pair", args: []string{"first.txt", "missing.txt,v", "out/missing.txt", "later.txt"}, diagnostics: []string{"missing.txt,v"}},
		{name: "multiple-missing", args: []string{"missing.txt", "absent.txt", "first.txt", "later.txt"}, diagnostics: []string{"missing.txt,v", "absent.txt,v"}},
		{name: "writable-refusal", edited: true, diagnostics: []string{"writable first.txt"}},
		{name: "directory-refusal", first: "directory", diagnostics: []string{"not a regular file"}, useOS: true},
		{name: "foreign-lock", first: "foreign", args: append([]string{"-l"}, both...), diagnostics: []string{"locked by other"}},
		{name: "foreign-unlock", first: "foreign", args: append([]string{"-u"}, both...), diagnostics: []string{"locked by other"}},
		{name: "archive-permission", first: "read-only-directory", args: append([]string{"-l"}, both...), diagnostics: []string{"write checkout first"}, useOS: true},
		{name: "value-only-lock", first: "value-only", args: append([]string{"-l"}, both...), diagnostics: []string{"cannot be combined with locking"}},
		{name: "missing-symbol", args: append([]string{"-pTARGET"}, both...), diagnostics: []string{"TARGET"}},
		{name: "missing-state", args: append([]string{"-sRel"}, both...), diagnostics: []string{"state", "Rel"}},
		{name: "missing-date", args: append([]string{"-d2026/01/02 03:04:05"}, both...), diagnostics: []string{"no revision"}},
		{name: "invalid-date", args: append([]string{"-d2026-02-29", "missing.txt"}, both...), diagnostics: []string{"invalid date"}},
		{name: "invalid-mode", args: append([]string{"-kinvalid", "missing.txt"}, both...), diagnostics: []string{"unknown keyword mode"}},
		{name: "corrupt-header", first: "malformed", edited: true, args: append([]string{"missing.txt"}, both...), diagnostics: []string{"missing.txt,v", "parse first.txt,v"}},
		{name: "corrupt-delta", first: "bad-delta", args: append([]string{"-r1.1"}, both...), diagnostics: []string{"apply delta"}},
		{name: "protected-corrupt-delta", first: "bad-delta", edited: true, args: append([]string{"-r1.1"}, both...), diagnostics: []string{"writable first.txt"}},
		{name: "failed-output", args: []string{"-l", "first.txt,v", "missing/first.txt", "later.txt"}, diagnostics: []string{"write checkout"}, useOS: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inputs := map[string][]byte{"later.txt,v": ar.MustBytes(t, "later.rcs")}
			first := tc.first
			if first == "" {
				first = "first"
			}
			switch first {
			case "directory":
			case "read-only-directory":
				inputs["RCS/first.txt,v"] = ar.MustBytes(t, "first.rcs")
			default:
				inputs["first.txt,v"] = ar.MustBytes(t, first+".rcs")
			}
			if tc.edited {
				inputs["first.txt"] = ar.MustBytes(t, "edited.txt")
			}

			args := []string{"co", "-q", "-wtester"}
			operands := tc.args
			if operands == nil {
				operands = both
			}
			fullArgs := append(args, operands...)

			var stdout, stderr bytes.Buffer
			var status int
			var actual map[string][]byte

			if !tc.useOS {
				files := fstest.MapFS{}
				for path, data := range inputs {
					files["work/"+path] = &fstest.MapFile{Data: data, Mode: 0o600}
				}
				mem := cli.NewMemFS(files)
				status = generatedRunWithRuntime(fullArgs, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
				actual = map[string][]byte{}
				for key, file := range mem.Files {
					if file.Mode.IsDir() {
						continue
					}
					if rel, ok := strings.CutPrefix(key, "work/"); ok {
						actual[rel] = file.Data
					}
				}
			} else {
				dir := t.TempDir()
				if first == "directory" {
					if err := os.Mkdir(filepath.Join(dir, "first.txt,v"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				if first == "read-only-directory" {
					if err := os.Mkdir(filepath.Join(dir, "RCS"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				for path, data := range inputs {
					if err := os.WriteFile(filepath.Join(dir, path), data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if first == "read-only-directory" {
					rcsDir := filepath.Join(dir, "RCS")
					if err := os.Chmod(rcsDir, 0o500); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := os.Chmod(rcsDir, 0o700); err != nil {
							t.Error(err)
						}
					})
					probe, probeErr := os.CreateTemp(rcsDir, ".permission-check-*")
					if probeErr == nil {
						name := probe.Name()
						if err := errors.Join(probe.Close(), os.Remove(name)); err != nil {
							t.Fatal(err)
						}
						t.Skip("the running user can create files in a read-only directory")
					}
					if !errors.Is(probeErr, os.ErrPermission) {
						t.Fatal(probeErr)
					}
				}
				status = generatedRunWithRuntime(fullArgs, &cli.Runtime{Dir: dir, Stdout: &stdout, Stderr: &stderr})
				actual = map[string][]byte{}
				root := os.DirFS(dir)
				if err := fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
					if err != nil || entry.IsDir() {
						return err
					}
					data, err := fs.ReadFile(root, path)
					if err != nil {
						return err
					}
					actual[path] = data
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}

			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := ar.OptionalBytes(tc.name + ".out"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.Bytes(), want)
			}
			for _, want := range tc.diagnostics {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, missing %q", stderr.String(), want)
				}
			}

			delete(inputs, "first.txt")
			prefix := tc.name + "/"
			for _, part := range ar.Names() {
				if path, ok := strings.CutPrefix(part, prefix); ok {
					inputs[path] = ar.MustBytes(t, part)
				}
			}
			for path, want := range inputs {
				got, ok := actual[path]
				if !ok || !bytes.Equal(got, want) {
					t.Errorf("file %s = %q (exists=%t), want %q", path, got, ok, want)
				}
				delete(actual, path)
			}
			var extra []string
			for path := range actual {
				extra = append(extra, path)
			}
			slices.Sort(extra)
			if len(extra) != 0 {
				t.Errorf("unexpected files: %v", extra)
			}
		})
	}

	t.Run("archive-permission MemFS", func(t *testing.T) {
		mem := cli.NewMemFS(fstest.MapFS{
			"work/RCS/first.txt,v": &fstest.MapFile{Data: ar.MustBytes(t, "first.rcs"), Mode: 0o600},
			"work/later.txt,v":     &fstest.MapFile{Data: ar.MustBytes(t, "later.rcs"), Mode: 0o600},
		})
		mem.FailCreate = &os.PathError{Op: "open", Path: "work/RCS/.gorcs-denied", Err: os.ErrPermission}
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime([]string{"co", "-q", "-wtester", "-l", "first.txt", "later.txt"}, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
		if status == 0 {
			t.Fatalf("status = 0, want non-zero")
		}
		if !strings.Contains(stderr.String(), "write checkout first") {
			t.Errorf("stderr = %q, want write checkout first", stderr.String())
		}
	})
}
