// Integration tests that exercise the `ci` / `checkin` command through the
// generated command dispatcher with injectable Runtime/FS dependencies.
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
)

func runCheckinWithRuntime(t *testing.T, rt *cli.Runtime, command string, args ...string) int {
	t.Helper()
	return generatedRunWithRuntime(append([]string{command}, args...), rt)
}

func parseArchiveBytes(t *testing.T, data []byte) *rcs.File {
	t.Helper()
	parsed, err := rcs.ParseFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse archive: %v", err)
	}
	return parsed
}

func TestCiIntegration_InitialCheckin(t *testing.T) {
	for _, command := range []string{"ci", "checkin"} {
		t.Run(command, func(t *testing.T) {
			mem := cli.NewMemFS(fstest.MapFS{
				"work/file.txt": &fstest.MapFile{Data: []byte("hello\n"), Mode: 0o644},
			})
			var stdout, stderr bytes.Buffer
			if status := runCheckinWithRuntime(t, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}, command, "-l", "-w", "tester", "-m", "initial", "file.txt"); status != 0 {
				t.Fatalf("ci initial status=%d stderr=%q", status, stderr.String())
			}

			archiveBytes, err := mem.ReadFile("work/file.txt,v")
			if err != nil {
				t.Fatal(err)
			}
			archive := parseArchiveBytes(t, archiveBytes)
			if archive.Head != "1.1" {
				t.Errorf("head = %q, want 1.1", archive.Head)
			}
			v, err := archive.Checkout("tester", rcs.WithRevision("1.1"))
			if err != nil {
				t.Fatalf("checkout 1.1: %v", err)
			}
			if v.Content != "hello\n" {
				t.Errorf("1.1 content = %q, want %q", v.Content, "hello\n")
			}
		})
	}
}

