package main

import (
	"bytes"
	_ "embed"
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
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if log, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		want   string
		bad    string
		input  string
		spaced bool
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
			wantWorking := fixture(t, "working.txt")
			for name, data := range map[string][]byte{"input.txt,v": original, "input.txt": wantWorking} {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			args := append([]string{"symbols"}, tc.args...)
			cmd := exec.Command(binary, append(args, "input.txt,v")...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if tc.bad == "" && err != nil || tc.bad != "" && (err == nil || !strings.Contains(string(out), tc.bad)) {
				t.Fatalf("command error = %v, output = %q, want error text %q", err, out, tc.bad)
			}
			for name, want := range map[string][]byte{"input.txt,v": wantArchive, "input.txt": wantWorking} {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("read %s = %q, %v, want %q", name, got, err, want)
				}
			}
		})
	}
}

func inlineSymbolFixture(archive []byte) []byte {
	archive = bytes.Replace(archive, []byte("symbols\n\tSIDE:"), []byte("symbols   SIDE:"), 1)
	archive = bytes.Replace(archive, []byte("\n\tALT:"), []byte("  ALT:"), 1)
	return bytes.ReplaceAll(archive, []byte("\n"), []byte("\r\n"))
}
