package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReplaceArchivePreservesPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file,v")
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0440); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := replaceArchive(path, []byte("after")); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, path, "after")
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Errorf("permissions = %o, want %o", after.Mode().Perm(), before.Mode().Perm())
	}
	if runtime.GOOS == "windows" {
		t.Cleanup(func() { _ = os.Chmod(path, 0600) })
	}
}

func TestStageFileLeavesOriginalOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file,v")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	writeErr := errors.New("test write failure")
	_, err := stageFile(path, 0600, func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial write"); err != nil {
			return err
		}
		return writeErr
	})
	if !errors.Is(err, writeErr) {
		t.Fatalf("stageFile error = %v, want %v", err, writeErr)
	}
	assertFileContent(t, path, "original")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "file,v" {
		t.Errorf("staging left files behind: %v", entries)
	}
}

func TestWriteFileExclusiveDoesNotClobber(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file,v")
	if err := writeFileExclusive(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeFileExclusive(path, []byte("second"), 0600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("writeFileExclusive error = %v, want os.ErrExist", err)
	}
	assertFileContent(t, path, "first")
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Errorf("%s contents = %q, want %q", path, data, want)
	}
}

func TestEditArchiveDetectsChangeBeforeReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive,v")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	const newer = "updated by another writer"
	err := editArchiveFile(path, func(original []byte) ([]byte, error) {
		if string(original) != "original" {
			t.Fatalf("read %q, want original archive", original)
		}
		return []byte("stale edit"), os.WriteFile(path, []byte(newer), 0600)
	})
	if err == nil {
		t.Fatal("replaced an archive after its snapshot changed")
	}
	assertFileContent(t, path, newer)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("archive directory after refused edit = %v, %v", entries, err)
	}
}
