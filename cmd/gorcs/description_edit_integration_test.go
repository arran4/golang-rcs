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

//go:embed testdata/description-edit.txtar
var descriptionFixture []byte

func TestDescriptionSetCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(descriptionFixture).Files {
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
				t.Fatal(err)
			}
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
		err    string
		spaced bool
	}{
		{name: "inline", args: []string{"--text", "  New @ description  "}, want: "inline.rcs"},
		{name: "from file with CRLF", args: []string{"--from", "description.txt"}, want: "from.rcs.base64"},
		{name: "clear", args: []string{"--text="}, want: "cleared.rcs"},
		{name: "preserve archive spacing", args: []string{"--text", "New @ description"}, want: "inline.rcs", spaced: true},
		{name: "missing file", args: []string{"--from", "missing.txt"}, want: "input.rcs", err: "read description"},
		{name: "both sources", args: []string{"--text=", "--from", "description.txt"}, want: "input.rcs", err: "provide either"},
		{name: "missing source", want: "input.rcs", err: "provide either"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "input.txt,v")
			working := filepath.Join(dir, "input.txt")
			original, wantArchive := fixture(t, "input.rcs"), fixture(t, tc.want)
			if tc.spaced {
				original = bytes.Replace(original, []byte("head\t"), []byte("head   "), 1)
				wantArchive = bytes.Replace(wantArchive, []byte("head\t"), []byte("head   "), 1)
			}
			wantWorking := fixture(t, "working.txt")
			if err := os.WriteFile(archive, original, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(working, wantWorking, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "description.txt"), fixture(t, "description.txt.base64"), 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"description", "set"}, tc.args...)
			cmd := exec.Command(binary, append(args, "input.txt,v")...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.Contains(string(out), tc.err)) {
				t.Fatalf("command error = %v, output = %q, want error text %q", err, out, tc.err)
			}
			for path, want := range map[string][]byte{archive: wantArchive, working: wantWorking} {
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("read %s = %q, %v, want %q", path, got, err, want)
				}
			}
		})
	}
}
