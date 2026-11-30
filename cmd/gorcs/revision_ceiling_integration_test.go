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

//go:embed testdata/revision-ceiling.txtar
var revisionCeilingFixture []byte

func TestNativeRevisionCeiling(t *testing.T) {
	parts := make(map[string][]byte)
	for _, part := range txtar.Parse(revisionCeilingFixture).Files {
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
	for _, tc := range []struct {
		name, command string
		args          []string
		bounded       bool
	}{
		{name: "trunk-gap", args: []string{"-p1.2"}},
		{name: "trunk-above", args: []string{"-p1.9"}},
		{name: "trunk-below", args: []string{"-p1.0"}},
		{name: "absent-trunk", args: []string{"-p9.9"}},
		{name: "branch-gap", args: []string{"-p1.1.2.2"}},
		{name: "branch-above", args: []string{"-p1.1.2.8"}},
		{name: "branch-below", args: []string{"-p1.1.2.0"}},
		{name: "absent-branch", args: []string{"-p1.1.4.5"}},
		{name: "padded-trunk", args: []string{"-p01.0002"}},
		{name: "padded-branch", args: []string{"-p01.001.0002.03"}},
		{name: "numeric-selector-precedes-tag", args: []string{"-p1"}},
		{name: "relative-trunk", args: []string{"-p.2"}},
		{name: "exact-tag", args: []string{"-pEXACT"}},
		{name: "padded-tag", args: []string{"-pZEROTAG"}},
		{name: "dangling-trunk", args: []string{"-pTRUNKGAP"}},
		{name: "dangling-branch", args: []string{"-pBRANCHGAP"}},
		{name: "branch-tag", args: []string{"-pSIDE"}},
		{name: "cvs-branch", args: []string{"-pMAGIC"}},
		{name: "raw-trunk", args: []string{"-ko", "-p1.2"}},
		{name: "exact-state", args: []string{"-p1.2", "-sExp"}},
		{name: "rejected-state", args: []string{"-p1.9", "-sExp"}},
		{name: "rejected-date", args: []string{"-p1.9", "-d2026-01-02T03:04:05Z"}},
		{name: "branch-state", args: []string{"-p1.1.2", "-sExp"}},
		{name: "default-trunk-date", args: []string{"-p", "-d2026-01-02T03:04:05Z"}},
		{name: "diff-gap", command: "diff", args: []string{"-r1.2"}},
		{name: "diff-two-dangling", command: "diff", args: []string{"-rTRUNKGAP", "-rBRANCHGAP"}},
		{name: "diff-equal", command: "diff", args: []string{"-r1.9", "-r1.3"}},
		{name: "diff-below", command: "diff", args: []string{"-r1.0"}},
		{name: "default-ceiling", args: []string{"-p"}, bounded: true},
		{name: "relative-default", args: []string{"-p.8"}, bounded: true},
		{name: "relative-branch-tip", args: []string{"-p."}, bounded: true},
		{name: "default-rejected-state", args: []string{"-p", "-sRel"}, bounded: true},
		{name: "diff-default-ceiling", command: "diff", bounded: true},
		{name: "lock", args: []string{"-p", "-l1.2", "-wtester"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archiveName := "input.rcs"
			if tc.bounded {
				archiveName = "bounded.rcs"
			}
			originalArchive, originalWorking := fixture(t, archiveName), fixture(t, "working.txt")
			archive, working := filepath.Join(dir, "input.txt,v"), filepath.Join(dir, "input.txt")
			for path, data := range map[string][]byte{archive: originalArchive, working: originalWorking} {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			command := tc.command
			if command == "" {
				command = "co"
			}
			args := append([]string{command, "-q"}, tc.args...)
			child := exec.Command(binary, append(args, "input.txt")...)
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
			wantStdout, err := base64.StdEncoding.DecodeString(string(fixture(t, tc.name+".out.base64")))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(stdout.Bytes(), wantStdout) {
				t.Errorf("stdout = %q, want %q", stdout.String(), wantStdout)
			}
			if tc.name == "lock" {
				originalArchive = fixture(t, "locked.rcs")
			}
			assertDiffFile(t, archive, originalArchive, true)
			assertDiffFile(t, working, originalWorking, true)
		})
	}
}
