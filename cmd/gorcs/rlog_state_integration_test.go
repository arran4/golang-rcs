package main

import (
	"bytes"
	_ "embed"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/rlog-state.txtar
var rlogStateFixture []byte

func TestStateLogCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(rlogStateFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, archive, file, filter string
	}{
		{"single", "trunk.rcs", "input.txt", "-sRel"},
		{"multiple", "trunk.rcs", "input.txt", "-sRel,Exp"},
		{"unmatched", "trunk.rcs", "input.txt", "-sMissing"},
		{"explicit-archive", "trunk.rcs", "input.txt,v", "-sRel"},
		{"branched", "branch.rcs", "input.txt", "-sRel,Prod,Exp"},
		{"selected-branch", "branch.rcs", "input.txt", "-sRel"},
		{"no-final-lf", "no-final-lf.rcs", "input.txt", "-sExp"},
		{"empty-message", "empty-log.rcs", "input.txt", "-sRel,Exp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := ar.MustBytes(t, tc.archive)
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: original, Mode: 0o600},
			})
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime([]string{"log", tc.filter, tc.file}, &cli.Runtime{
				FS:     mem,
				Dir:    "work",
				Stdout: &stdout,
				Stderr: &stderr,
			})
			if status != 0 || stderr.Len() != 0 {
				t.Fatalf("gorcs log status=%d stderr=%q", status, stderr.String())
			}
			if diff := cmp.Diff(ar.MustString(t, tc.name+".stdout"), stdout.String()); diff != "" {
				t.Errorf("stdout (-want +got):\n%s", diff)
			}
			after, err := mem.ReadFile("work/input.txt,v")
			if err != nil || !bytes.Equal(original, after) {
				t.Errorf("archive was modified: %v", err)
			}
		})
	}

	t.Run("missing archive", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime([]string{"log", "-sRel", "missing.txt"}, &cli.Runtime{
			FS:     cli.NewMemFS(nil),
			Dir:    "work",
			Stdout: &stdout,
			Stderr: &stderr,
		})
		if status != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("status = %d, stdout = %q, stderr = %q", status, stdout.String(), stderr.String())
		}
	})
}
