package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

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
		modified      bool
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
		{name: "deny-edited-lock", args: []string{"-l"}, modified: true},
		{name: "unlock-forced", archive: "locked.rcs", args: []string{"-f", "-u"}, modified: true},
		{name: "deny-foreign-unlock", archive: "locked.rcs", args: []string{"-f", "-u"}, modified: true, foreignUser: true},
		{name: "deny-foreign-print-unlock", archive: "locked.rcs", args: []string{"-p", "-u"}, modified: true, foreignUser: true},
		{name: "force-nonstrict", archive: "loose.rcs", args: []string{"-f"}, modified: true},
		{name: "state", archive: "state.rcs", args: []string{"-sRel"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.archive
			if input == "" {
				input = "strict.rcs"
			}
			files := fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: ar.MustBytes(t, input), Mode: 0o600},
			}
			if tc.modified {
				files["work/input.txt"] = &fstest.MapFile{Data: ar.MustBytes(t, "modified.txt"), Mode: 0o600}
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
			gotWorking, err := mem.ReadFile("work/input.txt")
			if want := ar.MustBytes(t, tc.name+".working"); err != nil || !bytes.Equal(gotWorking, want) {
				t.Errorf("working bytes = %q, %v, want %q", gotWorking, err, want)
			}
		})
	}
}
