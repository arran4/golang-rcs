//go:build linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/arran4/golang-rcs/internal/cli"
)

func TestCiStagedWritePreservesArchiveOnSizeLimit(t *testing.T) {
	if os.Getenv("GORCS_CI_RLIMIT_CHILD") == "1" {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1024, Max: 1024}); err != nil {
			t.Fatalf("setrlimit: %v", err)
		}
		dir := os.Getenv("GORCS_CI_RLIMIT_DIR")
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime(
			[]string{"ci", "-u", "-wtester", "-moverflow", "input.txt"},
			&cli.Runtime{Dir: dir, Stdout: &stdout, Stderr: &stderr},
		)
		if status == 0 {
			t.Fatalf("expected ci -u under RLIMIT_FSIZE=1024 to fail, stdout=%q stderr=%q", stdout.String(), stderr.String())
		}
		return
	}

	dir := t.TempDir()
	working := filepath.Join(dir, "input.txt")
	archive := working + ",v"
	if err := os.WriteFile(working, []byte("initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if status := generatedRunWithRuntime(
		[]string{"ci", "-q", "-l", "-wtester", "-minit", "input.txt"},
		&cli.Runtime{Dir: dir, Stdout: &stdout, Stderr: &stderr},
	); status != 0 {
		t.Fatalf("initial ci -l failed: status=%d stderr=%q", status, stderr.String())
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
	if err := os.WriteFile(working, large, 0o644); err != nil {
		t.Fatal(err)
	}

	child := exec.Command(os.Args[0], "-test.run=^TestCiStagedWritePreservesArchiveOnSizeLimit$")
	child.Env = append(os.Environ(),
		"GORCS_CI_RLIMIT_CHILD=1",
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