func TestCiIntegration_SecondRevision(t *testing.T) {
	mem := cli.NewMemFS(fstest.MapFS{
		"work/file.txt": &fstest.MapFile{Data: []byte("one\n"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	rt := &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}

	if status := runCheckinWithRuntime(t, rt, "ci", "-l", "-w", "tester", "-m", "v1", "file.txt"); status != 0 {
		t.Fatalf("ci v1 status=%d stderr=%q", status, stderr.String())
	}
	mem.Files["work/file.txt"] = &fstest.MapFile{Data: []byte("one\ntwo\n"), Mode: 0o644}
	if status := runCheckinWithRuntime(t, rt, "ci", "-l", "-w", "tester", "-m", "v2", "file.txt"); status != 0 {
		t.Fatalf("ci v2 status=%d stderr=%q", status, stderr.String())
	}

	archiveBytes, err := mem.ReadFile("work/file.txt,v")
	if err != nil {
		t.Fatal(err)
	}
	archive := parseArchiveBytes(t, archiveBytes)
	if archive.Head != "1.2" {
		t.Errorf("head = %q, want 1.2", archive.Head)
	}
	if len(archive.RevisionHeads) != 2 {
		t.Fatalf("revision count = %d, want 2", len(archive.RevisionHeads))
	}
	head, err := archive.Checkout("tester", rcs.WithRevision("1.2"))
	if err != nil {
		t.Fatalf("checkout 1.2: %v", err)
	}
	if head.Content != "one\ntwo\n" {
		t.Errorf("1.2 content = %q, want %q", head.Content, "one\ntwo\n")
	}
	prev, err := archive.Checkout("tester", rcs.WithRevision("1.1"))
	if err != nil {
		t.Fatalf("checkout 1.1: %v", err)
	}
	if prev.Content != "one\n" {
		t.Errorf("1.1 content = %q, want %q", prev.Content, "one\n")
	}
}

func TestCiIntegration_LockDisposition(t *testing.T) {
	mem := cli.NewMemFS(fstest.MapFS{
		"work/file.txt": &fstest.MapFile{Data: []byte("x\n"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	if status := runCheckinWithRuntime(t, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}, "ci", "-l", "-w", "tester", "-m", "m", "file.txt"); status != 0 {
		t.Fatalf("ci -l status=%d stderr=%q", status, stderr.String())
	}
	info, err := mem.Stat("work/file.txt")
	if err != nil {
		t.Fatalf("working file should be kept with -l: %v", err)
	}
	if info.Mode().Perm()&0o200 == 0 {
		t.Errorf("working file mode = %o, want writable with -l", info.Mode().Perm())
	}
}

func TestCiIntegration_UnlockDisposition(t *testing.T) {
	mem := cli.NewMemFS(fstest.MapFS{
		"work/file.txt": &fstest.MapFile{Data: []byte("x\n"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	if status := runCheckinWithRuntime(t, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}, "ci", "-u", "-w", "tester", "-m", "m", "file.txt"); status != 0 {
		t.Fatalf("ci -u status=%d stderr=%q", status, stderr.String())
	}
	info, err := mem.Stat("work/file.txt")
	if err != nil {
		t.Fatalf("working file should be kept with -u: %v", err)
	}
	if info.Mode().Perm()&0o200 != 0 {
		t.Errorf("working file mode = %o, want read-only with -u", info.Mode().Perm())
	}
}

func TestCiIntegration_RemoveDisposition(t *testing.T) {
	mem := cli.NewMemFS(fstest.MapFS{
		"work/file.txt": &fstest.MapFile{Data: []byte("x\n"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	if status := runCheckinWithRuntime(t, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}, "ci", "-w", "tester", "-m", "m", "file.txt"); status != 0 {
		t.Fatalf("ci (remove) status=%d stderr=%q", status, stderr.String())
	}
	if _, err := mem.Stat("work/file.txt"); !os.IsNotExist(err) {
		t.Errorf("working file should be removed without -l/-u, stat err = %v", err)
	}
	archiveBytes, err := mem.ReadFile("work/file.txt,v")
	if err != nil {
		t.Fatal(err)
	}
	parseArchiveBytes(t, archiveBytes)
}

func TestCiIntegration_ForceUnchanged(t *testing.T) {
	mem := cli.NewMemFS(fstest.MapFS{
		"work/file.txt": &fstest.MapFile{Data: []byte("same\n"), Mode: 0o644},
	})
	var stdout, stderr bytes.Buffer
	rt := &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}

	if status := runCheckinWithRuntime(t, rt, "ci", "-l", "-w", "tester", "-m", "v1", "file.txt"); status != 0 {
		t.Fatalf("ci v1 status=%d stderr=%q", status, stderr.String())
	}
	if status := runCheckinWithRuntime(t, rt, "ci", "-l", "-f", "-w", "tester", "-m", "v2", "file.txt"); status != 0 {
		t.Fatalf("ci -f unchanged status=%d stderr=%q", status, stderr.String())
	}
	archiveBytes, err := mem.ReadFile("work/file.txt,v")
	if err != nil {
		t.Fatal(err)
	}
	archive := parseArchiveBytes(t, archiveBytes)
	if archive.Head != "1.2" {
		t.Errorf("head = %q, want 1.2 after forced checkin", archive.Head)
	}
}

func TestCiIntegration_PreservesExecutableMode(t *testing.T) {
	dir := t.TempDir()
	wf := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(wf, []byte("echo hi\n"), 0755); err != nil {
		t.Fatalf("write working file: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if status := runCheckinWithRuntime(t, &cli.Runtime{Stdout: &stdout, Stderr: &stderr}, "ci", "-u", "-w", "tester", "-m", "m", wf); status != 0 {
		t.Fatalf("ci -u status=%d stderr=%q", status, stderr.String())
	}
	archInfo, err := os.Stat(wf + ",v")
	if err != nil {
		t.Fatalf("stat archive: %v", err)
	}
	want := os.FileMode(0555)
	if runtime.GOOS == "windows" {
		want = 0444
	}
	if got := archInfo.Mode().Perm(); got != want {
		t.Errorf("archive mode = %o, want %04o", got, want)
	}
	wfInfo, err := os.Stat(wf)
	if err != nil {
		t.Fatalf("stat working file: %v", err)
	}
	if got := wfInfo.Mode().Perm(); got != want {
		t.Errorf("working file mode = %o, want %04o", got, want)
	}
}

func TestCiIntegration_ConflictingFlags(t *testing.T) {
	for _, command := range []string{"ci", "checkin"} {
		t.Run(command, func(t *testing.T) {
			mem := cli.NewMemFS(fstest.MapFS{
				"work/file.txt": &fstest.MapFile{Data: []byte("x\n"), Mode: 0o644},
			})
			var stdout, stderr bytes.Buffer
			if status := runCheckinWithRuntime(t, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}, command, "-l", "-u", "-w", "tester", "-m", "m", "file.txt"); status == 0 {
				t.Fatal("expected non-zero status when both -l and -u are given")
			}
			if _, statErr := mem.Stat("work/file.txt,v"); !os.IsNotExist(statErr) {
				t.Errorf("archive should not be created on conflicting flags, stat err = %v", statErr)
			}
		})
	}
}
