package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveCleanWorkingFileRechecksContents(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "unchanged", content: "before"},
		{name: "modified", content: "edited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, previous := rewriteWithSameSizeAndTime(t, "before", tc.content)
			err := removeCleanWorkingFile(path, previous, []byte("before"))
			if tc.content == "before" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unchanged working file still exists: %v", err)
				}
				return
			}
			if err == nil {
				t.Error("clean accepted modified working file")
			}
			assertFileContent(t, path, tc.content)
		})
	}
}

func TestCheckoutTransactionRechecksArchiveContents(t *testing.T) {
	t.Parallel()
	path, previous := rewriteWithSameSizeAndTime(t, "before", "edited")
	err := commitCheckout(path, previous, []byte("before"), []byte("stale"), false, func() error {
		t.Error("checkout continued with a stale archive")
		return nil
	})
	if err == nil {
		t.Error("checkout accepted a modified archive")
	}
	assertFileContent(t, path, "edited")
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("checkout directory after refused transaction = %v, %v", entries, err)
	}
}

func TestCleanTransactionRestoresArchiveWhenWorkingFileChanges(t *testing.T) {
	t.Parallel()
	archive, archiveInfo := rewriteWithSameSizeAndTime(t, "locked", "locked")
	working, workingInfo := rewriteWithSameSizeAndTime(t, "before", "edited")
	err := commitCheckout(archive, archiveInfo, []byte("locked"), []byte("unlocked"), true, func() error {
		assertFileContent(t, archive, "unlocked")
		if info, err := os.Stat(archive); err != nil {
			t.Fatal(err)
		} else if !info.ModTime().Equal(archiveInfo.ModTime()) {
			t.Errorf("archive mtime after publication = %v, want %v", info.ModTime(), archiveInfo.ModTime())
		}
		return removeCleanWorkingFile(working, workingInfo, []byte("before"))
	})
	if err == nil {
		t.Error("clean accepted a modified working file")
	}
	assertFileContent(t, archive, "locked")
	if info, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	} else if !info.ModTime().Equal(archiveInfo.ModTime()) {
		t.Errorf("archive mtime after rollback = %v, want %v", info.ModTime(), archiveInfo.ModTime())
	}
	assertFileContent(t, working, "edited")
	entries, err := os.ReadDir(filepath.Dir(archive))
	if err != nil || len(entries) != 1 {
		t.Fatalf("archive directory after rollback = %v, %v", entries, err)
	}
}

func rewriteWithSameSizeAndTime(t *testing.T, before, after string) (string, os.FileInfo) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	modified := time.Unix(1700000000, 0)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	if err := checkUnchanged(path, previous); err != nil {
		t.Fatalf("test rewrite must preserve metadata: %v", err)
	}
	return path, previous
}
