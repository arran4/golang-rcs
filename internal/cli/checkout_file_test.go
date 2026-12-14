package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestCheckoutRestoresArchiveWhenInstallFails(t *testing.T) {
	t.Run("MemFS", func(t *testing.T) {
		mem := NewMemFS(fstest.MapFS{
			"work/working,v": &fstest.MapFile{Data: []byte("original archive"), Mode: 0o600},
		})
		previous, err := mem.Stat("work/working,v")
		if err != nil {
			t.Fatal(err)
		}
		installErr := errors.New("working file replacement failed")
		err = commitCheckout(mem, "work/working,v", previous, []byte("original archive"), "locked archive", func() error {
			got, _ := mem.ReadFile("work/working,v")
			if string(got) != "locked archive" {
				t.Fatalf("staged archive = %q, want locked archive", got)
			}
			return installErr
		})
		if !errors.Is(err, installErr) {
			t.Fatalf("commitCheckout error = %v, want %v", err, installErr)
		}
		got, _ := mem.ReadFile("work/working,v")
		if string(got) != "original archive" {
			t.Fatalf("archive = %q, want original archive", got)
		}
		for name := range mem.Files {
			if filepath.Base(name) != "working,v" && name != "work" {
				t.Errorf("checkout left temp file behind: %s", name)
			}
		}
	})

	t.Run("OS", func(t *testing.T) {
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
		err = commitCheckout(osFS{}, path, previous, original, "locked archive", func() error {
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
	})
}

func TestCheckoutNewFileIsCreatedExclusively(t *testing.T) {
	mem := NewMemFS(fstest.MapFS{"work/.keep": &fstest.MapFile{Mode: 0o600}})
	working := "work/working"
	if err := installNewWorkingFile(mem, working, "revision bytes", 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := mem.ReadFile(working)
	if string(got) != "revision bytes" {
		t.Fatalf("working = %q, want revision bytes", got)
	}
	if err := installNewWorkingFile(mem, working, "other bytes", 0o600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("installNewWorkingFile error = %v, want os.ErrExist", err)
	}
	got, _ = mem.ReadFile(working)
	if string(got) != "revision bytes" {
		t.Fatalf("working = %q, want revision bytes", got)
	}
}
