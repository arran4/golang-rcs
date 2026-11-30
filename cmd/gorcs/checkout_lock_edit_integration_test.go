package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-lock-edit.txtar
var checkoutLockEditFixture []byte

func TestCheckoutAndCleanLockEdits(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, entry := range txtar.Parse(checkoutLockEditFixture).Files {
		name, ok := strings.CutSuffix(entry.Name, ".base64")
		if !ok {
			fixture[entry.Name] = entry.Data
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(string(entry.Data))
		if err != nil {
			t.Fatalf("decode %s: %v", entry.Name, err)
		}
		fixture[name] = decoded
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}

	for _, tc := range []struct {
		name, args, user     string
		archive, wantArchive string
		working, wantWorking string
		wantStdout, wantErr  string
		wantMode             os.FileMode
		legacyHeader         bool
	}{
		{name: "lock another revision", args: "co -q -f -l1.2", archive: "older.rcs", wantArchive: "locked.rcs", wantWorking: "work-locked.txt", wantMode: 0600},
		{name: "lock sole owned revision", args: "co -q -f -l", archive: "older.rcs", wantWorking: "work-renewed.txt", wantMode: 0600},
		{name: "print and lock", args: "co -q -p -l1.2", archive: "older.rcs", wantArchive: "locked.rcs", wantWorking: "modified.txt", wantStdout: "print-locked.txt"},
		{name: "unlock sole owned revision", args: "co -q -f -u", archive: "older.rcs", wantArchive: "unlocked.rcs", wantWorking: "work-unlocked.txt", wantMode: 0400},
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
			if tc.user == "" {
				tc.user = "tester"
			}
			if tc.wantArchive == "" {
				tc.wantArchive = tc.archive
			}
			if tc.working == "" {
				tc.working = "modified.txt"
			}
			archiveBytes, wantArchive := fixture[tc.archive], fixture[tc.wantArchive]
			if tc.legacyHeader {
				archiveBytes = checkoutLockLegacyHeader(t, archiveBytes)
				wantArchive = checkoutLockLegacyHeader(t, wantArchive)
			}
			dir := t.TempDir()
			archive, working := filepath.Join(dir, "input.txt,v"), filepath.Join(dir, "input.txt")
			if err := os.WriteFile(archive, archiveBytes, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(working, fixture[tc.working], 0600); err != nil {
				t.Fatal(err)
			}
			oldTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(archive, oldTime, oldTime); err != nil {
				t.Fatal(err)
			}

			command := exec.Command(binary, append(strings.Fields(tc.args), "input.txt")...)
			command.Dir = dir
			command.Env = append(os.Environ(), "USER="+tc.user, "TZ=UTC")
			var stderr bytes.Buffer
			command.Stderr = &stderr
			out, err := command.Output()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(stderr.String(), tc.wantErr) {
					t.Errorf("command error = %v with stderr %q, want %q", err, &stderr, tc.wantErr)
				}
			} else if err != nil {
				t.Errorf("command failed: %v\n%s", err, &stderr)
			}
			if want := fixture[tc.wantStdout]; !bytes.Equal(out, want) {
				t.Errorf("stdout = %q, want %q", out, want)
			}

			gotWork, err := os.ReadFile(working)
			if tc.wantWorking == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file remains after clean: %q, %v", gotWork, err)
				}
			} else if want := fixture[tc.wantWorking]; err != nil || !bytes.Equal(gotWork, want) {
				t.Errorf("working file = %q, %v, want %q", gotWork, err, want)
			}
			if tc.wantMode != 0 {
				info, err := os.Stat(working)
				if err != nil {
					t.Error(err)
				} else if mode := info.Mode().Perm() & 0600; mode != tc.wantMode {
					t.Errorf("working owner mode = %o, want %o", mode, tc.wantMode)
				}
			}
			gotArchive, err := os.ReadFile(archive)
			if err != nil || !bytes.Equal(gotArchive, wantArchive) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, wantArchive)
			}
			if tc.archive == tc.wantArchive {
				info, err := os.Stat(archive)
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
