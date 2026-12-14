package cli

import (
	"errors"
	"os"
	"testing"
	"testing/fstest"
	"time"
)

func TestRemoveCleanWorkingFileRechecksContents(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "unchanged", content: "before"},
		{name: "modified", content: "edited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mem := NewMemFS(fstest.MapFS{
				"work/file": &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: stamp},
			})
			previous, err := mem.Stat("work/file")
			if err != nil {
				t.Fatal(err)
			}
			if tc.content != "before" {
				mem.Files["work/file"] = &fstest.MapFile{Data: []byte(tc.content), Mode: 0o600, ModTime: stamp}
				if err := checkUnchanged("work/file", previous, mem); err != nil {
					t.Fatalf("test edit must preserve metadata: %v", err)
				}
			}
			err = removeCleanWorkingFile(mem, "work/file", previous, []byte("before"))
			if tc.content == "before" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := mem.Stat("work/file"); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unchanged working file still exists: %v", err)
				}
				return
			}
			if err == nil {
				t.Error("clean accepted modified working file")
			}
			got, _ := mem.ReadFile("work/file")
			if string(got) != tc.content {
				t.Fatalf("working = %q, want %q", got, tc.content)
			}
		})
	}
}

func TestCheckoutTransactionRechecksArchiveContents(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	mem := NewMemFS(fstest.MapFS{
		"work/file": &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: stamp},
	})
	previous, err := mem.Stat("work/file")
	if err != nil {
		t.Fatal(err)
	}
	mem.Files["work/file"] = &fstest.MapFile{Data: []byte("edited"), Mode: 0o600, ModTime: stamp}
	err = commitCheckout(mem, "work/file", previous, []byte("before"), []byte("stale"), false, func() error {
		t.Error("checkout continued with a stale archive")
		return nil
	})
	if err == nil {
		t.Error("checkout accepted a modified archive")
	}
	got, _ := mem.ReadFile("work/file")
	if string(got) != "edited" {
		t.Fatalf("archive = %q, want edited", got)
	}
	entries, err := mem.ReadDir("work")
	if err != nil || len(entries) != 1 {
		t.Fatalf("checkout directory after refused transaction = %v, %v", entries, err)
	}
}

func TestCleanTransactionRestoresArchiveWhenWorkingFileChanges(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	mem := NewMemFS(fstest.MapFS{
		"work/file,v": &fstest.MapFile{Data: []byte("locked"), Mode: 0o600, ModTime: stamp},
		"work/file":   &fstest.MapFile{Data: []byte("before"), Mode: 0o600, ModTime: stamp},
	})
	archiveInfo, err := mem.Stat("work/file,v")
	if err != nil {
		t.Fatal(err)
	}
	workingInfo, err := mem.Stat("work/file")
	if err != nil {
		t.Fatal(err)
	}
	mem.Files["work/file"] = &fstest.MapFile{Data: []byte("edited"), Mode: 0o600, ModTime: stamp}
	err = commitCheckout(mem, "work/file,v", archiveInfo, []byte("locked"), []byte("unlocked"), false, func() error {
		return removeCleanWorkingFile(mem, "work/file", workingInfo, []byte("before"))
	})
	if err == nil {
		t.Error("clean accepted a modified working file")
	}
	gotArchive, _ := mem.ReadFile("work/file,v")
	if string(gotArchive) != "locked" {
		t.Fatalf("archive = %q, want locked", gotArchive)
	}
	gotWorking, _ := mem.ReadFile("work/file")
	if string(gotWorking) != "edited" {
		t.Fatalf("working = %q, want edited", gotWorking)
	}
	entries, err := mem.ReadDir("work")
	if err != nil || len(entries) != 2 {
		t.Fatalf("archive directory after rollback = %v, %v", entries, err)
	}
}
