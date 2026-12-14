package main

import (
	"bytes"
	_ "embed"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/revision-ceiling.txtar
var revisionCeilingFixture []byte

func TestNativeRevisionCeiling(t *testing.T) {
	ar, err := txtarfixture.Parse(revisionCeilingFixture)
	if err != nil {
		t.Fatal(err)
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
			archiveName := "input.rcs"
			if tc.bounded {
				archiveName = "bounded.rcs"
			}
			originalArchive, originalWorking := ar.MustBytes(t, archiveName), ar.MustBytes(t, "working.txt")
			keepWorking := true
			if tc.command == "clean" {
				originalWorking = ar.MustBytes(t, tc.name+".working")
				exists := string(bytes.TrimSpace(ar.MustBytes(t, tc.name+".working-exists")))
				if exists != "yes" && exists != "no" {
					t.Fatalf("invalid native working file state %q", exists)
				}
				keepWorking = exists == "yes"
			}
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: originalArchive, Mode: 0o600},
				"work/input.txt":   &fstest.MapFile{Data: originalWorking, Mode: 0o600},
			})
			command := tc.command
			if command == "" {
				command = "co"
			}
			args := []string{command}
			if command != "clean" {
				args = append(args, "-q")
			}
			args = append(args, tc.args...)
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				append(args, "input.txt"),
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if wantStdout := ar.OptionalBytes(tc.name + ".out"); !bytes.Equal(stdout.Bytes(), wantStdout) {
				t.Errorf("stdout = %q, want %q", stdout.String(), wantStdout)
			}
			if tc.lockedArchive != "" {
				originalArchive = ar.MustBytes(t, tc.lockedArchive)
			}
			assertDiffMemFile(t, mem, "work/input.txt,v", originalArchive, true)
			assertDiffMemFile(t, mem, "work/input.txt", originalWorking, keepWorking)
		})
	}
}
