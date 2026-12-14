package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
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

func TestMemFSStageAndReplaceFailures(t *testing.T) {
	sentinel := errors.New("injected failure")
	for _, tc := range []struct {
		name  string
		setup func(*MemFS)
	}{
		{name: "create_temp_failure", setup: func(m *MemFS) { m.FailCreate = sentinel }},
		{name: "write_failure", setup: func(m *MemFS) { m.FailWrite = sentinel }},
		{name: "chmod_failure", setup: func(m *MemFS) { m.FailChmod = sentinel }},
		{name: "sync_failure", setup: func(m *MemFS) { m.FailSync = sentinel }},
		{name: "close_failure", setup: func(m *MemFS) { m.FailClose = sentinel }},
		{name: "rename_failure", setup: func(m *MemFS) { m.FailRename = sentinel }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mem := NewMemFS(fstest.MapFS{
				"work/file,v": &fstest.MapFile{Data: []byte("original"), Mode: 0o440},
			})
			tc.setup(mem)
			err := replaceArchive("work/file,v", []byte("replacement"), WithFS(mem))
			if !errors.Is(err, sentinel) {
				t.Fatalf("replaceArchive error = %v, want %v", err, sentinel)
			}
			got, readErr := mem.ReadFile("work/file,v")
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != "original" {
				t.Fatalf("archive contents = %q, want %q", got, "original")
			}
			for name := range mem.Files {
				if strings.Contains(name, ".gorcs-") {
					t.Fatalf("leaked staged file %q after failure", name)
				}
			}
		})
	}
}

func TestMemFSWriteOutputDoesNotOverwriteWithoutForce(t *testing.T) {
	mem := NewMemFS(fstest.MapFS{
		"out.txt": &fstest.MapFile{Data: []byte("existing"), Mode: 0o600},
	})
	var stdout strings.Builder
	rt := &Runtime{FS: mem, Stdout: &stdout}
	if err := writeOutput("out.txt", []byte("updated"), false, rt); err == nil {
		t.Fatal("expected error without force")
	}
	got, _ := mem.ReadFile("out.txt")
	if string(got) != "existing" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	if err := writeOutput("out.txt", []byte("updated"), true, rt); err != nil {
		t.Fatalf("writeOutput with force failed: %v", err)
	}
	got, _ = mem.ReadFile("out.txt")
	if string(got) != "updated" {
		t.Fatalf("forced update = %q, want %q", got, "updated")
	}
	if !strings.Contains(stdout.String(), "Wrote: out.txt") {
		t.Fatalf("stdout = %q, want Wrote line", stdout.String())
	}
}

func TestMemFSEditArchiveFile(t *testing.T) {
	t.Run("skips write when unchanged", func(t *testing.T) {
		mem := NewMemFS(fstest.MapFS{
			"work/file,v": &fstest.MapFile{Data: []byte("same"), Mode: 0o444},
		})
		mem.FailRename = errors.New("should not rename")
		rt := &Runtime{FS: mem, Dir: "work"}
		if err := editArchiveFile("file,v", func(b []byte) ([]byte, error) { return b, nil }, rt); err != nil {
			t.Fatalf("editArchiveFile unchanged error = %v", err)
		}
	})

	t.Run("preserves archive on rename failure", func(t *testing.T) {
		renameErr := errors.New("injected rename failure")
		mem := NewMemFS(fstest.MapFS{
			"work/file,v": &fstest.MapFile{Data: []byte("before"), Mode: 0o444},
		})
		mem.FailRename = renameErr
		rt := &Runtime{FS: mem, Dir: "work"}
		err := editArchiveFile("file,v", func([]byte) ([]byte, error) { return []byte("after"), nil }, rt)
		if !errors.Is(err, renameErr) {
			t.Fatalf("editArchiveFile error = %v, want %v", err, renameErr)
		}
		got, _ := mem.ReadFile("work/file,v")
		if string(got) != "before" {
			t.Fatalf("archive modified after failed rename: %q", got)
		}
	})

	t.Run("rejects directory target", func(t *testing.T) {
		mem := NewMemFS(fstest.MapFS{
			"work/dir/nested": &fstest.MapFile{Data: []byte("x"), Mode: 0o600},
		})
		rt := &Runtime{FS: mem, Dir: "work"}
		err := editArchiveFile("dir", func(b []byte) ([]byte, error) { return b, nil }, rt)
		if err == nil || !strings.Contains(err.Error(), "not a regular archive") {
			t.Fatalf("editArchiveFile dir error = %v, want non-regular archive error", err)
		}
	})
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
