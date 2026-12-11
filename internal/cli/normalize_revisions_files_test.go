package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	rcs "github.com/arran4/golang-rcs"
)

func TestNormalizeRevisionsRestoresTheBatchAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "a,v"), filepath.Join(dir, "b,v")}
	original := []string{"first original", "second original"}
	modified := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	staged := make([]stagedNormalization, len(paths))
	for i, path := range paths {
		if err := os.WriteFile(path, []byte(original[i]), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0400); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		staged[i].archive = &normalizationArchive{path: path, before: before, file: rcs.NewFile()}
		if err := staged[i].prepare(); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeStagedFile(staged[1].replacement); err != nil {
		t.Fatal(err)
	}
	if err := commitNormalizedArchives(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("commit error = %v, want missing replacement", err)
	}
	if _, err := os.Stat(staged[0].backup); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("first archive was not restored from its backup: %v", err)
	}
	for i, path := range paths {
		if got, err := os.ReadFile(path); err != nil || string(got) != original[i] {
			t.Errorf("%s = %q, %v, want %q", path, got, err, original[i])
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(modified) || info.Mode().Perm() != staged[i].archive.before.Mode().Perm() {
			t.Errorf("metadata changed for %s: mode %o, mtime %v", path, info.Mode().Perm(), info.ModTime())
		}
	}
}
