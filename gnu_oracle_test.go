package rcs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func requireGNUOracle(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ci", "co", "rlog"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("RCS_ORACLE_REQUIRED") == "1" {
				t.Fatalf("required GNU RCS tool %s: %v", tool, err)
			}
			t.Skipf("GNU RCS tool %s is unavailable", tool)
		}
	}
}

func oracleCommand(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, stderr.String())
	}
	return string(out)
}

func TestGNUOracleGoCheckin(t *testing.T) {
	requireGNUOracle(t)
	dir := t.TempDir()
	revisions := []string{"", "one", "one\r\n", "literal $Id$ @\n", "first\n" + strings.Repeat("middle\n", 50) + "last", "changed\n" + strings.Repeat("middle\n", 50) + "end\n", ""}
	f := NewFile()
	for _, s := range revisions {
		if _, err := f.Checkin("alice", "revision", s, WithSetLock); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(dir, "sample,v")
	if err := os.WriteFile(archive, []byte(f.String()), 0600); err != nil {
		t.Fatal(err)
	}
	log := oracleCommand(t, dir, "rlog", "sample,v")
	for i, want := range revisions {
		rev := fmt.Sprintf("1.%d", i+1)
		found := false
		for _, line := range strings.Split(log, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "revision" && fields[1] == rev {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("rlog missing %s: %s", rev, log)
		}
		if got := oracleCommand(t, dir, "co", "-q", "-p"+rev, "-ko", "sample,v"); got != want {
			t.Fatalf("GNU checkout %s: got %q want %q", rev, got, want)
		}
	}
}

func TestGNUOracleExtendNativeArchive(t *testing.T) {
	requireGNUOracle(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "sample")
	revisions := []string{"initial @\n", "changed without final newline"}
	if err := os.WriteFile(path, []byte(revisions[0]), 0600); err != nil {
		t.Fatal(err)
	}
	oracleCommand(t, dir, "ci", "-q", "-u", "-t-description", "-minitial", "sample")
	oracleCommand(t, dir, "co", "-q", "-l", "-ko", "sample")
	if err := os.WriteFile(path, []byte(revisions[1]), 0600); err != nil {
		t.Fatal(err)
	}
	oracleCommand(t, dir, "ci", "-q", "-u", "-msecond", "sample")
	archive := filepath.Join(dir, "sample,v")
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseFile(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.ValidateTrunk(); err != nil {
		t.Fatal(err)
	}
	for i, want := range revisions {
		out, err := f.Checkout("", WithRevision(fmt.Sprintf("1.%d", i+1)))
		if err != nil || out.Content != want {
			t.Fatalf("native revision %d: %+v %v", i+1, out, err)
		}
	}
	if _, err := f.Checkout("alice", WithSetLock); err != nil {
		t.Fatal(err)
	}
	revisions = append(revisions, "Go extension\r\n")
	if _, err := f.Checkin("alice", "third", revisions[2]); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(archive, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, []byte(f.String()), 0600); err != nil {
		t.Fatal(err)
	}
	for i, want := range revisions {
		if got := oracleCommand(t, dir, "co", "-q", fmt.Sprintf("-p1.%d", i+1), "-ko", "sample,v"); got != want {
			t.Fatalf("extended revision %d: got %q want %q", i+1, got, want)
		}
	}
}
