package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallMergeResultPreservesConcurrentEdit(t *testing.T) {
	dir := t.TempDir()
	working := filepath.Join(dir, "working.txt")
	if err := os.WriteFile(working, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(working)
	if err != nil {
		t.Fatal(err)
	}
	const edit = "concurrent edit"
	if err := os.WriteFile(working, []byte(edit), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installMergeResult(osFS{}, working, info, []byte("original"), "merged result"); err == nil {
		t.Fatal("merge accepted a stale input")
	}
	got, err := os.ReadFile(working)
	if err != nil || string(got) != edit {
		t.Errorf("working file = %q, %v, want %q", got, err, edit)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("directory entries = %v, %v", entries, err)
	}
}
