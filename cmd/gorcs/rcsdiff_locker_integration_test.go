package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/rcsdiff-locker.txtar
var rcsDiffLockerFixture []byte

func TestDiffLockerCommand(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(rcsDiffLockerFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		if strings.HasSuffix(name, ".base64") {
			var err error
			data, err = base64.StdEncoding.DecodeString(string(data))
			if err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if log, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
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
			dir := t.TempDir()
			archivePath := filepath.Join(dir, "input.txt,v")
			originalArchive := fixture(t, tc.archive)
			if err := os.WriteFile(archivePath, originalArchive, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(archivePath, tc.archiveMode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = os.Chmod(archivePath, 0644)
			})
			workingPath := filepath.Join(dir, "input.txt")
			var originalWorking []byte
			if tc.working != "" {
				originalWorking = fixture(t, tc.working+".base64")
				if err := os.WriteFile(workingPath, originalWorking, 0600); err != nil {
					t.Fatal(err)
				}
				mtime := time.Date(2026, 1, 4, 5, 6, 7, 0, time.UTC)
				if err := os.Chtimes(workingPath, mtime, mtime); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(workingPath, tc.workingMode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					_ = os.Chmod(workingPath, 0644)
				})
			}

			args := append([]string{"diff"}, tc.args...)
			cmd := exec.Command(binary, args...)
			cmd.Dir = dir
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			status := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				status = exit.ExitCode()
			}
			wantStatus, err := strconv.Atoi(strings.TrimSpace(string(fixture(t, tc.name+".status"))))
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := fixture(t, tc.name+".out.base64"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			if wantErr := fixture(t, tc.name+".err.base64"); !bytes.Equal(stderr.Bytes(), wantErr) {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
			assertDiffFile(t, archivePath, originalArchive, true)
			assertDiffFile(t, workingPath, originalWorking, tc.working != "")
			if runtime.GOOS != "windows" {
				if info, err := os.Stat(archivePath); err != nil || info.Mode().Perm() != tc.archiveMode {
					t.Errorf("archive mode changed: got %v, err=%v, want %04o", info, err, tc.archiveMode)
				}
				if tc.working != "" {
					if info, err := os.Stat(workingPath); err != nil || info.Mode().Perm() != tc.workingMode {
						t.Errorf("working mode changed: got %v, err=%v, want %04o", info, err, tc.workingMode)
					}
				}
			}
		})
	}
}
