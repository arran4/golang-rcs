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

	"golang.org/x/tools/txtar"
)

//go:embed testdata/symbol-edit.txtar
var symbolFixture []byte

func TestSymbolsCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(symbolFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			var err error
			data, err = base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if log, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
	}
	for _, tc := range []struct {
		name, want, bad, input, working          string
		args                                     []string
		spaced, rcsDir, noSuffix, missingWorking bool
	}{
		{name: "add", args: []string{"set", "--name", "RELEASE", "-r", "1.1"}, want: "add.symbols"},
		{name: "replace in place from symbolic prefix", args: []string{"set", "--name", "ALT", "--revision", "SIDE.2", "--replace"}, want: "replace.symbols"},
		{name: "remove", args: []string{"remove", "--name", "SIDE"}, want: "remove.symbols"},
		{name: "default branch tip", args: []string{"set", "--name", "TIP"}, want: "default.symbols"},
		{name: "default trunk tip", args: []string{"set", "--name", "TIP"}, input: "trunk.rcs", want: "trunk.symbols"},
		{name: "named branch tip", args: []string{"set", "--name", "TIP", "-rSIDE."}, want: "default.symbols"},
		{name: "relative revision", args: []string{"set", "--name", "REL", "-r.1"}, want: "relative.symbols"},
		{name: "magic branch", args: []string{"set", "--name", "MAGIC", "-r1.1.0.2"}, want: "magic.symbols"},
		{name: "future revision", args: []string{"set", "--name", "FUTURE", "-r9.9"}, want: "future.symbols"},
		{name: "preserve an inline CRLF header", args: []string{"set", "--name", "ALT", "-rSIDE.2", "--replace"}, want: "replace.symbols", spaced: true},
		{name: "identical assignment", args: []string{"set", "--name", "ALT", "-r1.2"}},
		{name: "missing name removal", args: []string{"remove", "--name", "MISSING"}},
		{name: "reject reassignment", args: []string{"set", "--name", "ALT", "-r1.1"}, bad: "already bound"},
		{name: "reject malformed symbol", args: []string{"set", "--name", "BAD.NAME", "-r1.1"}, bad: "invalid symbol name"},
		{name: "reject undefined target", args: []string{"set", "--name", "RELEASE", "-rUNDEFINED"}, bad: "unknown symbol"},
		{name: "reject nonexistent branch tip", args: []string{"set", "--name", "RELEASE", "-r1.1.8."}, bad: "no latest revision"},
		{name: "reject a trailing dot on an explicit revision", args: []string{"set", "--name", "RELEASE", "-r1.2."}, bad: "invalid branch tip selector"},
		{name: "reject nonexistent default branch", args: []string{"set", "--name", "TIP"}, input: "dangling.rcs", bad: "no latest revision"},
		{name: "working Revision", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "revision", want: "revision.symbols"},
		{name: "working Revision in binary CRLF file", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "revision-binary", want: "revision-binary.symbols", spaced: true},
		{name: "working Id on a branch without final LF", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "id", want: "id.symbols"},
		{name: "last expanded keyword wins", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "header", want: "header.symbols"},
		{name: "working revision can refer to a future number", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "future-keyword", want: "future-keyword.symbols"},
		{name: "working revision can replace a name", args: []string{"set", "--name", "ALT", "--replace", "-r", "$"}, working: "replace-keyword", want: "replace-keyword.symbols"},
		{name: "working revision among other expanded keywords", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "metadata", want: "metadata.symbols"},
		{name: "working revision for an archive under RCS", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "revision", want: "rcsdir.symbols", rcsDir: true},
		{name: "working revision for an archive without suffix under RCS", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "revision", want: "rcsdir.symbols", rcsDir: true, noSuffix: true},
		{name: "reject missing working file", args: []string{"set", "--name", "WORK", "-r", "$"}, missingWorking: true, bad: "read working file"},
		{name: "reject unexpanded keyword", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "unexpanded", bad: "working file lacks revision number"},
		{name: "ignore compact non-expansion", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "no-colon-space", bad: "working file lacks revision number"},
		{name: "reject branch number in working keyword", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "branch-keyword", bad: "invalid revision number"},
		{name: "reject truncated Id", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "truncated-id", bad: "malformed Id keyword"},
		{name: "reject unterminated Revision", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "unterminated", bad: "malformed Revision keyword"},
		{name: "reject malformed State", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "malformed-state", bad: "malformed State keyword"},
		{name: "empty working keyword leaves archive and working file intact", args: []string{"set", "--name", "WORK", "-r", "$"}, working: "empty-keyword"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input := tc.input
			if input == "" {
				input = "input.rcs"
			}
			original := fixture(t, input)
			wantArchive := original
			if tc.want != "" {
				before, rest, _ := bytes.Cut(original, []byte("symbols\n"))
				_, after, _ := bytes.Cut(rest, []byte("\nlocks"))
				wantArchive = bytes.Join([][]byte{before, fixture(t, tc.want), []byte("locks"), after}, nil)
			}
			if tc.spaced {
				original = inlineSymbolFixture(original)
				wantArchive = inlineSymbolFixture(wantArchive)
			}
			archive := "input.txt,v"
			if tc.noSuffix {
				archive = "input.txt"
			}
			if tc.rcsDir {
				archive = filepath.Join("RCS", archive)
				if err := os.Mkdir(filepath.Join(dir, "RCS"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, archive), original, 0600); err != nil {
				t.Fatal(err)
			}
			wants := map[string][]byte{archive: wantArchive}
			workPath := filepath.Join(dir, "input.txt")
			if !tc.missingWorking {
				working := "working.txt"
				if tc.working != "" {
					working = tc.working + ".work.base64"
				}
				wantWorking := fixture(t, working)
				if err := os.WriteFile(workPath, wantWorking, 0600); err != nil {
					t.Fatal(err)
				}
				wants["input.txt"] = wantWorking
			}
			args := append([]string{"symbols"}, tc.args...)
			cmd := exec.Command(binary, append(args, archive)...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if tc.bad == "" && err != nil || tc.bad != "" && (err == nil || !strings.Contains(string(out), tc.bad)) {
				t.Fatalf("command error = %v, output = %q, want error text %q", err, out, tc.bad)
			}
			for name, want := range wants {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("read %s = %q, %v, want %q", name, got, err, want)
				}
			}
			if tc.missingWorking {
				if _, err := os.Stat(workPath); !os.IsNotExist(err) {
					t.Errorf("working path unexpectedly exists: %v", err)
				}
			}
		})
	}
}

func inlineSymbolFixture(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("symbols\n\t"), []byte("symbols   "), 1)
	archive = bytes.Replace(archive, []byte("\n\tSIDE:"), []byte("   SIDE:"), 1)
	archive = bytes.Replace(archive, []byte("\n\tALT:"), []byte("  ALT:"), 1)
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
