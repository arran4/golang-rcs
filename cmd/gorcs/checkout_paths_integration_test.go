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

//go:embed testdata/checkout-paths.txtar
var checkoutPathsFixture []byte

func TestCheckoutArchivePaths(t *testing.T) {
	parts := map[string][]byte{}
	for _, part := range txtar.Parse(checkoutPathsFixture).Files {
		parts[part.Name] = part.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		part, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		return part
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}
	files := map[string]string{
		"RCS/input.txt":             "suffixless.rcs",
		"RCS/input.txt,v":           "rcs-suffixed.rcs",
		"input.txt,v":               "sidecar.rcs",
		"project/RCS/input.txt":     "suffixless.rcs",
		"project/RCS/sub/input.txt": "suffixless.rcs",
		"project/input.txt":         "suffixless.rcs",
		"dest/input.txt":            "edited.txt",
	}
	for _, tc := range []struct {
		name, working string
		files, args   []string
	}{
		{"suffixless-fallback", "input.txt", []string{"RCS/input.txt"}, []string{"-p", "input.txt"}},
		{"sidecar-precedes-suffixless", "input.txt", []string{"RCS/input.txt", "input.txt,v"}, []string{"-p", "input.txt"}},
		{"rcs-suffixed-precedes-sidecar", "input.txt", []string{"RCS/input.txt", "input.txt,v", "RCS/input.txt,v"}, []string{"-p", "input.txt"}},
		{"explicit-suffixless", "input.txt", []string{"RCS/input.txt", "input.txt,v", "RCS/input.txt,v"}, []string{"-p", "RCS/input.txt"}},
		{"archive-alone", "input.txt", []string{"project/RCS/sub/input.txt"}, []string{"project/RCS/sub/input.txt"}},
		{"archive-first", "dest/input.txt", []string{"project/RCS/sub/input.txt"}, []string{"project/RCS/sub/input.txt", "dest/input.txt"}},
		{"working-first", "dest/input.txt", []string{"project/RCS/sub/input.txt"}, []string{"dest/input.txt", "project/RCS/sub/input.txt"}},
		{"nested-fallback", "project/input.txt", []string{"project/RCS/input.txt"}, []string{"project/input.txt"}},
		{"protected-destination", "dest/input.txt", []string{"project/RCS/sub/input.txt", "dest/input.txt"}, []string{"project/RCS/sub/input.txt", "dest/input.txt"}},
		{"missing-explicit", "input.txt", []string{"RCS/input.txt,v"}, []string{"-p", "RCS/input.txt"}},
		{"outside-rcs-dir", "project/input.txt", []string{"project/input.txt"}, []string{"-p", "project/input.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, path := range []string{"RCS", "project/RCS/sub", "dest"} {
				if err := os.MkdirAll(filepath.Join(dir, path), 0700); err != nil {
					t.Fatal(err)
				}
			}
			wantFiles := map[string][]byte{}
			for _, path := range tc.files {
				data := fixture(t, files[path])
				if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
					t.Fatal(err)
				}
				wantFiles[path] = data
			}
			if content, ok := parts[tc.name+".working"]; ok {
				wantFiles[tc.working] = content
			}
			args := []string{"co", "-q", "-wtester"}
			for _, arg := range tc.args {
				args = append(args, filepath.FromSlash(arg))
			}
			command := exec.Command(binary, args...)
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
			if want := fixture(t, tc.name+".stdout"); !bytes.Equal(stdout, want) {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			root := os.DirFS(dir)
			err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				got, err := fs.ReadFile(root, path)
				want, ok := wantFiles[path]
				if !ok || err != nil || !bytes.Equal(got, want) {
					t.Errorf("file %s = %q, %v, want %q", path, got, err, want)
				}
				delete(wantFiles, path)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for missing := range wantFiles {
				t.Errorf("missing file %s", missing)
			}
		})
	}
}
