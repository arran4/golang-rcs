package main

import (
	"bytes"
	_ "embed"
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

//go:embed testdata/rcsclean.txtar
var cleanFixture []byte

func TestCleanCommand(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, entry := range txtar.Parse(cleanFixture).Files {
		fixture[entry.Name] = entry.Data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if log, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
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
			dir := t.TempDir()
			archive, working := filepath.Join(dir, "input.txt,v"), filepath.Join(dir, "input.txt")
			wantWork := fixture["input.txt"]
			if tc.workingInput != "" {
				wantWork = fixture[tc.workingInput]
			}
			wantArchive := fixture["input.rcs"]
			if tc.archiveInput != "" {
				wantArchive = fixture[tc.archiveInput]
			}
			if err := os.WriteFile(archive, wantArchive, 0600); err != nil {
				t.Fatal(err)
			}
			stamp, checkMtime := fixture[tc.name+".mtime"]
			if checkMtime {
				initial := time.Unix(1700000000, 123456700)
				if err := os.Chtimes(archive, initial, initial); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(working, wantWork, 0600); err != nil {
				t.Fatal(err)
			}
			user := tc.user
			if user == "" {
				user = "tester"
			}
			command := exec.Command(binary, tc.args...)
			command.Dir = dir
			command.Env = append(os.Environ(), "USER="+user)
			out, err := command.CombinedOutput()
			if err != nil || !bytes.Equal(out, fixture[tc.wantOut]) {
				t.Fatalf("command output = %q, %v, want %q", out, err, fixture[tc.wantOut])
			}
			got, err := os.ReadFile(working)
			if tc.remove {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file remains after clean: %v", err)
				}
			} else if err != nil || !bytes.Equal(got, wantWork) {
				t.Errorf("working file = %q, %v, want %q", got, err, wantWork)
			}
			if tc.unlock {
				wantArchive = fixture["expected.rcs"]
			}
			got, err = os.ReadFile(archive)
			if err != nil || !bytes.Equal(got, wantArchive) {
				t.Errorf("archive = %q, %v, want %q", got, err, wantArchive)
			}
			if checkMtime {
				info, err := os.Stat(archive)
				if err != nil {
					t.Fatal(err)
				}
				if got, want := strconv.FormatInt(info.ModTime().UnixNano(), 10), strings.TrimSpace(string(stamp)); got != want {
					t.Errorf("archive mtime (ns) = %s, want %s", got, want)
				}
			}
		})
	}
}
