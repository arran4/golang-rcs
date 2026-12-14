package main

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/description-edit.txtar
var descriptionFixture []byte

func TestDescriptionSetCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(descriptionFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		want   string
		err    string
		spaced bool
	}{
		{name: "inline", args: []string{"--text", "  New @ description  "}, want: "inline.rcs"},
		{name: "from file with CRLF", args: []string{"--from", "description.txt"}, want: "from.rcs"},
		{name: "clear", args: []string{"--text="}, want: "cleared.rcs"},
		{name: "preserve archive spacing", args: []string{"--text", "New @ description"}, want: "inline.rcs", spaced: true},
		{name: "missing file", args: []string{"--from", "missing.txt"}, want: "input.rcs", err: "read description"},
		{name: "both sources", args: []string{"--text=", "--from", "description.txt"}, want: "input.rcs", err: "provide either"},
		{name: "missing source", want: "input.rcs", err: "provide either"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original, wantArchive := ar.MustBytes(t, "input.rcs"), ar.MustBytes(t, tc.want)
			if tc.spaced {
				original = bytes.Replace(original, []byte("head\t"), []byte("head   "), 1)
				wantArchive = bytes.Replace(wantArchive, []byte("head\t"), []byte("head   "), 1)
			}
			wantWorking := ar.MustBytes(t, "working.txt")
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v":     &fstest.MapFile{Data: original, Mode: 0o600},
				"work/input.txt":       &fstest.MapFile{Data: wantWorking, Mode: 0o600},
				"work/description.txt": &fstest.MapFile{Data: ar.MustBytes(t, "description.txt"), Mode: 0o600},
			})
			args := append([]string{"description", "set"}, tc.args...)
			args = append(args, "input.txt,v")
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(args, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
			out := stdout.String() + stderr.String()
			if tc.err == "" && status != 0 || tc.err != "" && (status == 0 || !strings.Contains(out, tc.err)) {
				t.Fatalf("status = %d, output = %q, want error text %q", status, out, tc.err)
			}
			for path, want := range map[string][]byte{"work/input.txt,v": wantArchive, "work/input.txt": wantWorking} {
				got, err := mem.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("read %s = %q, %v, want %q", path, got, err, want)
				}
			}
		})
	}
}
