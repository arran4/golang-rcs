package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/checkin-options.txtar
var checkinOptionsFixture []byte

func TestCheckinOptionsAgainstGNU(t *testing.T) {
	ar, err := txtarfixture.Parse(checkinOptionsFixture)
	if err != nil {
		t.Fatal(err)
	}
	var cases []string
	for _, name := range ar.Names() {
		if caseName, ok := strings.CutSuffix(name, "/options.json"); ok {
			cases = append(cases, caseName)
		}
	}
	if len(cases) == 0 {
		t.Fatal("no check-in cases in the fixture")
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			var options struct {
				Args        []string
				LocalOffset *int `json:"local_offset"`
				Error       string
			}
			if err := json.Unmarshal(ar.MustBytes(t, name+"/options.json"), &options); err != nil {
				t.Fatal(err)
			}
			if options.LocalOffset != nil {
				// Fix the local zone for -zLT independently of the host setup.
				local := time.Local
				t.Cleanup(func() { time.Local = local })
				time.Local = time.FixedZone("fixture", *options.LocalOffset)
			}

			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			files := fstest.MapFS{
				"work/input.txt": &fstest.MapFile{
					Data:    ar.MustBytes(t, name+"/input.txt"),
					Mode:    0o600,
					ModTime: old,
				},
			}
			hasArchive := ar.Has(name + "/input.txt,v")
			if hasArchive {
				files["work/input.txt,v"] = &fstest.MapFile{
					Data:    ar.MustBytes(t, name+"/input.txt,v"),
					Mode:    0o400,
					ModTime: old,
				}
			}
			mem := cli.NewMemFS(files)
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(append(append([]string{"ci"}, options.Args...), "input.txt"), &cli.Runtime{
				FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr,
			})
			switch {
			case options.Error != "":
				if status == 0 || !strings.Contains(stderr.String(), options.Error) {
					t.Fatalf("ci status=%d stderr=%q, want %q", status, stderr.String(), options.Error)
				}
				for _, path := range []string{"work/input.txt,v", "work/input.txt"} {
					info, err := mem.Stat(path)
					if err != nil || !info.ModTime().Equal(old) {
						t.Errorf("failed check-in changed %s: %v, %v", path, info, err)
					}
				}
			case status != 0:
				t.Fatalf("ci status=%d stderr=%q", status, stderr.String())
			}

			archiveBytes, err := mem.ReadFile("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			wantArchive := ar.MustString(t, name+"/expected.txt,v")
			gotArchive := string(archiveBytes)
			// A new model archive has an extra separator LF after the last
			// closing quote. Compare everything inside that quote unchanged.
			if !hasArchive && strings.HasSuffix(wantArchive, "@\n") && gotArchive == wantArchive+"\n" {
				gotArchive = strings.TrimSuffix(gotArchive, "\n")
			}
			if delta := cmp.Diff(wantArchive, gotArchive); delta != "" {
				t.Errorf("archive bytes (-GNU +gorcs):\n%s", delta)
			}
			archiveInfo, err := mem.Stat("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			if archiveInfo.Mode().Perm()&0o200 != 0 {
				t.Errorf("archive is writable: %o", archiveInfo.Mode().Perm())
			}
			got, err := mem.ReadFile("work/input.txt")
			if ar.Has(name + "/expected.txt") {
				if err != nil {
					t.Fatal(err)
				}
				if delta := cmp.Diff(ar.MustString(t, name+"/expected.txt"), string(got)); delta != "" {
					t.Errorf("working bytes (-GNU +gorcs):\n%s", delta)
				}
				info, err := mem.Stat("work/input.txt")
				if err != nil {
					t.Fatal(err)
				}
				if writable := info.Mode().Perm()&0o200 != 0; writable != (options.Error != "") {
					t.Errorf("unexpected working file permissions %o", info.Mode().Perm())
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("working file after check-in = %q, %v, want removal", got, err)
			}

			parsed, err := rcs.ParseFile(bytes.NewReader(archiveBytes))
			if err != nil {
				t.Fatal(err)
			}
			wantRevisions := 0
			for _, key := range ar.Names() {
				if strings.HasPrefix(key, name+"/revision-") {
					wantRevisions++
				}
			}
			if len(parsed.RevisionHeads) != wantRevisions {
				t.Errorf("revision count = %d, want %d", len(parsed.RevisionHeads), wantRevisions)
			}
			for _, revision := range parsed.RevisionHeads {
				id := revision.Revision.String()
				want := ar.MustString(t, name+"/revision-"+id)
				result, err := parsed.Checkout("", rcs.WithRevision(id))
				if err != nil {
					t.Errorf("checkout %s: %v", id, err)
					continue
				}
				if delta := cmp.Diff(want, result.Content); delta != "" {
					t.Errorf("revision %s (-GNU +gorcs):\n%s", id, delta)
				}
			}
		})
	}
}
