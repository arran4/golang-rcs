package main

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-branch.txtar
var checkoutBranchFixture []byte

func TestCheckoutBranchAndState(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutBranchFixture)
	if err != nil {
		t.Fatal(err)
	}
	inputRCS := ar.MustBytes(t, "input.rcs")
	parsed, err := rcs.ParseFile(bytes.NewReader(inputRCS))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := parsed.Checkout("tester")
	if err != nil || raw.Content != ar.MustString(t, "trunk.txt") {
		t.Fatalf("library default checkout = %v, %v", raw, err)
	}

	parsed.Symbols = append(parsed.Symbols, &rcs.Symbol{Name: "CVS", Revision: "1.1.0.2"})
	tag, err := parsed.Checkout("tester", rcs.WithRevision("CVS"))
	if err != nil || tag.Content != ar.MustString(t, "symbol.txt") {
		t.Fatalf("CVS magic branch checkout = %v, %v", tag, err)
	}

	memPrint := cli.NewMemFS(fstest.MapFS{
		"work/branch.txt,v": &fstest.MapFile{Data: inputRCS, Mode: 0o600},
	})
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
			var stdout, stderr bytes.Buffer
			code := generatedRunWithRuntime(append(args, "branch.txt,v"), &cli.Runtime{FS: memPrint, Dir: "work", Stdout: &stdout, Stderr: &stderr})
			want := ar.MustBytes(t, tc.name+".txt")
			if code != 0 || !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("checkout status=%d, stdout = %q, stderr = %q, want %q", code, stdout.String(), stderr.String(), want)
			}
		})
	}
	var outErr bytes.Buffer
	if code := generatedRunWithRuntime([]string{"co", "-p", "-sMissing", "branch.txt,v"}, &cli.Runtime{FS: memPrint, Dir: "work", Stdout: &outErr, Stderr: &outErr}); code == 0 || !strings.Contains(outErr.String(), "no revision with state") {
		t.Errorf("missing state status=%d, output = %q", code, outErr.String())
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
			files := fstest.MapFS{
				"work/branch.txt,v": &fstest.MapFile{Data: inputRCS, Mode: 0o600},
			}
			if tc.modified {
				files["work/branch.txt"] = &fstest.MapFile{Data: ar.MustBytes(t, "modified.txt"), Mode: 0o600}
			}
			mem := cli.NewMemFS(files)
			args := append([]string{"co", "-q"}, tc.args...)
			var out bytes.Buffer
			if code := generatedRunWithRuntime(append(args, "branch.txt"), &cli.Runtime{FS: mem, Dir: "work", Stdout: &out, Stderr: &out}); code != 0 || out.Len() != 0 {
				t.Fatalf("checkout status=%d, output = %q", code, out.String())
			}
			wantArchive := tc.archive
			if wantArchive == "" {
				wantArchive = "input.rcs"
			}
			for path, member := range map[string]string{"work/branch.txt": tc.content, "work/branch.txt,v": wantArchive} {
				want := ar.MustBytes(t, member)
				got, err := mem.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s = %q, %v, want %q", path, got, err, want)
				}
			}
			info, err := mem.Stat("work/branch.txt")
			if err != nil {
				t.Fatal(err)
			}
			if (info.Mode().Perm()&0200 != 0) != tc.writable {
				t.Errorf("working mode = %v, want owner-writable = %v", info.Mode().Perm(), tc.writable)
			}
		})
	}
}
