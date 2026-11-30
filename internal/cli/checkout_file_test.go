package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
	err = commitCheckout(path, previous, original, "locked archive", func() error {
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

func TestCheckoutNewFileFallsBackToExclusiveCreation(t *testing.T) {
	dir := t.TempDir()
	working := filepath.Join(dir, "working")
	unlinkable := filepath.Join(dir, "missing")
	if err := installNewWorkingFile(unlinkable, working, "revision bytes", 0600); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, working, "revision bytes")
	if err := installNewWorkingFile(unlinkable, working, "other bytes", 0600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("installNewWorkingFile error = %v, want os.ErrExist", err)
	}
	assertFileContent(t, working, "revision bytes")
}
