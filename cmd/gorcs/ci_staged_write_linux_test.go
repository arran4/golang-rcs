//go:build linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCiStagedWritePreservesArchiveOnSizeLimit(t *testing.T) {
	if os.Getenv("GORCS_CI_RLIMIT_CHILD") == "1" {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1024, Max: 1024}); err != nil {
			t.Fatalf("setrlimit: %v", err)
		}
		binary := os.Getenv("GORCS_CI_RLIMIT_BIN")
		dir := os.Getenv("GORCS_CI_RLIMIT_DIR")
		cmd := exec.Command(binary, "ci", "-u", "-wtester", "-moverflow", "input.txt")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected ci -u under RLIMIT_FSIZE=1024 to fail, output:\n%s", out)
		}
		return
	}

	binary := filepath.Join(t.TempDir(), "gorcs")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}

	dir := t.TempDir()
	working := filepath.Join(dir, "input.txt")
	archive := working + ",v"
	if err := os.WriteFile(working, []byte("initial\n"), 0644); err != nil {
		t.Fatal(err)
	}
	initCmd := exec.Command(binary, "ci", "-q", "-l", "-wtester", "-minit", "input.txt")
	initCmd.Dir = dir
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("initial ci -l: %v\n%s", err, out)
	}
	originalArchive, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	archiveInfo, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	wantArchMode := archiveInfo.Mode().Perm()

	large := bytes.Repeat([]byte("0123456789abcdef"), 1024) // 16 KiB
	if err := os.WriteFile(working, large, 0644); err != nil {
		t.Fatal(err)
	}

	child := exec.Command(os.Args[0], "-test.run=^TestCiStagedWritePreservesArchiveOnSizeLimit$")
	child.Env = append(os.Environ(),
		"GORCS_CI_RLIMIT_CHILD=1",
		"GORCS_CI_RLIMIT_BIN="+binary,
		"GORCS_CI_RLIMIT_DIR="+dir,
	)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("rlimit child failed: %v\n%s", err, out)
	}

	gotArchive, err := os.ReadFile(archive)
	if err != nil {
		t.Fatalf("read archive after failed ci: %v", err)
	}
	if !bytes.Equal(gotArchive, originalArchive) {
		t.Fatalf("archive modified on write failure: len=%d want=%d", len(gotArchive), len(originalArchive))
	}
	gotInfo, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if gotInfo.Mode().Perm() != wantArchMode {
		t.Errorf("archive mode = %04o, want %04o", gotInfo.Mode().Perm(), wantArchMode)
	}
	gotWorking, err := os.ReadFile(working)
	if err != nil {
		t.Fatalf("read working file after failed ci: %v", err)
	}
	if !bytes.Equal(gotWorking, large) {
		t.Errorf("working file changed on failed ci: len=%d want=%d", len(gotWorking), len(large))
	}
}
