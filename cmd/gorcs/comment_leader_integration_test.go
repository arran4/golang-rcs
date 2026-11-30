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

//go:embed testdata/comment-leader.txtar
var commentLeaderFixture []byte

func TestCommentLeaderEdits(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(commentLeaderFixture).Files {
		parts[entry.Name] = entry.Data
	}
	path := filepath.Join(t.TempDir(), "example.sh,v")
	for _, tc := range []struct {
		name   string
		args   []string
		want   string
		status int
	}{
		{name: "set", args: []string{"-c", "@rem; "}, want: "set.rcs"},
		{name: "clear", args: []string{"--leader="}, want: "clear.rcs"},
		{name: "missing leader", want: "input.rcs", status: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, parts["input.rcs"], 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"comment", "leader", "set"}, tc.args...)
			args = append(args, path)
			var stdout, stderr bytes.Buffer
			if status := generatedRunWithStreams(args, &stdout, &stderr); status != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", status, tc.status, stderr.String())
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(parts[tc.want]), string(data)); diff != "" {
				t.Errorf("archive mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
