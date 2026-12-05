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
		lockedArchive string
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
		{name: "compound-branch-floor", args: []string{"-pSIDE.2"}},
		{name: "compound-branch-above", args: []string{"-pSIDE.8"}},
		{name: "compound-branch-point", args: []string{"-pEXACT.2.4"}},
		{name: "compound-nested-symbol", args: []string{"-pMAJOR.MAJOR"}},
		{name: "compound-relative-trunk", args: []string{"-p.MAJOR"}},
		{name: "compound-missing-symbol", args: []string{"-pUNKNOWN.1"}},
		{name: "compound-relative-reset", args: []string{"-pEXACT..2"}},
		{name: "compound-below", args: []string{"-pSIDE.0"}},
		{name: "compound-branch-filter", args: []string{"-pEXACT.2", "-sExp"}},
		{name: "compound-fixed-filter", args: []string{"-pSIDE.8", "-sExp"}},
		{name: "compound-symbol-terminal", args: []string{"-pEXACT."}},
		{name: "compound-branch-terminal", args: []string{"-pSIDE."}},
		{name: "compound-numeric-terminal", args: []string{"-p1.1.2."}},
		{name: "compound-invalid-terminal", args: []string{"-pEXACT.2."}},
		{name: "compound-padded-terminal", args: []string{"-p01."}},
		{name: "compound-cvs", args: []string{"-pMAGIC.2"}},
		{name: "cvs-branch", args: []string{"-pMAGIC"}},
		{name: "raw-trunk", args: []string{"-ko", "-p1.2"}},
		{name: "exact-state", args: []string{"-p1.2", "-sExp"}},
		{name: "rejected-state", args: []string{"-p1.9", "-sExp"}},
		{name: "rejected-date", args: []string{"-p1.9", "-d2026-01-02T03:04:05Z"}},
		{name: "branch-state", args: []string{"-p1.1.2", "-sExp"}},
		{name: "default-trunk-date", args: []string{"-p", "-d2026-01-02T03:04:05Z"}},
		{name: "compound-diff", command: "diff", args: []string{"-rSIDE.2", "-rEXACT.2.4"}},
		{name: "compound-diff-unknown", command: "diff", args: []string{"-rUNKNOWN.1"}},
		{name: "diff-gap", command: "diff", args: []string{"-r1.2"}},
		{name: "diff-two-dangling", command: "diff", args: []string{"-rTRUNKGAP", "-rBRANCHGAP"}},
		{name: "diff-equal", command: "diff", args: []string{"-r1.9", "-r1.3"}},
		{name: "diff-below", command: "diff", args: []string{"-r1.0"}},
		{name: "default-ceiling", args: []string{"-p"}, bounded: true},
		{name: "relative-default", args: []string{"-p.8"}, bounded: true},
		{name: "relative-branch-tip", args: []string{"-p."}, bounded: true},
		{name: "default-rejected-state", args: []string{"-p", "-sRel"}, bounded: true},
		{name: "diff-default-ceiling", command: "diff", bounded: true},
		{name: "compound-relative-default", args: []string{"-p.MAJOR"}, bounded: true},
		{name: "lock", args: []string{"-p", "-l1.2", "-wtester"}, lockedArchive: "locked.rcs"},
		{name: "compound-lock", args: []string{"-p", "-lSIDE.2", "-wtester"}, lockedArchive: "compound-locked.rcs"},
		{name: "clean-trunk-gap", command: "clean", args: []string{"-r1.2"}},
		{name: "clean-branch-gap", command: "clean", args: []string{"-r1.1.2.2"}},
		{name: "clean-compound-gap", command: "clean", args: []string{"-rSIDE.2"}},
		{name: "clean-compound-tip", command: "clean", args: []string{"-rEXACT.2"}},
		{name: "clean-mismatch", command: "clean", args: []string{"-r1.9"}},
		{name: "clean-preview", command: "clean", args: []string{"-nSIDE.2"}},
		{name: "clean-unknown", command: "clean", args: []string{"-rUNKNOWN.1"}},
		{name: "clean-bounded-default", command: "clean", bounded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archiveName := "input.rcs"
			if tc.bounded {
				archiveName = "bounded.rcs"
			}
			originalArchive, originalWorking := fixture(t, archiveName), fixture(t, "working.txt")
			keepWorking := true
			if tc.command == "clean" {
				var err error
				originalWorking, err = base64.StdEncoding.DecodeString(string(fixture(t, tc.name+".working.base64")))
				if err != nil {
					t.Fatal(err)
				}
				exists := strings.TrimSpace(string(fixture(t, tc.name+".working-exists")))
				if exists != "yes" && exists != "no" {
					t.Fatalf("invalid native working file state %q", exists)
				}
				keepWorking = exists == "yes"
			}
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
			args := []string{command}
			if command != "clean" {
				args = append(args, "-q")
			}
			args = append(args, tc.args...)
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
			if tc.lockedArchive != "" {
				originalArchive = fixture(t, tc.lockedArchive)
			}
			assertDiffFile(t, archive, originalArchive, true)
			assertDiffFile(t, working, originalWorking, keepWorking)
		})
	}
}
