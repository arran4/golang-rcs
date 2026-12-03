package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckoutRestoresArchiveWhenInstallFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "working,v")
	original := []byte("original archive")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	installErr := errors.New("working file replacement failed")
	err = commitCheckout(path, previous, original, []byte("locked archive"), false, func() error {
		assertFileContent(t, path, "locked archive")
		return installErr
	})
	if !errors.Is(err, installErr) {
		t.Fatalf("commitCheckout error = %v, want %v", err, installErr)
	}
	assertFileContent(t, path, string(original))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("checkout left files behind: %v", entries)
	}
}

func TestCheckoutNewFileIsCreatedExclusively(t *testing.T) {
	dir := t.TempDir()
	working := filepath.Join(dir, "working")
	if err := installNewWorkingFile(working, "revision bytes", 0600); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, working, "revision bytes")
	if err := installNewWorkingFile(working, "other bytes", 0600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("installNewWorkingFile error = %v, want os.ErrExist", err)
	}
	assertFileContent(t, working, "revision bytes")
}

func TestCheckoutPreservesSameSizeWorkingEdit(t *testing.T) {
	t.Parallel()
	working := filepath.Join(t.TempDir(), "working")
	if err := os.WriteFile(working, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1700000000, 0)
	if err := os.Chtimes(working, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(working)
	if err != nil {
		t.Fatal(err)
	}
	original, err := captureFileContents(working, info)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := stageContents(working, 0600, "checked out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = removeStagedFile(staged) })
	if err := os.WriteFile(working, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(working, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := checkUnchanged(working, info); err != nil {
		t.Fatalf("test edit must preserve metadata: %v", err)
	}

	err = installExistingWorkingFile(staged, working, original)
	if err == nil || !strings.Contains(err.Error(), "changed while preparing the update") {
		t.Errorf("checkout error = %v, want a concurrent edit error", err)
	}
	assertFileContent(t, working, "edited")
}
