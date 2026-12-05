package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkin-revision-1-0.txtar
var checkinRevision10Fixture []byte

func TestCheckinRevision10(t *testing.T) {
	parts := make(map[string][]byte)
	for _, entry := range txtar.Parse(checkinRevision10Fixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("missing fixture %s", name)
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

	rev10 := fixture(t, "rev1.0.base64")
	rev11 := fixture(t, "rev1.1.base64")
	nativeInitArchive := fixture(t, "after-init.rcs.base64")

	t.Run("native-1.0-archive-append-1.1", func(t *testing.T) {
		dir := t.TempDir()
		working := filepath.Join(dir, "input.txt")
		archive := working + ",v"
		if err := os.WriteFile(archive, nativeInitArchive, 0444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(archive, 0644) })
		if err := os.WriteFile(working, rev11, 0644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "ci", "-q", "-u", "-mfollow-up 1.1", "-wtester", "-d2026/01/03 03:04:05", "input.txt")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ci -u on native 1.0 archive failed: %v\n%s", err, out)
		}
		for _, tc := range []struct {
			rev  string
			want []byte
		}{
			{rev: "1.0", want: rev10},
			{rev: "1.1", want: rev11},
		} {
			_ = os.Chmod(working, 0644)
			_ = os.Remove(working)
			co := exec.Command(binary, "co", "-q", "-r"+tc.rev, "input.txt")
			co.Dir = dir
			if out, err := co.CombinedOutput(); err != nil {
				t.Fatalf("co -r%s: %v\n%s", tc.rev, err, out)
			}
			out, err := os.ReadFile(working)
			if err != nil {
				t.Fatalf("read checked out %s: %v", tc.rev, err)
			}
			if !bytes.Equal(out, tc.want) {
				t.Errorf("co -r%s = %q, want %q", tc.rev, out, tc.want)
			}
		}
	})

	t.Run("gorcs-init-1.0-append-1.1", func(t *testing.T) {
		dir := t.TempDir()
		working := filepath.Join(dir, "input.txt")
		if err := os.WriteFile(working, rev10, 0644); err != nil {
			t.Fatal(err)
		}
		initCmd := exec.Command(binary, "ci", "-q", "-l", "-r1.0", "-minitial 1.0", "-wtester", "-d2026/01/02 03:04:05", "input.txt")
		initCmd.Dir = dir
		if out, err := initCmd.CombinedOutput(); err != nil {
			t.Fatalf("ci -l -r1.0 failed: %v\n%s", err, out)
		}
		if err := os.WriteFile(working, rev11, 0644); err != nil {
			t.Fatal(err)
		}
		secondCmd := exec.Command(binary, "ci", "-q", "-u", "-mfollow-up 1.1", "-wtester", "-d2026/01/03 03:04:05", "input.txt")
		secondCmd.Dir = dir
		if out, err := secondCmd.CombinedOutput(); err != nil {
			t.Fatalf("ci -u after 1.0 failed: %v\n%s", err, out)
		}
		for _, tc := range []struct {
			rev  string
			want []byte
		}{
			{rev: "1.0", want: rev10},
			{rev: "1.1", want: rev11},
		} {
			_ = os.Chmod(working, 0644)
			_ = os.Remove(working)
			co := exec.Command(binary, "co", "-q", "-r"+tc.rev, "input.txt")
			co.Dir = dir
			if out, err := co.CombinedOutput(); err != nil {
				t.Fatalf("co -r%s: %v\n%s", tc.rev, err, out)
			}
			out, err := os.ReadFile(working)
			if err != nil {
				t.Fatalf("read checked out %s: %v", tc.rev, err)
			}
			if !bytes.Equal(out, tc.want) {
				t.Errorf("co -r%s = %q, want %q", tc.rev, out, tc.want)
			}
		}
	})
}
