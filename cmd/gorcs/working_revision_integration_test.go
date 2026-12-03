package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/working-revision.txtar
var workingRevisionFixture []byte

func TestWorkingRevisionSelector(t *testing.T) {
	t.Setenv("USER", "tester")
	parts := make(map[string][]byte)
	for _, part := range txtar.Parse(workingRevisionFixture).Files {
		parts[part.Name] = part.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			data, err := base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
			return data
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name, seed string
		flags      []string
	}{
		{"checkout-print", "branch.txt", []string{"-q", "-p$"}},
		{"checkout-named", "named.txt", []string{"-q", "-p$"}},
		{"checkout-ceiling", "stale.txt", []string{"-q", "-p$"}},
		{"checkout-paired", "branch.txt", []string{"-q", "-p$"}},
		{"checkout-force", "edited.txt", []string{"-q", "-f", "-r$"}},
		{"checkout-guard", "edited.txt", []string{"-q", "-r$"}},
		{"checkout-lock", "branch.txt", []string{"-q", "-p", "-l$"}},
		{"checkout-no-keyword", "missing-keyword.txt", []string{"-q", "-p$"}},
		{"checkout-absent", "", []string{"-q", "-p$"}},
		{"diff-revisions", "branch.txt", []string{"-q", "-r$", "-r1.1.2.4"}},
		{"diff-working", "edited.txt", []string{"-q", "-r$"}},
		{"diff-second", "branch.txt", []string{"-q", "-r1.1.2.4", "-r$"}},
		{"diff-no-keyword", "missing-keyword.txt", []string{"-q", "-r$", "-r1.1.2.4"}},
		{"diff-absent", "", []string{"-q", "-r$", "-r1.1.2.4"}},
		{"merge-print", "branch.txt", []string{"-q", "-p", "-r$", "-r1.1.2.4"}},
		{"merge-write", "branch.txt", []string{"-q", "-r$", "-r1.1.2.4"}},
		{"merge-second", "branch.txt", []string{"-q", "-p", "-r1.1.2.1", "-r$"}},
		{"merge-no-keyword", "missing-keyword.txt", []string{"-q", "-p", "-r$", "-r1.1.2.4"}},
		{"merge-absent", "", []string{"-q", "-p", "-r$", "-r1.1.2.4"}},
		{"clean-preview", "branch.txt", []string{"-n", "-r$"}},
		{"clean-named", "named.txt", []string{"-n", "-r$"}},
		{"clean-remove", "branch.txt", []string{"-q", "-r$"}},
		{"clean-named-remove", "named.txt", []string{"-q", "-r$"}},
		{"clean-edited", "edited.txt", []string{"-n", "-r$"}},
		{"clean-unlock", "locked.txt", []string{"-q", "-u$"}},
		{"clean-no-keyword", "missing-keyword.txt", []string{"-n", "-r$"}},
		{"clean-absent", "", []string{"-n", "-r$"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			command, _, _ := strings.Cut(tc.name, "-")
			if command == "checkout" && tc.name != "checkout-paired" {
				command = "co"
			}
			working := "input.txt"
			if tc.name == "checkout-paired" {
				if err := os.Mkdir(filepath.Join(dir, "work"), 0700); err != nil {
					t.Fatal(err)
				}
				working = filepath.Join("work", working)
			}
			archive := "input.txt,v"
			archiveSeed := "input.rcs"
			if tc.seed == "locked.txt" {
				archiveSeed = "locked.rcs"
			}
			initialArchive := fixture(t, archiveSeed)
			if err := os.WriteFile(filepath.Join(dir, archive), initialArchive, 0600); err != nil {
				t.Fatal(err)
			}
			var initialWorking []byte
			if tc.seed != "" {
				initialWorking = fixture(t, tc.seed)
				if err := os.WriteFile(filepath.Join(dir, working), initialWorking, 0600); err != nil {
					t.Fatal(err)
				}
			}

			args := append([]string{command}, tc.flags...)
			args = append(args, working)
			if tc.name == "checkout-paired" {
				args = append(args, archive)
			}
			child := exec.Command(binary, args...)
			child.Dir = dir
			var stdout, stderr bytes.Buffer
			child.Stdout, child.Stderr = &stdout, &stderr
			status := 0
			if err := child.Run(); err != nil {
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
			if want := fixture(t, tc.name+".stdout.base64"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			wantArchive := initialArchive
			if name := tc.name + ".archive.base64"; parts[name] != nil {
				wantArchive = fixture(t, name)
			}
			wantWorking := initialWorking
			if name := tc.name + ".working.base64"; parts[name] != nil {
				wantWorking = fixture(t, name)
			}
			_, removed := parts[tc.name+".removed"]
			assertDiffFile(t, filepath.Join(dir, archive), wantArchive, true)
			assertDiffFile(t, filepath.Join(dir, working), wantWorking, !removed)
		})
	}
}
