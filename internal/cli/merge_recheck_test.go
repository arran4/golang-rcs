package cli

import (
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arran4/golang-rcs/cmd"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/merge_recheck.txtar
var mergeRecheckFixture []byte

type mergeTestProgress func([]byte) (int, error)

func (w mergeTestProgress) Write(p []byte) (int, error) { return w(p) }

func TestMergeRechecksInputContents(t *testing.T) {
	t.Parallel()
	fixture := make(map[string]string)
	for _, file := range txtar.Parse(mergeRecheckFixture).Files {
		fixture[file.Name] = string(file.Data)
	}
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
			if err := writeSnapshot(working, fixture["working"]); err != nil {
				t.Fatal(err)
			}
			if err := writeSnapshot(archive, fixture["input.rcs"]); err != nil {
				t.Fatal(err)
			}

			wantWorking, wantArchive := fixture["working"], fixture["input.rcs"]
			progress := io.Discard
			switch target {
			case "working":
				wantWorking = strings.Replace(wantWorking, "local", "newer", 1)
				progress = editOnMergeProgress(func() error { return writeSnapshot(working, wantWorking) })
			case "archive":
				wantArchive = strings.Replace(wantArchive, "remote", "newest", 1)
				progress = editOnMergeProgress(func() error { return writeSnapshot(archive, wantArchive) })
			default:
				wantWorking = fixture["merged"]
			}

			err := runMerge(io.Discard, progress, mergeOptions{base: "1.1", incoming: "1.2"}, []string{working})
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
