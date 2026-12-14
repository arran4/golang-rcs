package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/working-revision.txtar
var workingRevisionFixture []byte

func TestWorkingRevisionSelector(t *testing.T) {
	ar, err := txtarfixture.Parse(workingRevisionFixture)
	if err != nil {
		t.Fatal(err)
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
			command, _, _ := strings.Cut(tc.name, "-")
			if command == "checkout" && tc.name != "checkout-paired" {
				command = "co"
			}
			working := "input.txt"
			if tc.name == "checkout-paired" {
				working = filepath.Join("work", working)
			}
			archive := "input.txt,v"
			archiveSeed := "input.rcs"
			if tc.seed == "locked.txt" {
				archiveSeed = "locked.rcs"
			}
			initialArchive := ar.MustBytes(t, archiveSeed)
			files := fstest.MapFS{
				"root/" + archive: &fstest.MapFile{Data: initialArchive, Mode: 0o600},
			}
			var initialWorking []byte
			if tc.seed != "" {
				initialWorking = ar.MustBytes(t, tc.seed)
				files["root/"+filepath.ToSlash(working)] = &fstest.MapFile{Data: initialWorking, Mode: 0o600}
			}
			mem := cli.NewMemFS(files)
			args := append([]string{command}, tc.flags...)
			args = append(args, working)
			if tc.name == "checkout-paired" {
				args = append(args, archive)
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(args, &cli.Runtime{
				FS: mem, Dir: "root", Stdout: &stdout, Stderr: &stderr,
				Getenv: func(k string) string {
					if k == "USER" {
						return "tester"
					}
					return ""
				},
			})
			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := ar.OptionalBytes(tc.name + ".stdout"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			wantArchive := initialArchive
			if ar.Has(tc.name + ".archive") {
				wantArchive = ar.MustBytes(t, tc.name+".archive")
			}
			wantWorking := initialWorking
			if ar.Has(tc.name + ".working") {
				wantWorking = ar.MustBytes(t, tc.name+".working")
			}
			gotArchive, err := mem.ReadFile("root/" + archive)
			if err != nil || !bytes.Equal(gotArchive, wantArchive) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, wantArchive)
			}
			gotWorking, err := mem.ReadFile("root/" + filepath.ToSlash(working))
			if ar.Has(tc.name + ".removed") {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file unexpectedly exists: %v", err)
				}
			} else if wantWorking == nil {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file unexpectedly exists: %v", err)
				}
			} else if err != nil || !bytes.Equal(gotWorking, wantWorking) {
				t.Errorf("working = %q, %v, want %q", gotWorking, err, wantWorking)
			}
		})
	}
}
