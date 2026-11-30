package main

import (
	"bytes"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-branch.txtar
var checkoutBranchFixture []byte

func TestCheckoutBranchAndState(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, f := range txtar.Parse(checkoutBranchFixture).Files {
		fixture[f.Name] = f.Data
	}
	archive := filepath.Join(t.TempDir(), "branch.txt,v")
	if err := os.WriteFile(archive, fixture["input.rcs"], 0600); err != nil {
		t.Fatal(err)
	}
	parsed, err := rcs.ParseFile(bytes.NewReader(fixture["input.rcs"]))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := parsed.Checkout("tester")
	if err != nil || raw.Content != string(fixture["trunk.txt"]) {
		t.Fatalf("library default checkout = %v, %v", raw, err)
	}

	parsed.Symbols = append(parsed.Symbols, &rcs.Symbol{Name: "CVS", Revision: "1.1.0.2"})
	tag, err := parsed.Checkout("tester", rcs.WithRevision("CVS"))
	if err != nil || tag.Content != string(fixture["symbol.txt"]) {
		t.Fatalf("CVS magic branch checkout = %v, %v", tag, err)
	}

	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default", []string{"-p"}},
		{"trunk", []string{"-p1.2"}},
		{"symbol", []string{"-pBR"}},
		{"state", []string{"-p", "-sRel"}},
		{"date", []string{"-p", "-d2026-01-04T23:59:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"co", "-q"}, tc.args...)
			out, err := exec.Command(binary, append(args, archive)...).CombinedOutput()
			want := fixture[tc.name+".txt"]
			if err != nil || !bytes.Equal(out, want) {
				t.Errorf("checkout = %q, %v, want %q", out, err, want)
			}
		})
	}
	out, err := exec.Command(binary, "co", "-p", "-sMissing", archive).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "no revision with state") {
		t.Errorf("missing state output = %q, %v", out, err)
	}

	for _, tc := range []struct {
		name, content, archive string
		args                   []string
		modified, writable     bool
	}{
		{name: "install an exact branch revision", content: "branch-revision.txt", args: []string{"-r1.1.2.1"}},
		{name: "force an attached branch revision", content: "branch-revision.txt", args: []string{"-f1.1.2.1"}, modified: true},
		{name: "force an attached symbolic revision", content: "trunk.txt", args: []string{"-fTAG"}, modified: true},
		{name: "force and lock the default branch tip", content: "locked.txt", archive: "locked.rcs", args: []string{"-f", "-l", "-wtester"}, modified: true, writable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			working := filepath.Join(dir, "branch.txt")
			archive := working + ",v"
			if err := os.WriteFile(archive, fixture["input.rcs"], 0600); err != nil {
				t.Fatal(err)
			}
			if tc.modified {
				if err := os.WriteFile(working, fixture["modified.txt"], 0600); err != nil {
					t.Fatal(err)
				}
			}
			args := append([]string{"co", "-q"}, tc.args...)
			command := exec.Command(binary, append(args, "branch.txt")...)
			command.Dir = dir
			if out, err := command.CombinedOutput(); err != nil || len(out) != 0 {
				t.Fatalf("checkout: %v, output = %q", err, out)
			}
			wantArchive := tc.archive
			if wantArchive == "" {
				wantArchive = "input.rcs"
			}
			for path, member := range map[string]string{working: tc.content, archive: wantArchive} {
				want, ok := fixture[member]
				if !ok {
					t.Fatalf("missing fixture member %s", member)
				}
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s = %q, %v, want %q", filepath.Base(path), got, err, want)
				}
			}
			info, err := os.Stat(working)
			if err != nil {
				t.Fatal(err)
			}
			if (info.Mode().Perm()&0200 != 0) != tc.writable {
				t.Errorf("working mode = %v, want owner-writable = %v", info.Mode().Perm(), tc.writable)
			}
		})
	}
}
