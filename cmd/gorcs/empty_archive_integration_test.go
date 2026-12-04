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

//go:embed testdata/empty-archive.txtar
var emptyArchiveFixture []byte

func TestEmptyArchiveCommands(t *testing.T) {
	t.Setenv("USER", "tester")
	parts := make(map[string][]byte)
	for _, part := range txtar.Parse(emptyArchiveFixture).Files {
		parts[part.Name] = part.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, exists := parts[name]
		if !exists {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			decoded, err := base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
			return decoded
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name, input string
		flags       []string
	}{
		{"co-print", "", []string{"-p"}},
		{"co-create", "", nil},
		{"co-numeric", "", []string{"-r1.1"}},
		{"co-tag", "", []string{"-pUNKNOWN"}},
		{"co-working-selector", "", []string{"-p$"}},
		{"co-lock", "", []string{"-l"}},
		{"co-unlock", "", []string{"-u"}},
		{"co-value-lock", "", []string{"-kv", "-l"}},
		{"co-mtime", "", []string{"-M"}},
		{"co-guard", "edited.txt", nil},
		{"co-force", "edited.txt", []string{"-f"}},
		{"co-print-existing", "edited.txt", []string{"-p", "-l"}},
		{"co-date", "", []string{"-p", "-d2026-01-05T03:04:05Z"}},
		{"co-bad-date", "edited.txt", []string{"-f", "-dBAD_DATE"}},
		{"co-bad-mode", "edited.txt", []string{"-f", "-kINVALID"}},
		{"clean-preview", "empty", []string{"-n"}},
		{"clean-remove", "empty", []string{"-q"}},
		{"clean-unlock-empty", "empty", []string{"-q", "-u"}},
		{"clean-default-branch", "empty", []string{"-n"}},
		{"clean-edited", "edited.txt", []string{"-n"}},
		{"clean-explicit-revision", "empty", []string{"-n", "-r1.1"}},
		{"clean-explicit-tag", "empty", []string{"-n", "-rUNKNOWN"}},
		{"clean-missing-keyword", "empty", []string{"-n", "-r$"}},
		{"clean-keyword", "keyword.txt", []string{"-n", "-r$"}},
		{"clean-missing-file", "", []string{"-n", "-rUNKNOWN"}},
		{"clean-bad-mode", "empty", []string{"-n", "-kINVALID"}},
		{"diff-empty", "edited.txt", nil},
		{"diff-selector", "edited.txt", []string{"-r1.1", "-r2.1"}},
		{"merge-empty", "edited.txt", []string{"-p", "-r1.1"}},
		{"merge-working-selector", "empty", []string{"-p", "-r$"}},
		{"merge-in-place", "edited.txt", []string{"-r1.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "input.txt,v")
			working := filepath.Join(dir, "input.txt")
			seed := "plain.txt,v"
			if tc.name == "clean-default-branch" {
				seed = "branch.txt,v"
			}
			original := fixture(t, seed)
			if err := os.WriteFile(archive, original, 0600); err != nil {
				t.Fatal(err)
			}
			if tc.input != "" {
				var input []byte
				if tc.input != "empty" {
					input = fixture(t, tc.input)
				}
				if err := os.WriteFile(working, input, 0600); err != nil {
					t.Fatal(err)
				}
			}
			command, _, _ := strings.Cut(tc.name, "-")
			args := []string{command}
			if command != "clean" {
				args = append(args, "-q")
			}
			child := exec.Command(binary, append(append(args, tc.flags...), "input.txt")...)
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
				t.Errorf("stdout = %q, want %q", stdout.Bytes(), want)
			}
			if (command == "diff" || command == "merge") && !strings.Contains(stderr.String(), "no revisions present") {
				t.Errorf("stderr = %q, want a missing revisions diagnostic", stderr.String())
			}
			assertDiffFile(t, archive, original, true)
			mode := strings.TrimSpace(string(fixture(t, tc.name+".mode")))
			if mode == "absent" {
				assertDiffFile(t, working, nil, false)
				return
			}
			assertDiffFile(t, working, fixture(t, tc.name+".working.base64"), true)
			info, err := os.Stat(working)
			if err != nil {
				t.Fatal(err)
			}
			if writable := info.Mode().Perm()&0200 != 0; writable != (mode == "writable") {
				t.Errorf("working mode = %o, want %s", info.Mode().Perm(), mode)
			}
		})
	}
	t.Run("malformed history protects working file", func(t *testing.T) {
		dir := t.TempDir()
		archive, working := filepath.Join(dir, "input.txt,v"), filepath.Join(dir, "input.txt")
		var malformed []byte
		for _, part := range txtar.Parse(checkoutOperationsFixture).Files {
			if part.Name == "strict.rcs" {
				malformed = bytes.Replace(part.Data, []byte("head\t1.1;"), []byte("head;"), 1)
				break
			}
		}
		if !bytes.HasPrefix(malformed, []byte("head;")) {
			t.Fatal("could not remove the head from the nonempty archive fixture")
		}
		work := fixture(t, "edited.txt")
		for path, data := range map[string][]byte{archive: malformed, working: work} {
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		child := exec.Command(binary, "co", "-q", "-f", "input.txt")
		child.Dir = dir
		if out, err := child.CombinedOutput(); err == nil {
			t.Errorf("checkout accepted a missing head, output %q", out)
		}
		assertDiffFile(t, archive, malformed, true)
		assertDiffFile(t, working, work, true)
	})
}
