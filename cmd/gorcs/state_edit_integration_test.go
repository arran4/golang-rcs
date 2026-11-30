package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/state-edit.txtar
var stateEditFixture []byte

func TestStateEditCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(stateEditFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name+".base64"]
		if !ok {
			t.Fatalf("missing fixture member %s", name)
		}
		value, err := base64.StdEncoding.DecodeString(string(data))
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		return value
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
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
			dir := t.TempDir()
			archive := filepath.Join(dir, "input.txt,v")
			working := filepath.Join(dir, "input.txt")
			before, want := fixture(t, tc.before+".rcs"), fixture(t, tc.after+".rcs")
			if tc.legacyLayout {
				before, want = legacyStateArchive(before), legacyStateArchive(want)
			}
			workBytes := fixture(t, "modified.txt")
			for path, content := range map[string][]byte{archive: before, working: workBytes} {
				if err := os.WriteFile(path, content, 0600); err != nil {
					t.Fatal(err)
				}
			}
			oldTime := time.Unix(946684800, 0)
			if err := os.Chtimes(archive, oldTime, oldTime); err != nil {
				t.Fatal(err)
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
			command := exec.Command(binary, append(args, file)...)
			command.Dir = dir
			out, err := command.CombinedOutput()
			if tc.errorText == "" && (err != nil || len(out) != 0) ||
				tc.errorText != "" && (err == nil || !strings.Contains(string(out), tc.errorText)) {
				t.Fatalf("alter: %v, output = %q, want error %q", err, out, tc.errorText)
			}
			after, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), string(after)); diff != "" {
				t.Errorf("archive (-want +got):\n%s", diff)
			}
			if tc.noWrite {
				info, err := os.Stat(archive)
				if err != nil || !info.ModTime().Equal(oldTime) {
					t.Errorf("archive was rewritten, stat error = %v", err)
				}
			}
			afterWork, err := os.ReadFile(working)
			if err != nil || !bytes.Equal(workBytes, afterWork) {
				t.Errorf("working file was modified: %v", err)
			}
			if tc.wantState != "" {
				args := []string{"state", "get"}
				if tc.revision != "" {
					args = append(args, "-rev", tc.revision)
				}
				command := exec.Command(binary, append(args, file)...)
				command.Dir = dir
				out, err := command.CombinedOutput()
				if err != nil || string(out) != tc.wantState+"\n" {
					t.Errorf("get: %v, output = %q, want %q", err, out, tc.wantState)
				}
			}
		})
	}
	t.Run("legacy byte state", func(t *testing.T) {
		before, want := fixture(t, "input.rcs"), fixture(t, "legacy-byte.rcs")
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
