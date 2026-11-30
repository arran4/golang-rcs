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
}
