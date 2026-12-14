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

//go:embed testdata/rcsclean.txtar
var cleanFixture []byte

func TestCleanCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(cleanFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		args           []string
		workingInput   string
		archiveInput   string
		remove, unlock bool
		wantOut        string
		user           string
	}{
		{name: "locked", args: []string{"clean", "input.txt"}},
		{name: "dry-run", args: []string{"clean", "-n", "-u", "input.txt"}, wantOut: "preview.txt"},
		{name: "modified", args: []string{"clean", "-u", "input.txt"}, workingInput: "modified.txt"},
		{name: "foreign lock", args: []string{"clean", "-u", "input.txt"}, user: "other"},
		{name: "unlock and remove", args: []string{"clean", "-u", "input.txt"}, remove: true, unlock: true, wantOut: "removed.txt"},
		{name: "unlock and remove selected revision", args: []string{"clean", "-q", "-u1.1", "input.txt"}, remove: true, unlock: true},
		{name: "older content differs from head", args: []string{"clean", "-q", "input.txt"}, workingInput: "older.txt", archiveInput: "two-revisions.rcs"},
		{name: "older content matches selected revision", args: []string{"clean", "-q", "-r1.1", "input.txt"}, workingInput: "older.txt", archiveInput: "two-revisions.rcs", remove: true},
		{name: "legacy locks clean keeps the file", args: []string{"locks", "clean", "input.txt"}, unlock: true},
		{name: "preserve-preview", args: []string{"clean", "-T", "-n", "-u1.1", "input.txt"}, wantOut: "preserve-preview.txt"},
		{name: "preserve-modified", args: []string{"clean", "-T", "-u1.1", "input.txt"}, workingInput: "modified.txt", wantOut: "preserve-modified.txt"},
		{name: "preserve-unlock", args: []string{"clean", "-T", "-u1.1", "input.txt"}, remove: true, unlock: true, wantOut: "preserve-unlock.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantWork := ar.MustBytes(t, "input.txt")
			if tc.workingInput != "" {
				wantWork = ar.MustBytes(t, tc.workingInput)
			}
			wantArchive := ar.MustBytes(t, "input.rcs")
			if tc.archiveInput != "" {
				wantArchive = ar.MustBytes(t, tc.archiveInput)
			}
			archiveFile := &fstest.MapFile{Data: wantArchive, Mode: 0o600}
			checkMtime := ar.Has(tc.name + ".mtime")
			if checkMtime {
				archiveFile.ModTime = time.Unix(1700000000, 123456700)
			}
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": archiveFile,
				"work/input.txt":   &fstest.MapFile{Data: wantWork, Mode: 0o600},
			})
			user := tc.user
			if user == "" {
				user = "tester"
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(tc.args, &cli.Runtime{
				FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr,
				Getenv: func(k string) string {
					if k == "USER" {
						return user
					}
					return ""
				},
			})
			var wantOut []byte
			if tc.wantOut != "" {
				wantOut = ar.MustBytes(t, tc.wantOut)
			}
			if status != 0 || !bytes.Equal(stdout.Bytes(), wantOut) {
				t.Fatalf("command status=%d output = %q, stderr=%q, want %q", status, stdout.String(), stderr.String(), wantOut)
			}
			got, err := mem.ReadFile("work/input.txt")
			if tc.remove {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file remains after clean: %v", err)
				}
			} else if err != nil || !bytes.Equal(got, wantWork) {
				t.Errorf("working file = %q, %v, want %q", got, err, wantWork)
			}
			if tc.unlock {
				wantArchive = ar.MustBytes(t, "expected.rcs")
			}
			got, err = mem.ReadFile("work/input.txt,v")
			if err != nil || !bytes.Equal(got, wantArchive) {
				t.Errorf("archive = %q, %v, want %q", got, err, wantArchive)
			}
			if checkMtime {
				info, err := mem.Stat("work/input.txt,v")
				if err != nil {
					t.Fatal(err)
				}
				if gotStamp, wantStamp := strconv.FormatInt(info.ModTime().UnixNano(), 10), strings.TrimSpace(ar.MustString(t, tc.name+".mtime")); gotStamp != wantStamp {
					t.Errorf("archive mtime (ns) = %s, want %s", gotStamp, wantStamp)
				}
			}
		})
	}
}
