package main

import (
	"bytes"
	_ "embed"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/state-edit.txtar
var stateEditFixture []byte

func TestStateEditCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(stateEditFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, before, after, revision, state, wantState, errorText string
		workingArgument, legacyLayout, noWrite                     bool
	}{
		{name: "dotted branch state", before: "input", after: "branch-edited", revision: "1.1.2.1", state: "QA.1", wantState: "QA.1"},
		{name: "default revision is the head", before: "input", after: "implicit-head", state: "Ready-1", wantState: "Ready-1", workingArgument: true},
		{name: "default state resets the head", before: "input", after: "reset-head", wantState: "Exp"},
		{name: "noncanonical CRLF and state whitespace", before: "input", after: "branch-edited", revision: "1.1.2.1", state: "QA.1", wantState: "QA.1", legacyLayout: true},
		{name: "replace an empty legacy state", before: "empty-state", after: "branch-edited", revision: "1.1.2.1", state: "QA.1", wantState: "QA.1"},
		{name: "same state is a no-op", before: "input", after: "input", revision: "1.1.2.1", state: "Branch", wantState: "Branch", noWrite: true},
		{name: "invalid state", before: "input", after: "input", revision: "1.1.2.1", state: "bad state", noWrite: true, errorText: "invalid RCS state"},
		{name: "missing revision", before: "input", after: "input", revision: "9.9", state: "Rel", noWrite: true, errorText: "revision 9.9 not found"},
		{name: "malformed archive", before: "malformed", after: "malformed", state: "Rel", noWrite: true, errorText: "parsing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, want := ar.MustBytes(t, tc.before+".rcs"), ar.MustBytes(t, tc.after+".rcs")
			if tc.legacyLayout {
				before, want = legacyStateArchive(before), legacyStateArchive(want)
			}
			workBytes := ar.MustBytes(t, "modified.txt")
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: before, Mode: 0o600},
				"work/input.txt":   &fstest.MapFile{Data: workBytes, Mode: 0o600},
			})
			if tc.noWrite {
				mem.FailRename = errors.New("unexpected write")
			}
			file := "input.txt,v"
			if tc.workingArgument {
				file = "input.txt"
			}
			args := []string{"state", "alter"}
			if tc.state != "" {
				args = append(args, "-state", tc.state)
			}
			if tc.revision != "" {
				args = append(args, "-rev", tc.revision)
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(append(args, file), &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
			out := stdout.String() + stderr.String()
			if tc.errorText == "" && (status != 0 || len(out) != 0) ||
				tc.errorText != "" && (status == 0 || !strings.Contains(out, tc.errorText)) {
				t.Fatalf("alter status=%d, output = %q, want error %q", status, out, tc.errorText)
			}
			after, err := mem.ReadFile("work/input.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(after)); diff != "" {
				t.Errorf("archive (-want +got):\n%s", diff)
			}
			afterWork, err := mem.ReadFile("work/input.txt")
			if err != nil || !bytes.Equal(workBytes, afterWork) {
				t.Errorf("working file was modified: %v", err)
			}
			if tc.wantState != "" {
				args := []string{"state", "get"}
				if tc.revision != "" {
					args = append(args, "-rev", tc.revision)
				}
				stdout.Reset()
				stderr.Reset()
				status := generatedRunWithRuntime(append(args, file), &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
				if status != 0 || stdout.String() != tc.wantState+"\n" {
					t.Errorf("get status=%d, stdout=%q stderr=%q, want %q", status, stdout.String(), stderr.String(), tc.wantState)
				}
			}
		})
	}
	t.Run("legacy byte state", func(t *testing.T) {
		before, want := ar.MustBytes(t, "input.rcs"), ar.MustBytes(t, "legacy-byte.rcs")
		state := "Rel\xe9"
		got, err := rcs.EditState(before, "1.1.2.1", state)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(string(want), string(got)); diff != "" {
			t.Errorf("archive (-want +got):\n%s", diff)
		}
		parsed, err := rcs.ParseFile(bytes.NewReader(got))
		if err != nil {
			t.Fatal(err)
		}
		value, err := parsed.GetState("1.1.2.1")
		if err != nil || value != state {
			t.Errorf("state = %q, %v, want %q", value, err, state)
		}
	})
}

func legacyStateArchive(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("head\t"), []byte("head \t "), 1)
	archive = bytes.ReplaceAll(archive, []byte(";\tstate "), []byte(";\t state  "))
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
