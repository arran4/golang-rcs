package main

import (
	"bytes"
	_ "embed"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/access-edit.txtar
var accessEditFixture []byte

func TestAccessListEdits(t *testing.T) {
	ar, err := txtarfixture.Parse(accessEditFixture)
	if err != nil {
		t.Fatal(err)
	}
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
		{name: "append", args: []string{"append", "-from", "source,v"}, before: "empty.rcs", after: "input.rcs"},
		{name: "append an empty list", args: []string{"append", "-from", "source,v"}, before: "input.rcs", after: "input.rcs", source: "empty-source.rcs"},
		{name: "copy", args: []string{"copy", "-from", "source,v"}, before: "add.rcs", after: "input.rcs"},
		{name: "copy an empty list", args: []string{"copy", "-from", "source,v"}, before: "input.rcs", after: "clear.rcs", source: "empty-source.rcs"},
		{name: "invalid name", args: []string{"add", "-u", "invalid;user"}, before: "input.rcs", after: "input.rcs", status: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sourceSnapshot := tc.source
			if sourceSnapshot == "" {
				sourceSnapshot = "input.rcs"
			}
			sourceBytes := ar.MustBytes(t, sourceSnapshot)
			mem := cli.NewMemFS(fstest.MapFS{
				"work/archive,v": &fstest.MapFile{Data: ar.MustBytes(t, tc.before), Mode: 0o600},
				"work/source,v":  &fstest.MapFile{Data: sourceBytes, Mode: 0o600},
			})
			args := append([]string{"access-list"}, tc.args...)
			args = append(args, "archive,v")
			var stdout, stderr bytes.Buffer
			if got := generatedRunWithRuntime(args, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}); got != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", got, tc.status, stderr.String())
			}
			result, err := mem.ReadFile("work/archive,v")
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(ar.MustString(t, tc.after), string(result)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
			gotSource, err := mem.ReadFile("work/source,v")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotSource, sourceBytes) {
				t.Error("source archive was modified")
			}
		})
	}
}
