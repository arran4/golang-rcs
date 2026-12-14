package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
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
		err = commitCheckout(mem, "work/working,v", previous, []byte("original archive"), []byte("locked archive"), false, func() error {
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
		err = commitCheckout(osFS{}, path, previous, original, []byte("locked archive"), false, func() error {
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

func TestCheckoutPreservesSameSizeWorkingEdit(t *testing.T) {
	t.Parallel()
	mem := NewMemFS(fstest.MapFS{"work/working": &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: time.Unix(1700000000, 0)}})
	working := "work/working"
	info, err := mem.Stat(working)
	if err != nil {
		t.Fatal(err)
	}
	original, err := captureFileContents(working, info, mem)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := stageContents(mem, working, 0o600, "checked out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = removeStagedFile(staged, mem) })
	mem.Files[working] = &fstest.MapFile{Data: []byte("edited"), Mode: 0o600, ModTime: info.ModTime()}
	if err := checkUnchanged(working, info, mem); err != nil {
		t.Fatalf("test edit must preserve metadata: %v", err)
	}

	err = installExistingWorkingFile(mem, staged, working, original)
	if err == nil || !strings.Contains(err.Error(), "changed while preparing the update") {
		t.Errorf("checkout error = %v, want a concurrent edit error", err)
	}
	got, _ := mem.ReadFile(working)
	if string(got) != "edited" {
		t.Fatalf("working = %q, want edited", got)
	}
}

func TestCheckoutPreserveArchiveTimeWithMemFS(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	mem := NewMemFS(fstest.MapFS{
		"work/working,v": &fstest.MapFile{Data: []byte("before"), Mode: 0o444, ModTime: stamp},
	})
	info, err := mem.Stat("work/working,v")
	if err != nil {
		t.Fatal(err)
	}
	err = commitCheckout(mem, "work/working,v", info, []byte("before"), []byte("after"), true, func() error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := mem.Stat("work/working,v")
	if err != nil {
		t.Fatal(err)
	}
	if !afterInfo.ModTime().Equal(stamp) {
		t.Errorf("archive ModTime = %v, want %v", afterInfo.ModTime(), stamp)
	}
}
