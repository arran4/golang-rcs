package main

import (
	"bytes"
	_ "embed"
	"os"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/rcsdiff-locker.txtar
var rcsDiffLockerFixture []byte

func TestDiffLockerCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(rcsDiffLockerFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		archive      string
		archiveMode  os.FileMode
		working      string
		workingMode  os.FileMode
		args         []string
		unixModeOnly bool
	}{
		{name: "locked-unchanged", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "locked-edited", archive: "default.rcs", archiveMode: 0444, working: "edited-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "locked-explicit-kkv", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "-kkv", "input.txt"}},
		{name: "locked-single-rev", archive: "locked-1.1.rcs", archiveMode: 0444, working: "locked-1.1.txt", workingMode: 0644, args: []string{"-qu", "-r1.1", "input.txt"}},
		{name: "locked-mode-0444", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0444, args: []string{"-qu", "input.txt"}},
		{name: "locked-mode-0600", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0600, args: []string{"-qu", "input.txt"}, unixModeOnly: true},
		{name: "locked-mode-0666", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0666, args: []string{"-qu", "input.txt"}, unixModeOnly: true},
		{name: "locked-exec-0555-0755", archive: "default.rcs", archiveMode: 0555, working: "locked-head.txt", workingMode: 0755, args: []string{"-qu", "input.txt"}, unixModeOnly: true},
		{name: "locked-exec-0555-0644", archive: "default.rcs", archiveMode: 0555, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}, unixModeOnly: true},
		{name: "explicit-archive-kv", archive: "explicit-kv.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "nondefault-archive-kk", archive: "mode-kk.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "nondefault-archive-ko", archive: "mode-ko.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "nondefault-archive-kv", archive: "mode-kv.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "input.txt"}},
		{name: "pair-with-working", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "-r1.1", "-r1.2", "input.txt"}},
		{name: "pair-archive-only", archive: "default.rcs", archiveMode: 0444, args: []string{"-qu", "-r1.1", "-r1.2", "input.txt,v"}},
		{name: "pair-same-locked", archive: "default.rcs", archiveMode: 0444, working: "locked-head.txt", workingMode: 0644, args: []string{"-qu", "-r1.2", "-r1.2", "input.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.unixModeOnly && runtime.GOOS == "windows" {
				t.Skip("Windows does not distinguish Unix group/other or execute permission bits")
			}
			originalArchive := ar.MustBytes(t, tc.archive)
			files := fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: originalArchive, Mode: tc.archiveMode},
			}
			var originalWorking []byte
			if tc.working != "" {
				originalWorking = ar.MustBytes(t, tc.working)
				files["work/input.txt"] = &fstest.MapFile{
					Data:    originalWorking,
					Mode:    tc.workingMode,
					ModTime: time.Date(2026, 1, 4, 5, 6, 7, 0, time.UTC),
				}
			}
			mem := cli.NewMemFS(files)
			args := append([]string{"diff"}, tc.args...)
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(args, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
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
			if wantErr := ar.OptionalBytes(tc.name + ".err"); !bytes.Equal(stderr.Bytes(), wantErr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
			assertDiffMemFile(t, mem, "work/input.txt,v", originalArchive, true)
			assertDiffMemFile(t, mem, "work/input.txt", originalWorking, tc.working != "")
			if info, err := mem.Stat("work/input.txt,v"); err != nil || info.Mode().Perm() != tc.archiveMode {
				t.Errorf("archive mode changed: got %v, err=%v, want %04o", info, err, tc.archiveMode)
			}
			if tc.working != "" {
				if info, err := mem.Stat("work/input.txt"); err != nil || info.Mode().Perm() != tc.workingMode {
					t.Errorf("working mode changed: got %v, err=%v, want %04o", info, err, tc.workingMode)
				}
			}
		})
	}
}
