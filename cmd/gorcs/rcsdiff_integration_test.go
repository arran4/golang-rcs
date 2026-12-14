package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/rcsdiff.txtar
var rcsDiffFixture []byte

func TestDiffCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(rcsDiffFixture)
	if err != nil {
		t.Fatal(err)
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
		{name: "binary-equal", working: "binary-original.txt", args: []string{"-q"}, archive: "binary.rcs"},
		{name: "binary-archive-script", working: "binary.txt", args: []string{"-qan"}, archive: "binary.rcs"},
		{name: "default-branch", working: "modified.txt", args: []string{"-q"}, archive: "branch.rcs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{}
			archiveName, archiveFixture := "work/input.txt,v", "input.rcs"
			switch tc.archive {
			case "rcsdir":
				archiveName = "work/RCS/input.txt,v"
			case "branch.rcs", "binary.rcs":
				archiveFixture = tc.archive
			}
			var originalArchive, originalWorking []byte
			if tc.archive != "missing" {
				originalArchive = ar.MustBytes(t, archiveFixture)
				files[archiveName] = &fstest.MapFile{Data: originalArchive, Mode: 0o600}
			}
			if tc.working != "" {
				originalWorking = ar.MustBytes(t, tc.working)
				files["work/input.txt"] = &fstest.MapFile{
					Data:    originalWorking,
					Mode:    0o600,
					ModTime: time.Date(2026, 1, 4, 5, 6, 7, 0, time.UTC),
				}
			}
			mem := cli.NewMemFS(files)
			args := append([]string{"diff"}, tc.args...)
			if args[len(args)-1] != "input.txt,v" {
				args = append(args, "input.txt")
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(args, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := ar.OptionalBytes(tc.name + ".out"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			wantErr := ar.OptionalBytes(tc.name + ".err")
			if wantStatus == 2 {
				if len(wantErr) != 0 && stderr.Len() == 0 {
					t.Error("expected a diagnostic for the failed comparison")
				}
			} else if !bytes.Equal(stderr.Bytes(), wantErr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
			assertDiffMemFile(t, mem, archiveName, originalArchive, tc.archive != "missing")
			assertDiffMemFile(t, mem, "work/input.txt", originalWorking, tc.working != "")
		})
	}
}

func assertDiffMemFile(t *testing.T, mem *cli.MemFS, path string, want []byte, exists bool) {
	t.Helper()
	got, err := mem.ReadFile(path)
	if exists && (err != nil || !bytes.Equal(got, want)) {
		t.Errorf("%s was changed (%v)", path, err)
	} else if !exists && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s was created or inaccessible: %v", path, err)
	}
}
