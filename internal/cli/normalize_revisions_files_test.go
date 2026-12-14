package cli

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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
		staged[i].archive = &normalizationArchive{path: path, before: before, originalDigest: sha256.Sum256([]byte(original[i])), file: rcs.NewFile()}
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

func TestNormalizationRejectsContentChangedBeforeCommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		mmap bool
	}{
		{name: "read"},
		{name: "mmap", mmap: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			first := readNormalizationTestArchive(t, filepath.Join(dir, "first,v"), tc.mmap)
			second := readNormalizationTestArchive(t, filepath.Join(dir, "second,v"), tc.mmap)
			first.file.RevisionHeads[0].State = "Pre"
			newer := strings.Replace(string(truncatedDateTestFile), "state Exp", "state Rel", 1)
			rewriteNormalizationTestArchive(t, second.path, newer, second.before.ModTime())

			if err := writeNormalizedArchives([]*normalizationArchive{first, second}); err == nil {
				t.Error("normalization accepted a modified input")
			}
			assertFileContent(t, first.path, string(truncatedDateTestFile))
			assertFileContent(t, second.path, newer)
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 2 {
				t.Fatalf("directory after refused normalization = %v, %v", entries, err)
			}
		})
	}
}

func TestNormalizationRechecksWholeBatchAfterStaging(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := readNormalizationTestArchive(t, filepath.Join(dir, "first,v"), false)
	second := readNormalizationTestArchive(t, filepath.Join(dir, "second,v"), false)
	first.file.RevisionHeads[0].State = "Pre"
	staged := []stagedNormalization{{archive: first}, {archive: second}}
	for i := range staged {
		if err := staged[i].prepare(); err != nil {
			t.Fatal(err)
		}
	}
	newer := strings.Replace(string(truncatedDateTestFile), "state Exp", "state Rel", 1)
	rewriteNormalizationTestArchive(t, second.path, newer, second.before.ModTime())

	if err := commitNormalizedArchives(staged); err == nil {
		t.Error("normalization accepted an archive modified after staging")
	}
	if _, err := os.Stat(staged[0].replacement); err != nil {
		t.Errorf("normalization published before checking the whole batch: %v", err)
	}
	assertFileContent(t, first.path, string(truncatedDateTestFile))
	assertFileContent(t, second.path, newer)
}

func TestNormalizationPreservesContentChangedBeforeRollback(t *testing.T) {
	t.Parallel()
	archive := readNormalizationTestArchive(t, filepath.Join(t.TempDir(), "archive,v"), false)
	archive.file.RevisionHeads[0].State = "Pre"
	staged := []stagedNormalization{{archive: archive}}
	entry := &staged[0]
	if err := entry.prepare(); err != nil {
		t.Fatal(err)
	}
	if err := replaceStagedFile(entry.replacement, archive.path); err != nil {
		t.Fatal(err)
	}
	newer := strings.Replace(archive.file.String(), "state Pre", "state Rel", 1)
	rewriteNormalizationTestArchive(t, archive.path, newer, entry.after.ModTime())

	if err := restoreNormalizedArchives(staged); err == nil || !strings.Contains(err.Error(), entry.backup) {
		t.Errorf("rollback error = %v, want a preserved backup at %s", err, entry.backup)
	}
	if !entry.keepBackup {
		t.Error("rollback marked the recovery copy for removal")
	}
	assertFileContent(t, archive.path, newer)
	assertFileContent(t, entry.backup, string(truncatedDateTestFile))
}

func readNormalizationTestArchive(t *testing.T, path string, mmap bool) *normalizationArchive {
	t.Helper()
	rewriteNormalizationTestArchive(t, path, string(truncatedDateTestFile), time.Unix(1700000000, 0))
	archive, err := readNormalizationArchive(path, mmap)
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

func rewriteNormalizationTestArchive(t *testing.T, path, content string, modified time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizationMemFSBatchFailureAndRollback(t *testing.T) {
	t.Parallel()
	stamp := time.Unix(1700000000, 0)
	firstText := string(truncatedDateTestFile)
	secondText := strings.Replace(firstText, "99.01.01.00.00.00", "2000.01.01.00.00.00", 1)
	if secondText == firstText {
		t.Fatal("failed to construct distinct archive")
	}

	t.Run("rolls back first archive when second fails rename", func(t *testing.T) {
		mem := NewMemFS(fstest.MapFS{
			"work/a,v": &fstest.MapFile{Data: []byte(firstText), Mode: 0o400, ModTime: stamp},
			"work/b,v": &fstest.MapFile{Data: []byte(secondText), Mode: 0o400, ModTime: stamp},
		})
		renameErr := errors.New("injected rename failure")
		mem.BeforeRename = func(_, dst string) error {
			if strings.HasSuffix(dst, "b,v") {
				return renameErr
			}
			return nil
		}
		rt := &Runtime{FS: mem, Dir: "work", Stdout: io.Discard}
		err := NormalizeRevisionsCommand(rt, false, false, false, "a,v", "b,v")
		if !errors.Is(err, renameErr) {
			t.Fatalf("NormalizeRevisionsCommand error = %v, want %v", err, renameErr)
		}
		gotA, _ := mem.ReadFile("work/a,v")
		gotB, _ := mem.ReadFile("work/b,v")
		if string(gotA) != firstText || string(gotB) != secondText {
			t.Fatalf("archives not intact after rollback: len(a)=%d len(b)=%d", len(gotA), len(gotB))
		}
		for name := range mem.Files {
			if strings.Contains(name, ".gorcs-") {
				t.Fatalf("leaked temp file %q", name)
			}
		}
	})

	t.Run("preserves concurrent edit before rollback", func(t *testing.T) {
		mem := NewMemFS(fstest.MapFS{
			"work/a,v": &fstest.MapFile{Data: []byte(firstText), Mode: 0o400, ModTime: stamp},
			"work/b,v": &fstest.MapFile{Data: []byte(secondText), Mode: 0o400, ModTime: stamp},
		})
		newer := strings.Replace(firstText, "state Exp", "state Rel", 1)
		renameErr := errors.New("injected rename failure")
		mem.BeforeRename = func(_, dst string) error {
			if strings.HasSuffix(dst, "b,v") {
				// Simulate concurrent edit to a,v before rollback runs
				mem.Files["work/a,v"] = &fstest.MapFile{Data: []byte(newer), Mode: 0o400, ModTime: stamp}
				return renameErr
			}
			return nil
		}
		rt := &Runtime{FS: mem, Dir: "work", Stdout: io.Discard}
		err := NormalizeRevisionsCommand(rt, false, false, false, "a,v", "b,v")
		if err == nil || !strings.Contains(err.Error(), "could not restore") {
			t.Fatalf("error = %v, want recovery backup preservation error", err)
		}
		gotA, _ := mem.ReadFile("work/a,v")
		if string(gotA) != newer {
			t.Fatalf("a,v = %q, want concurrent edit %q", gotA, newer)
		}
	})
}
