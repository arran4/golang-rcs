package main

import (
	"bytes"
	_ "embed"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-lock-edit.txtar
var checkoutLockEditFixture []byte

func TestCheckoutAndCleanLockEdits(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutLockEditFixture)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, args, user     string
		archive, wantArchive string
		working, wantWorking string
		wantStdout, wantErr  string
		wantMode             os.FileMode
		legacyHeader         bool
	}{
		{name: "lock another revision", args: "co -q -f -l1.2", archive: "older.rcs", wantArchive: "locked.rcs", wantWorking: "work-locked.txt", wantMode: 0o600},
		{name: "lock sole owned revision", args: "co -q -f -l", archive: "older.rcs", wantWorking: "work-renewed.txt", wantMode: 0o600},
		{name: "print and lock", args: "co -q -p -l1.2", archive: "older.rcs", wantArchive: "locked.rcs", wantWorking: "modified.txt", wantStdout: "print-locked.txt"},
		{name: "unlock sole owned revision", args: "co -q -f -u", archive: "older.rcs", wantArchive: "unlocked.rcs", wantWorking: "work-unlocked.txt", wantMode: 0o400},
		{name: "ambiguous lock", args: "co -q -f -l", archive: "locked.rcs", wantWorking: "modified.txt", wantErr: "multiple revisions locked by tester"},
		{name: "explicit lock with multiple locks", args: "co -q -f -l1.1", archive: "locked.rcs", wantWorking: "modified.txt", wantErr: "multiple revisions locked by tester"},
		{name: "print and unlock with multiple locks", args: "co -q -p -u1.2", archive: "locked.rcs", wantWorking: "modified.txt", wantErr: "multiple revisions locked by tester"},
		{name: "foreign lock", args: "co -q -f -l1.2", user: "another", archive: "locked.rcs", wantWorking: "modified.txt", wantErr: "already locked by tester"},
		{name: "clean preview", args: "clean -n -u1.2", archive: "locked.rcs", working: "work-locked.txt", wantWorking: "work-locked.txt", wantStdout: "preview.txt"},
		{name: "clean named lock", args: "clean -q -u1.2", archive: "locked.rcs", wantArchive: "older.rcs", working: "work-locked.txt"},
		{name: "clean sole owned lock", args: "clean -q -u", archive: "older.rcs", wantArchive: "unlocked.rcs", working: "work-renewed.txt"},
		{name: "clean with multiple locks", args: "clean -q -u", archive: "locked.rcs", working: "work-locked.txt", wantWorking: "work-locked.txt", wantErr: "multiple revisions locked by tester"},
		{name: "clean modified file", args: "clean -q -u1.2", archive: "locked.rcs", wantWorking: "modified.txt"},
		{name: "lock with CRLF header", args: "co -q -f -l1.2", archive: "older.rcs", wantArchive: "locked.rcs", wantWorking: "work-locked.txt", legacyHeader: true},
		{name: "clean with CRLF header", args: "clean -q -u1.2", archive: "locked.rcs", wantArchive: "older.rcs", working: "work-locked.txt", legacyHeader: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := tc.user
			if user == "" {
				user = "tester"
			}
			wantArchiveName := tc.wantArchive
			if wantArchiveName == "" {
				wantArchiveName = tc.archive
			}
			workingName := tc.working
			if workingName == "" {
				workingName = "modified.txt"
			}
			archiveBytes, wantArchive := ar.MustBytes(t, tc.archive), ar.MustBytes(t, wantArchiveName)
			if tc.legacyHeader {
				archiveBytes = checkoutLockLegacyHeader(t, archiveBytes)
				wantArchive = checkoutLockLegacyHeader(t, wantArchive)
			}
			oldTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: archiveBytes, Mode: 0o600, ModTime: oldTime},
				"work/input.txt":   &fstest.MapFile{Data: ar.MustBytes(t, workingName), Mode: 0o600},
			})
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(append(strings.Fields(tc.args), "input.txt"), &cli.Runtime{
				FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr,
				Getenv: func(k string) string {
					if k == "USER" {
						return user
					}
					if k == "TZ" {
						return "UTC"
					}
					return ""
				},
			})
			if tc.wantErr != "" {
				if status == 0 || !strings.Contains(stderr.String(), tc.wantErr) {
					t.Errorf("status = %d with stderr %q, want %q", status, stderr.String(), tc.wantErr)
				}
			} else if status != 0 {
				t.Fatalf("status = %d, stderr = %q", status, stderr.String())
			}
			if want := ar.OptionalBytes(tc.wantStdout); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.Bytes(), want)
			}
			if tc.wantWorking == "" {
				if _, err := mem.Stat("work/input.txt"); err == nil {
					t.Error("working file still exists after clean")
				}
			} else {
				gotWork, err := mem.ReadFile("work/input.txt")
				if want := ar.MustBytes(t, tc.wantWorking); err != nil || !bytes.Equal(gotWork, want) {
					t.Errorf("working file = %q, %v, want %q", gotWork, err, want)
				}
			}
			if tc.wantMode != 0 {
				info, err := mem.Stat("work/input.txt")
				if err != nil {
					t.Error(err)
				} else if mode := info.Mode().Perm() & 0o600; mode != tc.wantMode {
					t.Errorf("working owner mode = %o, want %o", mode, tc.wantMode)
				}
			}
			gotArchive, err := mem.ReadFile("work/input.txt,v")
			if err != nil || !bytes.Equal(gotArchive, wantArchive) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, wantArchive)
			}
			if tc.archive == wantArchiveName {
				info, err := mem.Stat("work/input.txt,v")
				if err != nil {
					t.Error(err)
				} else if !info.ModTime().Equal(oldTime) {
					t.Errorf("archive was rewritten: modification time = %v", info.ModTime())
				}
			}
		})
	}
}

func checkoutLockLegacyHeader(t *testing.T, archive []byte) []byte {
	t.Helper()
	header, body, ok := bytes.Cut(archive, []byte("comment"))
	if !ok {
		t.Fatal("fixture archive has no comment field")
	}
	header = bytes.Replace(header, []byte("head\t"), []byte("head \t "), 1)
	header = bytes.ReplaceAll(header, []byte("\n"), []byte("\r\n"))
	return append(append(header, "comment"...), body...)
}
