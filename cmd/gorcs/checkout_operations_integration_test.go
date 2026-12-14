package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-operations.txtar
var checkoutOperationsFixture []byte

func TestCheckoutOperations(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutOperationsFixture)
	if err != nil {
		t.Fatal(err)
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
		{name: "binary", archive: "binary.rcs", args: []string{"-kb"}},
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
			input := tc.archive
			if input == "" {
				input = "strict.rcs"
			}
			archiveStamp := time.Unix(1700000000, 123456700)
			files := fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: ar.MustBytes(t, input), Mode: 0o600},
			}
			if ar.Has(tc.name + ".archive-mtime") {
				files["work/input.txt,v"].ModTime = archiveStamp
			}
			if tc.working != "" {
				files["work/input.txt"] = &fstest.MapFile{
					Data:    ar.MustBytes(t, tc.working),
					Mode:    0o600,
					ModTime: time.Unix(1700000000, 0),
				}
			}
			mem := cli.NewMemFS(files)
			user := "tester"
			if tc.foreignUser {
				user = "other"
			}
			args := append([]string{"co", "-q", "-w", user}, tc.args...)
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(append(args, "input.txt"), &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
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
			gotArchive, err := mem.ReadFile("work/input.txt,v")
			if want := ar.MustBytes(t, tc.name+".archive"); err != nil || !bytes.Equal(gotArchive, want) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, want)
			}
			if ar.Has(tc.name + ".archive-mtime") {
				info, err := mem.Stat("work/input.txt,v")
				if err != nil {
					t.Fatal(err)
				}
				if want := strings.TrimSpace(ar.MustString(t, tc.name+".archive-mtime")); want == "updated" {
					if info.ModTime().Equal(archiveStamp) {
						t.Error("archive mtime still equals its original timestamp")
					}
				} else if got := strconv.FormatInt(info.ModTime().UnixNano(), 10); got != want {
					t.Errorf("archive mtime (ns) = %s, want %s", got, want)
				}
			}
			wantMode := strings.TrimSpace(ar.MustString(t, tc.name+".mode"))
			info, err := mem.Stat("work/input.txt")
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
			if ar.Has(tc.name + ".mtime") {
				want, err := strconv.ParseInt(strings.TrimSpace(ar.MustString(t, tc.name+".mtime")), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				if got := info.ModTime(); !got.Equal(time.Unix(want, 0)) {
					t.Errorf("working mtime = %v, want %v", got.UTC(), time.Unix(want, 0).UTC())
				}
			}
			gotWorking, err := mem.ReadFile("work/input.txt")
			if want := ar.MustBytes(t, tc.name+".working"); err != nil || !bytes.Equal(gotWorking, want) {
				t.Errorf("working bytes = %q, %v, want %q", gotWorking, err, want)
			}
		})
	}
}
