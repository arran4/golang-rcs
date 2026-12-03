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
	"time"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-operations.txtar
var checkoutOperationsFixture []byte

func TestCheckoutOperations(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(checkoutOperationsFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			var err error
			data, err = base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}
	for _, tc := range []struct {
		name, archive string
		args          []string
		working       string
		foreignUser   bool
	}{
		{name: "kv", args: []string{"-kkv"}},
		{name: "k", args: []string{"-kk"}},
		{name: "o", args: []string{"-ko"}},
		{name: "v", archive: "loose.rcs", args: []string{"-kv"}},
		{name: "kvl", archive: "locked.rcs", args: []string{"-kkvl"}},
		{name: "binary", archive: "binary.rcs.base64", args: []string{"-kb"}},
		{name: "existing-lock", archive: "locked.rcs"},
		{name: "lock-head", args: []string{"-l"}},
		{name: "renew-lock", archive: "locked.rcs", args: []string{"-l"}},
		{name: "deny-edited-lock", args: []string{"-l"}, working: "modified.txt"},
		{name: "unlock-forced", archive: "locked.rcs", args: []string{"-f", "-u"}, working: "modified.txt"},
		{name: "deny-foreign-unlock", archive: "locked.rcs", args: []string{"-f", "-u"}, working: "modified.txt", foreignUser: true},
		{name: "deny-foreign-print-unlock", archive: "locked.rcs", args: []string{"-p", "-u"}, working: "modified.txt", foreignUser: true},
		{name: "force-nonstrict", archive: "loose.rcs", args: []string{"-f"}, working: "modified.txt"},
		{name: "state", archive: "state.rcs", args: []string{"-sRel"}},
		{name: "timestamp-new", archive: "state.rcs", args: []string{"-M"}},
		{name: "timestamp-selected", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-M1.1"}},
		{name: "timestamp-symbol", archive: "branch.rcs", args: []string{"-MSIDE"}},
		{name: "timestamp-working", archive: "state.rcs", working: "expanded.txt", args: []string{"-f", "-M$"}},
		{name: "timestamp-zone", archive: "state.rcs", args: []string{"-M1.2", "-z+0230"}},
		{name: "timestamp-print", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-p", "-M1.1"}},
		{name: "timestamp-lock", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-l", "-M1.1"}},
		{name: "timestamp-unlock", archive: "locked.rcs", working: "modified.txt", args: []string{"-f", "-u", "-M1.1"}},
		{name: "timestamp-protected", archive: "state.rcs", working: "modified.txt", args: []string{"-M1.1"}},
		{name: "timestamp-invalid", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-MMISSING"}},
		{name: "timestamp-rejected-state", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-M1.1", "-sExp"}},
		{name: "timestamp-absent-error", archive: "state.rcs", args: []string{"-MMISSING"}},
		{name: "archive-time-lock", archive: "state.rcs", args: []string{"-T", "-l1.1"}},
		{name: "archive-time-unpreserved", archive: "state.rcs", args: []string{"-l1.1"}},
		{name: "archive-time-unlock", archive: "locked.rcs", working: "modified.txt", args: []string{"-f", "-T", "-u1.1"}},
		{name: "archive-time-print", archive: "state.rcs", working: "modified.txt", args: []string{"-T", "-p", "-l1.1"}},
		{name: "archive-time-with-working-time", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-T", "-M1.1", "-l"}},
		{name: "archive-time-invalid", archive: "state.rcs", working: "modified.txt", args: []string{"-f", "-T", "-rMISSING"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive, working := filepath.Join(dir, "input.txt,v"), filepath.Join(dir, "input.txt")
			input := tc.archive
			if input == "" {
				input = "strict.rcs"
			}
			if err := os.WriteFile(archive, fixture(t, input), 0600); err != nil {
				t.Fatal(err)
			}
			archiveStamp := time.Unix(1700000000, 123456700)
			if _, ok := parts[tc.name+".archive-mtime"]; ok {
				if err := os.Chtimes(archive, archiveStamp, archiveStamp); err != nil {
					t.Fatal(err)
				}
			}
			if tc.working != "" {
				if err := os.WriteFile(working, fixture(t, tc.working), 0600); err != nil {
					t.Fatal(err)
				}
				stamp := time.Unix(1700000000, 0)
				if err := os.Chtimes(working, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			user := "tester"
			if tc.foreignUser {
				user = "other"
			}
			args := append([]string{"co", "-q", "-w", user}, tc.args...)
			command := exec.Command(binary, append(args, "input.txt")...)
			command.Dir = dir
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			status := 0
			if err := command.Run(); err != nil {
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
			if want := fixture(t, tc.name+".stdout.base64"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			gotArchive, err := os.ReadFile(archive)
			if want := fixture(t, tc.name+".archive.base64"); err != nil || !bytes.Equal(gotArchive, want) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, want)
			}
			if stamp, ok := parts[tc.name+".archive-mtime"]; ok {
				info, err := os.Stat(archive)
				if err != nil {
					t.Fatal(err)
				}
				if want := strings.TrimSpace(string(stamp)); want == "updated" {
					if info.ModTime().Equal(archiveStamp) {
						t.Error("archive mtime still equals its original timestamp")
					}
				} else if got := strconv.FormatInt(info.ModTime().UnixNano(), 10); got != want {
					t.Errorf("archive mtime (ns) = %s, want %s", got, want)
				}
			}
			wantMode := strings.TrimSpace(string(fixture(t, tc.name+".mode")))
			info, err := os.Stat(working)
			if wantMode == "missing" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file unexpectedly exists, stat error %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if writable := info.Mode().Perm()&0200 != 0; writable != (wantMode == "writable") {
				t.Errorf("working mode = %o, want %s", info.Mode().Perm(), wantMode)
			}
			if stamp, ok := parts[tc.name+".mtime"]; ok {
				want, err := strconv.ParseInt(strings.TrimSpace(string(stamp)), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				if got := info.ModTime(); !got.Equal(time.Unix(want, 0)) {
					t.Errorf("working mtime = %v, want %v", got.UTC(), time.Unix(want, 0).UTC())
				}
			}
			gotWorking, err := os.ReadFile(working)
			if want := fixture(t, tc.name+".working.base64"); err != nil || !bytes.Equal(gotWorking, want) {
				t.Errorf("working bytes = %q, %v, want %q", gotWorking, err, want)
			}
		})
	}
}
