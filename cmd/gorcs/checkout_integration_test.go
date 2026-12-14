package main

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-force.txtar
var checkoutForceFixture []byte

func TestCheckoutCommand(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutForceFixture)
	if err != nil {
		t.Fatal(err)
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
	run := func(args ...string) ([]byte, int) {
		t.Helper()
		var out bytes.Buffer
		code := generatedRunWithRuntime(args, &cli.Runtime{Dir: dir, Stdout: &out, Stderr: &out})
		return out.Bytes(), code
	}
	write(archive, ar.MustBytes(t, "input.rcs"))
	write(working, ar.MustBytes(t, "modified.txt"))

	t.Run("requires force and leaves both files intact", func(t *testing.T) {
		out, code := run("co", "-q", "-l1.2", "-wtester", "input.txt")
		if code == 0 || !strings.Contains(string(out), "writable") {
			t.Fatalf("checkout unexpectedly accepted existing working file: status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "modified.txt"))
		assertBytes(archive, ar.MustBytes(t, "input.rcs"))
	})
	t.Run("invalid attached revision leaves both files intact", func(t *testing.T) {
		out, code := run("co", "-q", "-f9.9", "input.txt")
		if code == 0 || !strings.Contains(string(out), "9.9") {
			t.Fatalf("checkout error for a missing revision: status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "modified.txt"))
		assertBytes(archive, ar.MustBytes(t, "input.rcs"))
	})
	t.Run("force selects an attached revision", func(t *testing.T) {
		if out, code := run("co", "-q", "-f1.1", "input.txt"); code != 0 {
			t.Fatalf("checkout status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "force-revision.txt"))
		assertBytes(archive, ar.MustBytes(t, "input.rcs"))
		if err := os.Chmod(working, 0600); err != nil {
			t.Fatal(err)
		}
		write(working, ar.MustBytes(t, "modified.txt"))
	})
	t.Run("long force remains a boolean", func(t *testing.T) {
		if out, code := run("co", "-q", "--force=false", "input.txt"); code == 0 || !strings.Contains(string(out), "writable") {
			t.Fatalf("checkout accepted the writable destination: status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "modified.txt"))
		assertBytes(archive, ar.MustBytes(t, "input.rcs"))
	})
	t.Run("forced alias resolves symbol and expands keywords", func(t *testing.T) {
		if out, code := run("checkout", "-q", "-f", "-r", "REL", "input.txt"); code != 0 {
			t.Fatalf("checkout status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "forced.txt"))
		assertBytes(archive, ar.MustBytes(t, "input.rcs"))
		info, err := os.Stat(working)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0200 != 0 {
			t.Errorf("checkout without locking left the working file writable")
		}
	})
	t.Run("print bypasses working file replacement", func(t *testing.T) {
		out, code := run("co", "-q", "-p1.1", "-kk", archive)
		if code != 0 || !bytes.Equal(out, ar.MustBytes(t, "printed.txt")) {
			t.Fatalf("printed = %q, status=%d, want %q", out, code, ar.MustBytes(t, "printed.txt"))
		}
		assertBytes(working, ar.MustBytes(t, "forced.txt"))
	})
	t.Run("lock replacement preserves archive mode", func(t *testing.T) {
		info, err := os.Stat(archive)
		if err != nil {
			t.Fatal(err)
		}
		if out, code := run("co", "-q", "-l", "-wtester", archive, working); code != 0 {
			t.Fatalf("co with lock status=%d, %s", code, out)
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
		assertBytes(working, ar.MustBytes(t, "forced.txt"))
	})
	t.Run("force cannot steal a lock", func(t *testing.T) {
		saved, err := os.ReadFile(archive)
		if err != nil {
			t.Fatal(err)
		}
		out, code := run("co", "-q", "-f", "-l1.2", "-wother", "input.txt")
		if code == 0 || !strings.Contains(string(out), "already locked by tester") {
			t.Fatalf("co accepted a competing lock: status=%d, %s", code, out)
		}
		assertBytes(archive, saved)
		assertBytes(working, ar.MustBytes(t, "forced.txt"))
	})
	t.Run("new checkout retains read-only mode", func(t *testing.T) {
		if err := os.Remove(working); err != nil {
			t.Fatal(err)
		}
		if out, code := run("co", "-q", "-wother", "input.txt"); code != 0 {
			t.Fatalf("new checkout status=%d, %s", code, out)
		}
		assertBytes(working, ar.MustBytes(t, "forced.txt"))
		info, err := os.Stat(working)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0200 != 0 {
			t.Error("new working file is writable without a lock")
		}
	})
}
