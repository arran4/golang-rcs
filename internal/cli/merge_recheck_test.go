package cli

import (
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/arran4/golang-rcs/cmd"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/merge_recheck.txtar
var mergeRecheckFixture []byte

type mergeTestProgress func([]byte) (int, error)

func (w mergeTestProgress) Write(p []byte) (int, error) { return w(p) }

func TestMergeRechecksInputContents(t *testing.T) {
	t.Parallel()
	ar, err := txtarfixture.Parse(mergeRecheckFixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("MemFS", func(t *testing.T) {
		stamp := time.Unix(1700000000, 0)
		for _, target := range []string{"unchanged", "working", "archive"} {
			t.Run(target, func(t *testing.T) {
				mem := NewMemFS(fstest.MapFS{
					"work/input.txt":   &fstest.MapFile{Data: ar.MustBytes(t, "working"), Mode: 0o600, ModTime: stamp},
					"work/input.txt,v": &fstest.MapFile{Data: ar.MustBytes(t, "input.rcs"), Mode: 0o600, ModTime: stamp},
				})
				wantWorking, wantArchive := ar.MustString(t, "working"), ar.MustString(t, "input.rcs")
				progress := io.Discard
				switch target {
				case "working":
					wantWorking = strings.Replace(wantWorking, "local", "newer", 1)
					progress = editOnMergeProgress(func() error {
						mem.Files["work/input.txt"] = &fstest.MapFile{Data: []byte(wantWorking), Mode: 0o600, ModTime: stamp}
						return nil
					})
				case "archive":
					wantArchive = strings.Replace(wantArchive, "remote", "newest", 1)
					progress = editOnMergeProgress(func() error {
						mem.Files["work/input.txt,v"] = &fstest.MapFile{Data: []byte(wantArchive), Mode: 0o600, ModTime: stamp}
						return nil
					})
				default:
					wantWorking = ar.MustString(t, "merged")
				}

				rt := &Runtime{FS: mem, Dir: "work"}
				err := runMerge(rt, io.Discard, progress, mergeOptions{base: "1.1", incoming: "1.2"}, []string{"input.txt"})
				if target == "unchanged" {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var status *cmd.ErrExitCode
					if !errors.As(err, &status) || status.Code != 2 || !strings.Contains(err.Error(), "changed while preparing the update") {
						t.Errorf("merge error = %v, want status 2 for a concurrent edit", err)
					}
				}
				if got, _ := mem.ReadFile("work/input.txt"); string(got) != wantWorking {
					t.Errorf("working = %q, want %q", got, wantWorking)
				}
				if got, _ := mem.ReadFile("work/input.txt,v"); string(got) != wantArchive {
					t.Errorf("archive = %q, want %q", got, wantArchive)
				}
				for name := range mem.Files {
					if strings.Contains(name, ".gorcs-") {
						t.Fatalf("staged merge file left behind: %s", name)
					}
				}
			})
		}
	})

	t.Run("OS", func(t *testing.T) {
		for _, target := range []string{"unchanged", "working", "archive"} {
			t.Run(target, func(t *testing.T) {
				dir := t.TempDir()
				working := filepath.Join(dir, "input.txt")
				archive := working + ",v"
				modified := time.Unix(1700000000, 0)
				writeSnapshot := func(path, content string) error {
					if err := os.WriteFile(path, []byte(content), 0600); err != nil {
						return err
					}
					return os.Chtimes(path, modified, modified)
				}
				if err := writeSnapshot(working, ar.MustString(t, "working")); err != nil {
					t.Fatal(err)
				}
				if err := writeSnapshot(archive, ar.MustString(t, "input.rcs")); err != nil {
					t.Fatal(err)
				}

				wantWorking, wantArchive := ar.MustString(t, "working"), ar.MustString(t, "input.rcs")
				progress := io.Discard
				switch target {
				case "working":
					wantWorking = strings.Replace(wantWorking, "local", "newer", 1)
					progress = editOnMergeProgress(func() error { return writeSnapshot(working, wantWorking) })
				case "archive":
					wantArchive = strings.Replace(wantArchive, "remote", "newest", 1)
					progress = editOnMergeProgress(func() error { return writeSnapshot(archive, wantArchive) })
				default:
					wantWorking = ar.MustString(t, "merged")
				}

				err := runMerge(nil, io.Discard, progress, mergeOptions{base: "1.1", incoming: "1.2"}, []string{working})
				if target == "unchanged" {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					var status *cmd.ErrExitCode
					if !errors.As(err, &status) || status.Code != 2 || !strings.Contains(err.Error(), "changed while preparing the update") {
						t.Errorf("merge error = %v, want status 2 for a concurrent edit", err)
					}
				}
				assertFileContent(t, working, wantWorking)
				assertFileContent(t, archive, wantArchive)
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 2 {
					t.Fatalf("directory after merge = %v, %v", entries, err)
				}
			})
		}
	})
}

func editOnMergeProgress(edit func() error) io.Writer {
	return mergeTestProgress(func(p []byte) (int, error) {
		if strings.Contains(string(p), "Merging differences") {
			if err := edit(); err != nil {
				return 0, err
			}
		}
		return len(p), nil
	})
}
