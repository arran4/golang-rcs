package main

import (
	"bytes"
	_ "embed"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkin-revision-1-0.txtar
var checkinRevision10Fixture []byte

func TestCheckinRevision10(t *testing.T) {
	ar, err := txtarfixture.Parse(checkinRevision10Fixture)
	if err != nil {
		t.Fatal(err)
	}

	rev10 := ar.MustBytes(t, "rev1.0")
	rev11 := ar.MustBytes(t, "rev1.1")
	nativeInitArchive := ar.MustBytes(t, "after-init.rcs")

	assertArchiveRevisions := func(t *testing.T, archiveBytes []byte) {
		t.Helper()
		parsed, err := rcs.ParseFile(bytes.NewReader(archiveBytes))
		if err != nil {
			t.Fatalf("parse archive: %v", err)
		}
		for _, tc := range []struct {
			rev  string
			want []byte
		}{
			{rev: "1.0", want: rev10},
			{rev: "1.1", want: rev11},
		} {
			verdict, err := parsed.Checkout("", rcs.WithRevision(tc.rev))
			if err != nil {
				t.Fatalf("checkout %s: %v", tc.rev, err)
			}
			if !bytes.Equal([]byte(verdict.Content), tc.want) {
				t.Errorf("checkout %s = %q, want %q", tc.rev, verdict.Content, tc.want)
			}
		}
	}

	t.Run("native-1.0-archive-append-1.1", func(t *testing.T) {
		mem := cli.NewMemFS(fstest.MapFS{
			"work/input.txt,v": &fstest.MapFile{Data: nativeInitArchive, Mode: 0o444},
			"work/input.txt":   &fstest.MapFile{Data: rev11, Mode: 0o644},
		})
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime(
			[]string{"ci", "-q", "-u", "-mfollow-up 1.1", "-wtester", "-d2026/01/03 03:04:05", "input.txt"},
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
		)
		if status != 0 {
			t.Fatalf("ci -u on native 1.0 archive failed: status=%d stderr=%q", status, stderr.String())
		}
		gotArchive, err := mem.ReadFile("work/input.txt,v")
		if err != nil {
			t.Fatal(err)
		}
		assertArchiveRevisions(t, gotArchive)
	})

	t.Run("gorcs-init-1.0-append-1.1", func(t *testing.T) {
		mem := cli.NewMemFS(fstest.MapFS{
			"work/input.txt": &fstest.MapFile{Data: rev10, Mode: 0o644},
		})
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime(
			[]string{"ci", "-q", "-l", "-r1.0", "-minitial 1.0", "-wtester", "-d2026/01/02 03:04:05", "input.txt"},
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
		)
		if status != 0 {
			t.Fatalf("ci -l -r1.0 failed: status=%d stderr=%q", status, stderr.String())
		}
		mem.Files["work/input.txt"] = &fstest.MapFile{Data: rev11, Mode: 0o644}
		status = generatedRunWithRuntime(
			[]string{"ci", "-q", "-u", "-mfollow-up 1.1", "-wtester", "-d2026/01/03 03:04:05", "input.txt"},
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
		)
		if status != 0 {
			t.Fatalf("ci -u after 1.0 failed: status=%d stderr=%q", status, stderr.String())
		}
		gotArchive, err := mem.ReadFile("work/input.txt,v")
		if err != nil {
			t.Fatal(err)
		}
		assertArchiveRevisions(t, gotArchive)
	})
}
