package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkin-options.txtar
var checkinOptionsFixture []byte

func TestCheckinOptionsAgainstGNU(t *testing.T) {
	entries := make(map[string][]byte)
	var cases []string
	for _, entry := range txtar.Parse(checkinOptionsFixture).Files {
		entries[entry.Name] = entry.Data
		if name, ok := strings.CutSuffix(entry.Name, "/options.json"); ok {
			cases = append(cases, name)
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
			if err := json.Unmarshal(entries[name+"/options.json"], &options); err != nil {
				t.Fatal(err)
			}
			if options.LocalOffset != nil {
				// Fix the local zone for -zLT independently of the host setup.
				local := time.Local
				t.Cleanup(func() { time.Local = local })
				time.Local = time.FixedZone("fixture", *options.LocalOffset)
			}

			working := filepath.Join(t.TempDir(), "input.txt")
			archive := working + ",v"
			if err := os.WriteFile(working, checkinFixtureBytes(t, entries, name+"/input.txt"), 0600); err != nil {
				t.Fatal(err)
			}
			_, hasArchive := entries[name+"/input.txt,v.base64"]
			if hasArchive {
				if err := os.WriteFile(archive, checkinFixtureBytes(t, entries, name+"/input.txt,v"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			if options.Error != "" {
				for _, path := range []string{archive, working} {
					if err := os.Chtimes(path, old, old); err != nil {
						t.Fatal(err)
					}
				}
			}
			if hasArchive {
				if err := os.Chmod(archive, 0400); err != nil {
					t.Fatal(err)
				}
			}

			err := runCi(t, append(options.Args, working)...)
			switch {
			case options.Error != "":
				if err == nil || !strings.Contains(err.Error(), options.Error) {
					t.Fatalf("ci error = %v, want %q", err, options.Error)
				}
				for _, path := range []string{archive, working} {
					info, err := os.Stat(path)
					if err != nil || !info.ModTime().Equal(old) {
						t.Errorf("failed check-in changed %s: %v, %v", path, info, err)
					}
				}
			case err != nil:
				t.Fatalf("ci: %v", err)
			}

			got, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			wantArchive := string(checkinFixtureBytes(t, entries, name+"/expected.txt,v"))
			gotArchive := string(got)
			// A new model archive has an extra separator LF after the last
			// closing quote. Compare everything inside that quote unchanged.
			if !hasArchive && strings.HasSuffix(wantArchive, "@\n") && gotArchive == wantArchive+"\n" {
				gotArchive = strings.TrimSuffix(gotArchive, "\n")
			}
			if delta := cmp.Diff(wantArchive, gotArchive); delta != "" {
				t.Errorf("archive bytes (-GNU +gorcs):\n%s", delta)
			}
			archiveInfo, err := os.Stat(archive)
			if err != nil {
				t.Fatal(err)
			}
			if archiveInfo.Mode().Perm()&0200 != 0 {
				t.Errorf("archive is writable: %o", archiveInfo.Mode().Perm())
			}
			got, err = os.ReadFile(working)
			if _, kept := entries[name+"/expected.txt.base64"]; kept {
				if err != nil {
					t.Fatal(err)
				}
				if delta := cmp.Diff(string(checkinFixtureBytes(t, entries, name+"/expected.txt")), string(got)); delta != "" {
					t.Errorf("working bytes (-GNU +gorcs):\n%s", delta)
				}
				info, err := os.Stat(working)
				if err != nil {
					t.Fatal(err)
				}
				if writable := info.Mode().Perm()&0200 != 0; writable != (options.Error != "") {
					t.Errorf("unexpected working file permissions %o", info.Mode().Perm())
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("working file after check-in = %q, %v, want removal", got, err)
			}

			parsed := parseArchive(t, archive)
			wantRevisions := 0
			for key := range entries {
				if strings.HasPrefix(key, name+"/revision-") {
					wantRevisions++
				}
			}
			if len(parsed.RevisionHeads) != wantRevisions {
				t.Errorf("revision count = %d, want %d", len(parsed.RevisionHeads), wantRevisions)
			}
			for _, revision := range parsed.RevisionHeads {
				id := revision.Revision.String()
				want := checkinFixtureBytes(t, entries, name+"/revision-"+id)
				result, err := parsed.Checkout("", rcs.WithRevision(id))
				if err != nil {
					t.Errorf("checkout %s: %v", id, err)
					continue
				}
				if delta := cmp.Diff(string(want), result.Content); delta != "" {
					t.Errorf("revision %s (-GNU +gorcs):\n%s", id, delta)
				}
			}
		})
	}
}

func checkinFixtureBytes(t *testing.T, entries map[string][]byte, name string) []byte {
	t.Helper()
	encoded, ok := entries[name+".base64"]
	if !ok {
		t.Fatalf("missing fixture entry %s", name)
	}
	data, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return data
}
