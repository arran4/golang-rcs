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

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/log-message-edit.txtar
var logMessageEditFixture []byte

func TestLogMessageEditCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(logMessageEditFixture).Files {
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
			dir := t.TempDir()
			archive := filepath.Join(dir, "input.txt,v")
			working := filepath.Join(dir, "input.txt")
			before, want := fixture(t, tc.before+".rcs"), fixture(t, tc.after+".rcs")
			var message []byte
			if tc.message != "" {
				message = fixture(t, tc.message+".message")
			}
			if tc.legacyLayout {
				before, want = legacyLogArchive(before), legacyLogArchive(want)
				message = bytes.ReplaceAll(message, []byte("\n"), []byte("\r\n"))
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
			command := exec.Command(binary, "log", "message", "change", "-rev", tc.revision, "-m", string(message), file)
			command.Dir = dir
			out, err := command.CombinedOutput()
			if tc.errorText == "" && (err != nil || len(out) != 0) ||
				tc.errorText != "" && (err == nil || !strings.Contains(string(out), tc.errorText)) {
				t.Fatalf("change: %v, output = %q, want error %q", err, out, tc.errorText)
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
		})
	}
}

func legacyLogArchive(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("head\t"), []byte("head \t "), 1)
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
