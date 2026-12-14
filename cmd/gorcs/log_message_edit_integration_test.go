package main

import (
	"bytes"
	_ "embed"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/log-message-edit.txtar
var logMessageEditFixture []byte

func TestLogMessageEditCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(logMessageEditFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, before, after, revision, message, errorText string
		workingArgument, legacyLayout, noWrite            bool
	}{
		{name: "branch", before: "input", after: "branch-edited", revision: "1.1.2.1", message: "branch"},
		{name: "head from working path", before: "input", after: "head-edited", revision: "1.2", message: "head", workingArgument: true},
		{name: "binary revision", before: "binary", after: "binary-edited", revision: "1.1", message: "head"},
		{name: "noncanonical CRLF archive", before: "input", after: "branch-edited", revision: "1.1.2.1", message: "branch", legacyLayout: true},
		{name: "verbatim", before: "input", after: "raw-edited", revision: "1.1.2.1", message: "raw"},
		{name: "empty message", before: "input", after: "cleared", revision: "1.1.2.1"},
		{name: "add a missing log field", before: "missing-log", after: "branch-edited", revision: "1.1.2.1", message: "branch"},
		{name: "same message is a no-op", before: "branch-edited", after: "branch-edited", revision: "1.1.2.1", message: "branch", noWrite: true},
		{name: "missing revision", before: "input", after: "input", revision: "9.9", message: "head", noWrite: true, errorText: "revision 9.9 not found"},
		{name: "malformed archive", before: "malformed", after: "malformed", revision: "1.2", message: "head", noWrite: true, errorText: "parsing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, want := ar.MustBytes(t, tc.before+".rcs"), ar.MustBytes(t, tc.after+".rcs")
			var message []byte
			if tc.message != "" {
				message = ar.MustBytes(t, tc.message+".message")
			}
			if tc.legacyLayout {
				before, want = legacyLogArchive(before), legacyLogArchive(want)
				message = bytes.ReplaceAll(message, []byte("\n"), []byte("\r\n"))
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
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				[]string{"log", "message", "change", "-rev", tc.revision, "-m", string(message), file},
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			out := stdout.String() + stderr.String()
			if tc.errorText == "" && (status != 0 || len(out) != 0) ||
				tc.errorText != "" && (status == 0 || !strings.Contains(out, tc.errorText)) {
				t.Fatalf("change status=%d, output = %q, want error %q", status, out, tc.errorText)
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
		})
	}
}

func legacyLogArchive(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("head\t"), []byte("head \t "), 1)
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
