package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/clean-quiet-revision.txtar
var cleanQuietRevisionFixture []byte

func TestCleanQuietRevision(t *testing.T) {
	ar, err := txtarfixture.Parse(cleanQuietRevisionFixture)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, input, filename string, args []string, status int, stdout []byte, remains bool) {
		t.Helper()
		archive := ar.MustBytes(t, "input.rcs")
		original := ar.MustBytes(t, input+".txt")
		mem := cli.NewMemFS(fstest.MapFS{
			"work/" + filename + ",v": &fstest.MapFile{Data: archive, Mode: 0o600},
			"work/" + filename:        &fstest.MapFile{Data: original, Mode: 0o600},
		})
		var gotStdout, stderr bytes.Buffer
		code := generatedRunWithRuntime(
			append(append([]string{"clean"}, args...), filename),
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &gotStdout, Stderr: &stderr},
		)
		if code != status {
			t.Errorf("exit = %d, want %d, stderr = %q", code, status, stderr.String())
		}
		if !bytes.Equal(gotStdout.Bytes(), stdout) {
			t.Errorf("stdout = %q, want %q", gotStdout.String(), stdout)
		}
		if saved, err := mem.ReadFile("work/" + filename + ",v"); err != nil || !bytes.Equal(saved, archive) {
			t.Errorf("archive changed, read error = %v", err)
		}
		working, err := mem.ReadFile("work/" + filename)
		if remains {
			if err != nil || !bytes.Equal(working, original) {
				t.Errorf("working file = %q, %v, want %q", working, err, original)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected removal, read error = %v", err)
		}
	}
	for _, tc := range []struct {
		name  string
		input string
		args  []string
	}{
		{"numeric", "old", []string{"-q1.1"}},
		{"symbolic", "old", []string{"-qREL"}},
		{"ambiguous-symbol", "old", []string{"--quiet-revision=n"}},
		{"symbol-starting-with-r", "old", []string{"--quiet-revision=release"}},
		{"bare-old", "old", []string{"-q"}},
		{"bare-head", "head", []string{"-q"}},
		{"noisy-head", "head", nil},
		{"quiet-unlock-group", "head", []string{"-quiet-revision"}},
		{"dry-run", "old", []string{"-q1.1", "-n"}},
		{"edited", "edited", []string{"-q1.1"}},
		{"unknown", "old", []string{"-qMISSING"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			exists := string(bytes.TrimSpace(ar.MustBytes(t, tc.name+".exists")))
			if exists != "yes" && exists != "no" {
				t.Fatalf("invalid native working file status %q", exists)
			}
			check(t, tc.input, "input.txt", tc.args, status, ar.OptionalBytes(tc.name+".stdout"), exists == "yes")
		})
	}
	for _, tc := range []struct {
		name    string
		input   string
		args    []string
		status  int
		noisy   bool
		remains bool
	}{
		{name: "short-preview-group", input: "head", args: []string{"-qn"}, remains: true},
		{name: "short-mode-group", input: "head", args: []string{"-qko"}},
		{name: "long-false", input: "head", args: []string{"--quiet=false"}, noisy: true},
		{name: "short-false", input: "head", args: []string{"-q=false"}, noisy: true},
		{name: "legacy-false", input: "head", args: []string{"-quiet=false"}, noisy: true},
		{name: "false-after-selection", input: "old", args: []string{"-q1.1", "--quiet=false"}, noisy: true},
		{name: "selection-after-false", input: "old", args: []string{"--quiet=false", "--quiet-revision=n"}},
		{name: "invalid-boolean", input: "head", args: []string{"--quiet=REL"}, status: 1, remains: true},
		{name: "empty-selector", input: "head", args: []string{"--quiet-revision="}, status: 1, remains: true},
		{name: "conflicting-selectors", input: "old", args: []string{"-qREL", "-r1.2"}, status: 1, remains: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout []byte
			if tc.noisy {
				stdout = ar.OptionalBytes("noisy-head.stdout")
			}
			check(t, tc.input, "input.txt", tc.args, tc.status, stdout, tc.remains)
		})
	}
	t.Run("literal-working-path", func(t *testing.T) {
		check(t, "head", "-q1.1", []string{"--"}, 0, []byte("rm -f -q1.1\n"), false)
	})
}
