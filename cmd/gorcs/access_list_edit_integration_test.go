package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/access-edit.txtar
var accessEditFixture []byte

func TestAccessListEdits(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, part := range txtar.Parse(accessEditFixture).Files {
		fixture[part.Name] = part.Data
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "archive,v")
	source := filepath.Join(dir, "source,v")
	for _, tc := range []struct {
		name   string
		args   []string
		before string
		after  string
		source string
		status int
	}{
		{name: "add to empty", args: []string{"add", "-u", "alice", "-u", "bob"}, before: "empty.rcs", after: "input.rcs"},
		{name: "unchanged list", args: []string{"add", "-u", "alice"}, before: "input.rcs", after: "input.rcs"},
		{name: "add without duplicates", args: []string{"add", "-u", "bob", "-u", "charlie"}, before: "input.rcs", after: "add.rcs"},
		{name: "remove", args: []string{"remove", "-u", "alice"}, before: "input.rcs", after: "remove.rcs"},
		{name: "clear", args: []string{"remove", "--all"}, before: "input.rcs", after: "clear.rcs"},
		{name: "append", args: []string{"append", "-from", source}, before: "empty.rcs", after: "input.rcs"},
		{name: "append an empty list", args: []string{"append", "-from", source}, before: "input.rcs", after: "input.rcs", source: "empty-source.rcs"},
		{name: "copy", args: []string{"copy", "-from", source}, before: "add.rcs", after: "input.rcs"},
		{name: "copy an empty list", args: []string{"copy", "-from", source}, before: "input.rcs", after: "clear.rcs", source: "empty-source.rcs"},
		{name: "invalid name", args: []string{"add", "-u", "invalid;user"}, before: "input.rcs", after: "input.rcs", status: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, fixture[tc.before], 0600); err != nil {
				t.Fatal(err)
			}
			sourceSnapshot := tc.source
			if sourceSnapshot == "" {
				sourceSnapshot = "input.rcs"
			}
			if err := os.WriteFile(source, fixture[sourceSnapshot], 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"access-list"}, tc.args...)
			args = append(args, path)
			var stdout, stderr bytes.Buffer
			if got := generatedRunWithStreams(args, &stdout, &stderr); got != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", got, tc.status, stderr.String())
			}
			result, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(fixture[tc.after]), string(result)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
			gotSource, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotSource, fixture[sourceSnapshot]) {
				t.Error("source archive was modified")
			}
		})
	}
}
