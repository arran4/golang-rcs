package main

import (
	"bytes"
	_ "embed"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/rcsmerge.txtar
var rcsMergeFixture []byte

func TestMergeCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(rcsMergeFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, working, archive string
		args                   []string
		write, bad, readOnly   bool
	}{
		{name: "clean-print", working: "clean.txt", args: []string{"-pBASE"}},
		{name: "clean-write", working: "clean.txt", args: []string{"-qBASE"}, write: true},
		{name: "conflict-default", working: "conflict.txt", args: []string{"-pBASE"}},
		{name: "conflict-E", working: "conflict.txt", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "conflict-A", working: "conflict.txt", args: []string{"-q", "-A", "-r1.1", "-r1.2"}, write: true},
		{name: "explicit-pair", working: "conflict.txt", args: []string{"-q", "-p", "-r1.1", "-r1.2"}},
		{name: "reverse-pair", working: "same.txt", args: []string{"-q", "-r1.2", "-r1.1"}, write: true},
		{name: "read-only", working: "same.txt", args: []string{"-q", "-r1.2", "-r1.1"}, bad: true, readOnly: true},
		{name: "adjacent", working: "adjacent.txt", args: []string{"-q", "-pBASE"}},
		{name: "same-overlap", working: "same.txt", args: []string{"-q", "-pBASE"}},
		{name: "same-show-all", working: "same.txt", args: []string{"-A", "-q", "-pBASE"}},
		{name: "same-revision", working: "clean.txt", args: []string{"-p", "-rBASE", "-rBASE"}},
		{name: "partial", working: "partial.txt", args: []string{"-q", "-pBASE"}},
		{name: "crlf", working: "crlf.txt", args: []string{"-q", "-A", "-pBASE"}},
		{name: "binary", working: "binary.txt", args: []string{"-q", "-pBASE"}},
		{name: "empty", working: "empty.txt", args: []string{"-q", "-pBASE"}},
		{name: "missing-working", args: []string{"-q", "-pBASE"}, bad: true},
		{name: "missing-archive", working: "clean.txt", archive: "missing", args: []string{"-q", "-pBASE"}, bad: true},
		{name: "missing-selector", working: "clean.txt", args: []string{"-q", "-p", "-rMISSING"}, bad: true},
		{name: "missing-base", working: "clean.txt", args: []string{"-q", "-p"}, bad: true},
		{name: "rcsdir", working: "clean.txt", archive: "rcsdir", args: []string{"-q", "-pBASE"}},
		{name: "default-branch", working: "clean.txt", archive: "branch.rcs", args: []string{"-q", "-pBASE"}},
		{name: "keyword-mode", working: "keyword.txt", archive: "keyword.rcs", args: []string{"-q", "-p1.1", "-kk"}},
		{name: "repeat-conflict-A", working: "repeat-conflict.txt", archive: "repeat-conflict.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "repeat-conflict-E", working: "repeat-conflict.txt", archive: "repeat-conflict.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "repeat-conflict-write", working: "repeat-conflict.txt", archive: "repeat-conflict.rcs", args: []string{"-q", "-A", "-r1.1", "-r1.2"}, write: true},
		{name: "repeat-clean-A", working: "repeat-clean.txt", archive: "repeat-clean.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "repeat-clean-E", working: "repeat-clean.txt", archive: "repeat-clean.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "repeat-replacement-A", working: "repeat-replacement.txt", archive: "repeat-replacement.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "repeat-replacement-E", working: "repeat-replacement.txt", archive: "repeat-replacement.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "repeat-run", working: "repeat-run.txt", archive: "repeat-run.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "repeat-boundary-A", working: "repeat-boundary.txt", archive: "repeat-boundary.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "repeat-boundary-E", working: "repeat-boundary.txt", archive: "repeat-boundary.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "repeat-boundary-write", working: "repeat-boundary.txt", archive: "repeat-boundary.rcs", args: []string{"-q", "-A", "-r1.1", "-r1.2"}, write: true},
		{name: "repeat-boundary-clean", working: "repeat-boundary.txt", archive: "repeat-boundary-clean.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "shared-deletion-A", working: "shared-deletion.txt", archive: "shared-deletion.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "shared-deletion-E", working: "shared-deletion.txt", archive: "shared-deletion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "shared-deletion-write", working: "shared-deletion.txt", archive: "shared-deletion.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "trailing-deletions-A", working: "trailing-deletions.txt", archive: "trailing-deletions.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "trailing-deletions-E", working: "trailing-deletions.txt", archive: "trailing-deletions.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "split-replacement-A", working: "split-replacement.txt", archive: "split-replacement.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "split-replacement-E", working: "split-replacement.txt", archive: "split-replacement.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "split-replacement-write", working: "split-replacement.txt", archive: "split-replacement.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "unequal-insertions-A", working: "unequal-insertions.txt", archive: "unequal-insertions.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "unequal-insertions-E", working: "unequal-insertions.txt", archive: "unequal-insertions.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "eof-shared-A", working: "eof-shared.txt", archive: "eof-shared.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "eof-shared-E", working: "eof-shared.txt", archive: "eof-shared.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "eof-shared-write", working: "eof-shared.txt", archive: "eof-shared.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "eof-shared-swapped", working: "eof-shared-swapped.txt", archive: "eof-shared-swapped.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "eof-grouped-A", working: "eof-grouped.txt", archive: "eof-grouped.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "eof-grouped-E", working: "eof-grouped.txt", archive: "eof-grouped.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "eof-grouped-write", working: "eof-grouped.txt", archive: "eof-grouped.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "eof-grouped-swapped", working: "eof-grouped-swapped.txt", archive: "eof-grouped-swapped.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "eof-separate-A", working: "eof-separate.txt", archive: "eof-separate.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "eof-separate-E", working: "eof-separate.txt", archive: "eof-separate.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-adjacent-deletions-A", working: "run-adjacent-deletions.txt", archive: "run-adjacent-deletions.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "run-adjacent-deletions-E", working: "run-adjacent-deletions.txt", archive: "run-adjacent-deletions.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-adjacent-deletions-write", working: "run-adjacent-deletions.txt", archive: "run-adjacent-deletions.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "run-anchored-deletion-A", working: "run-anchored-deletion.txt", archive: "run-anchored-deletion.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "run-anchored-deletion-E", working: "run-anchored-deletion.txt", archive: "run-anchored-deletion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-anchored-deletion-write", working: "run-anchored-deletion.txt", archive: "run-anchored-deletion.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "run-extended-context-A", working: "run-extended-context.txt", archive: "run-extended-context.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "run-separate-deletions-A", working: "run-separate-deletions.txt", archive: "run-separate-deletions.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "prefix-overlap-A", working: "prefix-overlap.txt", archive: "prefix-overlap.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "prefix-overlap-E", working: "prefix-overlap.txt", archive: "prefix-overlap.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "prefix-overlap-write", working: "prefix-overlap.txt", archive: "prefix-overlap.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "prefix-disjoint-A", working: "prefix-disjoint.txt", archive: "prefix-disjoint.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "prefix-disjoint-E", working: "prefix-disjoint.txt", archive: "prefix-disjoint.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "prefix-disjoint-write", working: "prefix-disjoint.txt", archive: "prefix-disjoint.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "prefix-following-run-A", working: "prefix-following-run.txt", archive: "prefix-following-run.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "prefix-following-run-E", working: "prefix-following-run.txt", archive: "prefix-following-run.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "prefix-earlier-deletion-E", working: "prefix-earlier-deletion.txt", archive: "prefix-earlier-deletion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "transition-run-start-A", working: "transition-run-start.txt", archive: "transition-run-start.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "transition-run-start-E", working: "transition-run-start.txt", archive: "transition-run-start.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "transition-run-start-write", working: "transition-run-start.txt", archive: "transition-run-start.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "transition-leading-replacement-A", working: "transition-leading-replacement.txt", archive: "transition-leading-replacement.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "transition-leading-replacement-E", working: "transition-leading-replacement.txt", archive: "transition-leading-replacement.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "transition-leading-replacement-write", working: "transition-leading-replacement.txt", archive: "transition-leading-replacement.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "between-edits-conflict-A", working: "between-edits-conflict.txt", archive: "between-edits-conflict.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "between-edits-conflict-E", working: "between-edits-conflict.txt", archive: "between-edits-conflict.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "between-edits-conflict-write", working: "between-edits-conflict.txt", archive: "between-edits-conflict.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "between-edits-clean-A", working: "between-edits-clean.txt", archive: "between-edits-clean.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "between-edits-clean-E", working: "between-edits-clean.txt", archive: "between-edits-clean.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "between-edits-clean-write", working: "between-edits-clean.txt", archive: "between-edits-clean.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "between-edits-new-line-E", working: "between-edits-new-line.txt", archive: "between-edits-new-line.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "between-edits-following-copy-A", working: "between-edits-following-copy.txt", archive: "between-edits-following-copy.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "edit-boundary-repeat-A", working: "edit-boundary-repeat.txt", archive: "edit-boundary-repeat.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "edit-boundary-repeat-E", working: "edit-boundary-repeat.txt", archive: "edit-boundary-repeat.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "edit-boundary-repeat-write", working: "edit-boundary-repeat.txt", archive: "edit-boundary-repeat.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "edit-boundary-delete-A", working: "edit-boundary-delete.txt", archive: "edit-boundary-delete.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "edit-boundary-delete-E", working: "edit-boundary-delete.txt", archive: "edit-boundary-delete.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "edit-boundary-delete-write", working: "edit-boundary-delete.txt", archive: "edit-boundary-delete.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "edit-boundary-distinct-E", working: "edit-boundary-distinct.txt", archive: "edit-boundary-distinct.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "edit-boundary-different-insertion-E", working: "edit-boundary-different-insertion.txt", archive: "edit-boundary-different-insertion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-edit-final-deletion-A", working: "run-edit-final-deletion.txt", archive: "run-edit-final-deletion.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "run-edit-final-deletion-E", working: "run-edit-final-deletion.txt", archive: "run-edit-final-deletion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-edit-final-deletion-write", working: "run-edit-final-deletion.txt", archive: "run-edit-final-deletion.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "run-edit-paired-replacements-A", working: "run-edit-paired-replacements.txt", archive: "run-edit-paired-replacements.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "run-edit-paired-replacements-E", working: "run-edit-paired-replacements.txt", archive: "run-edit-paired-replacements.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-edit-paired-replacements-write", working: "run-edit-paired-replacements.txt", archive: "run-edit-paired-replacements.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "run-edit-earlier-replacement-E", working: "run-edit-earlier-replacement.txt", archive: "run-edit-earlier-replacement.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "run-edit-unbalanced-context-E", working: "run-edit-unbalanced-context.txt", archive: "run-edit-unbalanced-context.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-replacement-A", working: "across-insertion-replacement.txt", archive: "across-insertion-replacement.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "across-insertion-replacement-E", working: "across-insertion-replacement.txt", archive: "across-insertion-replacement.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-replacement-write", working: "across-insertion-replacement.txt", archive: "across-insertion-replacement.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "across-insertion-deletion-A", working: "across-insertion-deletion.txt", archive: "across-insertion-deletion.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "across-insertion-deletion-E", working: "across-insertion-deletion.txt", archive: "across-insertion-deletion.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-deletion-write", working: "across-insertion-deletion.txt", archive: "across-insertion-deletion.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "across-insertion-two-lines-A", working: "across-insertion-two-lines.txt", archive: "across-insertion-two-lines.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "across-insertion-two-lines-E", working: "across-insertion-two-lines.txt", archive: "across-insertion-two-lines.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-two-lines-write", working: "across-insertion-two-lines.txt", archive: "across-insertion-two-lines.rcs", args: []string{"-q", "-E", "-r1.1", "-r1.2"}, write: true},
		{name: "across-insertion-shared-A", working: "across-insertion-shared.txt", archive: "across-insertion-shared.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "across-insertion-shared-E", working: "across-insertion-shared.txt", archive: "across-insertion-shared.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-balanced-A", working: "across-insertion-balanced.txt", archive: "across-insertion-balanced.rcs", args: []string{"-q", "-A", "-p1.1"}},
		{name: "across-insertion-balanced-E", working: "across-insertion-balanced.txt", archive: "across-insertion-balanced.rcs", args: []string{"-q", "-E", "-p1.1"}},
		{name: "across-insertion-distinct-E", working: "across-insertion-distinct.txt", archive: "across-insertion-distinct.rcs", args: []string{"-q", "-E", "-p1.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{}
			archive := "work/input.txt,v"
			archiveFixture := "input.rcs"
			switch tc.archive {
			case "rcsdir":
				archive = "work/RCS/input.txt,v"
			default:
				if strings.HasSuffix(tc.archive, ".rcs") {
					archiveFixture = tc.archive
				}
			}
			var originalArchive, originalWorking []byte
			if tc.archive != "missing" {
				originalArchive = ar.MustBytes(t, archiveFixture)
				files[archive] = &fstest.MapFile{Data: originalArchive, Mode: 0o600}
			}
			var originalPerm os.FileMode
			if tc.working != "" {
				originalWorking = ar.MustBytes(t, tc.working)
				originalPerm = 0o600
				if tc.readOnly {
					originalPerm = 0o444
				}
				files["work/input.txt"] = &fstest.MapFile{Data: originalWorking, Mode: originalPerm}
			}
			mem := cli.NewMemFS(files)
			args := append([]string{"merge"}, tc.args...)
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(
				append(args, "input.txt"),
				&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
			)
			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := ar.OptionalBytes(tc.name + ".out"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			wantErr := ar.OptionalBytes(tc.name + ".err")
			if tc.bad {
				if len(wantErr) != 0 && stderr.Len() == 0 {
					t.Error("expected a diagnostic for the failed merge")
				}
			} else if !bytes.Equal(stderr.Bytes(), wantErr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
			wantWorking := originalWorking
			if tc.write {
				wantWorking = ar.MustBytes(t, tc.name+".working")
			}
			if tc.working != "" {
				info, err := mem.Stat("work/input.txt")
				if err != nil || info.Mode().Perm() != originalPerm {
					t.Errorf("merge changed working file permissions: %v", err)
				}
			}
			assertDiffMemFile(t, mem, archive, originalArchive, tc.archive != "missing")
			assertDiffMemFile(t, mem, "work/input.txt", wantWorking, tc.working != "")
			for name := range mem.Files {
				if strings.Contains(name, ".gorcs-") {
					t.Errorf("staged merge file left behind: %s", name)
				}
			}
		})
	}
}
