package main

import (
	"bytes"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-force.txtar
var checkoutForceFixture []byte

func TestCheckoutCommand(t *testing.T) {
	fixture := make(map[string][]byte)
	for _, f := range txtar.Parse(checkoutForceFixture).Files {
		fixture[f.Name] = f.Data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, out)
	}
	dir := t.TempDir()
	rcsDir := filepath.Join(dir, "RCS")
	if err := os.Mkdir(rcsDir, 0700); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(rcsDir, "input.txt,v")
	working := filepath.Join(dir, "input.txt")
	write := func(path string, content []byte) {
		t.Helper()
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertBytes := func(path string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s = %q, want %q", path, got, want)
		}
	}
	run := func(args ...string) ([]byte, error) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Dir = dir
		return command.CombinedOutput()
	}
	write(archive, fixture["input.rcs"])
	write(working, fixture["modified.txt"])

	t.Run("requires force and leaves both files intact", func(t *testing.T) {
		out, err := run("co", "-q", "-l1.2", "-wtester", "input.txt")
		if err == nil || !strings.Contains(string(out), "writable") {
			t.Fatalf("checkout unexpectedly accepted existing working file: %v, %s", err, out)
		}
		assertBytes(working, fixture["modified.txt"])
		assertBytes(archive, fixture["input.rcs"])
	})
	t.Run("invalid attached revision leaves both files intact", func(t *testing.T) {
		out, err := run("co", "-q", "-f9.9", "input.txt")
		if err == nil || !strings.Contains(string(out), "9.9") {
			t.Fatalf("checkout error for a missing revision: %v, %s", err, out)
		}
		assertBytes(working, fixture["modified.txt"])
		assertBytes(archive, fixture["input.rcs"])
	})
	t.Run("force selects an attached revision", func(t *testing.T) {
		if out, err := run("co", "-q", "-f1.1", "input.txt"); err != nil {
			t.Fatalf("checkout: %v, %s", err, out)
		}
		assertBytes(working, fixture["force-revision.txt"])
		assertBytes(archive, fixture["input.rcs"])
		if err := os.Chmod(working, 0600); err != nil {
			t.Fatal(err)
		}
		write(working, fixture["modified.txt"])
	})
	t.Run("long force remains a boolean", func(t *testing.T) {
		if out, err := run("co", "-q", "--force=false", "input.txt"); err == nil || !strings.Contains(string(out), "writable") {
			t.Fatalf("checkout accepted the writable destination: %v, %s", err, out)
		}
		assertBytes(working, fixture["modified.txt"])
		assertBytes(archive, fixture["input.rcs"])
	})
	t.Run("forced alias resolves symbol and expands keywords", func(t *testing.T) {
		if out, err := run("checkout", "-q", "-f", "-r", "REL", "input.txt"); err != nil {
			t.Fatalf("checkout: %v, %s", err, out)
		}
		assertBytes(working, fixture["forced.txt"])
		assertBytes(archive, fixture["input.rcs"])
		info, err := os.Stat(working)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0200 != 0 {
			t.Errorf("checkout without locking left the working file writable")
		}
	})
	t.Run("print bypasses working file replacement", func(t *testing.T) {
		out, err := run("co", "-q", "-p1.1", "-kk", archive)
		if err != nil || !bytes.Equal(out, fixture["printed.txt"]) {
			t.Fatalf("printed = %q, %v, want %q", out, err, fixture["printed.txt"])
		}
		assertBytes(working, fixture["forced.txt"])
	})
	t.Run("lock replacement preserves archive mode", func(t *testing.T) {
		info, err := os.Stat(archive)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := run("co", "-q", "-l", "-wtester", archive, working); err != nil {
			t.Fatalf("co with lock: %v, %s", err, out)
		}
		saved, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := rcs.ParseFile(bytes.NewReader(saved))
		if err != nil {
			t.Fatal(err)
		}
		if parsed.LocksMap()["tester"] != "1.2" {
			t.Fatalf("archive locks = %v, want tester:1.2", parsed.Locks)
		}
		after, err := os.Stat(archive)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode().Perm() != info.Mode().Perm() {
			t.Errorf("archive mode = %o, want %o", after.Mode().Perm(), info.Mode().Perm())
		}
		assertBytes(working, fixture["forced.txt"])
	})
	t.Run("force cannot steal a lock", func(t *testing.T) {
		saved, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		out, err := run("co", "-q", "-f", "-l1.2", "-wother", "input.txt")
		if err == nil || !strings.Contains(string(out), "already locked by tester") {
			t.Fatalf("co accepted a competing lock: %v, %s", err, out)
		}
		assertBytes(archive, saved)
		assertBytes(working, fixture["forced.txt"])
	})
	t.Run("new checkout retains read-only mode", func(t *testing.T) {
		if err := os.Remove(working); err != nil {
			t.Fatal(err)
		}
		if out, err := run("co", "-q", "-wother", "input.txt"); err != nil {
			t.Fatalf("new checkout: %v, %s", err, out)
		}
		assertBytes(working, fixture["forced.txt"])
		info, err := os.Stat(working)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0200 != 0 {
			t.Error("new working file is writable without a lock")
		}
	})
}
