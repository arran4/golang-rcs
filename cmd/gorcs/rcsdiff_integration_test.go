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
	"time"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/rcsdiff.txtar
var rcsDiffFixture []byte

func TestDiffCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(rcsDiffFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			var err error
			data, err = base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if log, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
	}
	for _, tc := range []struct {
		name, working string
		args          []string
		archive       string
	}{
		{name: "equal", working: "identical.txt"},
		{name: "head", working: "modified.txt"},
		{name: "older", working: "modified.txt", args: []string{"-r1.1"}},
		{name: "older-tag", working: "modified.txt", args: []string{"-rBASE"}},
		{name: "pair", args: []string{"-r1.1", "-r1.2", "input.txt,v"}},
		{name: "tag-pair", args: []string{"-rBASE", "-rTIP", "input.txt,v"}},
		{name: "same-pair", args: []string{"-rTIP", "-r1.2", "input.txt,v"}},
		{name: "unified", working: "modified.txt", args: []string{"-qu"}},
		{name: "unified-zero", working: "partial.txt", args: []string{"-q", "-U0"}},
		{name: "unified-large", working: "modified.txt", args: []string{"-q", "-U2147483647"}},
		{name: "unified-zone", working: "modified.txt", args: []string{"-qu", "-z+05:30"}},
		{name: "context", working: "modified.txt", args: []string{"-qc"}},
		{name: "context-zero", working: "modified.txt", args: []string{"-q", "-C0"}},
		{name: "script", working: "partial.txt", args: []string{"-qn"}},
		{name: "empty", working: "empty.txt", args: []string{"-q"}},
		{name: "crlf", working: "crlf.txt", args: []string{"-qn"}},
		{name: "binary", working: "binary.txt", args: []string{"-q"}},
		{name: "binary-forced", working: "binary.txt", args: []string{"-qan"}},
		{name: "keyword", working: "unexpanded.txt", args: []string{"-q", "-kk"}},
		{name: "rcsdir", working: "modified.txt", args: []string{"-q"}, archive: "rcsdir"},
		{name: "missing-working", args: []string{"-q"}},
		{name: "missing-archive", working: "modified.txt", args: []string{"-q"}, archive: "missing"},
		{name: "bad-tag", working: "identical.txt", args: []string{"-q", "-rMISSING"}},
		{name: "bad-revision", working: "identical.txt", args: []string{"-q", "-r9.9"}},
		{name: "bad-context", working: "identical.txt", args: []string{"-q", "-U-1"}},
		{name: "conflicting-format", working: "modified.txt", args: []string{"-q", "-c", "-u"}},
		{name: "three-revisions", working: "identical.txt", args: []string{"-q", "-r1.1", "-r1.2", "-rTIP"}},
		{name: "binary-equal", working: "binary-original.txt", args: []string{"-q"}, archive: "binary.rcs.base64"},
		{name: "binary-archive-script", working: "binary.txt", args: []string{"-qan"}, archive: "binary.rcs.base64"},
		{name: "default-branch", working: "modified.txt", args: []string{"-q"}, archive: "branch.rcs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archiveName, archiveFixture := "input.txt,v", "input.rcs"
			switch tc.archive {
			case "rcsdir":
				if err := os.Mkdir(filepath.Join(dir, "RCS"), 0700); err != nil {
					t.Fatal(err)
				}
				archiveName = filepath.Join("RCS", archiveName)
			case "branch.rcs", "binary.rcs.base64":
				archiveFixture = tc.archive
			}
			var originalArchive, originalWorking []byte
			if tc.archive != "missing" {
				originalArchive = fixture(t, archiveFixture)
				if err := os.WriteFile(filepath.Join(dir, archiveName), originalArchive, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.working != "" {
				originalWorking = fixture(t, tc.working+".base64")
				path := filepath.Join(dir, "input.txt")
				if err := os.WriteFile(path, originalWorking, 0600); err != nil {
					t.Fatal(err)
				}
				mtime := time.Date(2026, 1, 4, 5, 6, 7, 0, time.UTC)
				if err := os.Chtimes(path, mtime, mtime); err != nil {
					t.Fatal(err)
				}
			}
			args := append([]string{"diff"}, tc.args...)
			if args[len(args)-1] != "input.txt,v" {
				args = append(args, "input.txt")
			}
			cmd := exec.Command(binary, args...)
			cmd.Dir = dir
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			status := 0
			if err := cmd.Run(); err != nil {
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
			if want := fixture(t, tc.name+".out.base64"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			wantErr := fixture(t, tc.name+".err.base64")
			if wantStatus == 2 {
				if len(wantErr) != 0 && stderr.Len() == 0 {
					t.Error("expected a diagnostic for the failed comparison")
				}
			} else if !bytes.Equal(stderr.Bytes(), wantErr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
			assertDiffFile(t, filepath.Join(dir, archiveName), originalArchive, tc.archive != "missing")
			assertDiffFile(t, filepath.Join(dir, "input.txt"), originalWorking, tc.working != "")
		})
	}
}

func assertDiffFile(t *testing.T, path string, want []byte, exists bool) {
	t.Helper()
	got, err := os.ReadFile(path)
	if exists && (err != nil || !bytes.Equal(got, want)) {
		t.Errorf("%s was changed", path)
	} else if !exists && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s was created or inaccessible: %v", path, err)
	}
}
