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

	"golang.org/x/tools/txtar"
)

//go:embed testdata/merge-read-inputs.txtar
var mergeReadInputsFixture []byte

func TestMergeReadInputs(t *testing.T) {
	parts := map[string][]byte{}
	for _, entry := range txtar.Parse(mergeReadInputsFixture).Files {
		parts[entry.Name] = entry.Data
	}
	fixture := func(t *testing.T, name string) []byte {
		t.Helper()
		data, ok := parts[name]
		if !ok {
			t.Fatalf("fixture is missing %s", name)
		}
		return data
	}
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, output)
	}
	equal := []string{"-rTIP", "-r1.9"}
	distinct := []string{"-rBASE", "-rTIP"}
	printDistinct := append([]string{"-p"}, distinct...)
	for _, tc := range []struct {
		name, shape string
		args        []string
		refuseWrite bool
	}{
		{name: "readonly-equal", shape: "readonly", args: equal},
		{name: "readonly-distinct", shape: "head-readonly", args: distinct},
		{name: "readonly-print", shape: "readonly", args: printDistinct},
		{name: "readonly-invalid", shape: "readonly", args: []string{"-rMISSING", "-rTIP"}},
		{name: "unreadable-equal", shape: "unreadable", args: equal},
		{name: "symlink-equal", shape: "symlink", args: equal},
		{name: "symlink-print", shape: "symlink", args: printDistinct},
		{name: "archive-hardlink-equal", shape: "hardlink", args: equal},
		{name: "archive-hardlink-print", shape: "hardlink", args: printDistinct},
		{name: "dangling-print", shape: "dangling", args: printDistinct},
		{name: "directory-print", shape: "directory", args: printDistinct},
		{name: "missing-print", shape: "missing", args: printDistinct},
		{name: "symlink-write", shape: "symlink", args: distinct, refuseWrite: true},
		{name: "archive-hardlink-write", shape: "hardlink", args: distinct, refuseWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			working := filepath.Join(dir, "input.txt")
			archive := working + ",v"
			archiveContents := fixture(t, "input.rcs")
			workingContents := fixture(t, "working.txt")
			write := func(path string, data []byte, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
			}
			link := func(err error) {
				t.Helper()
				if err != nil && runtime.GOOS == "windows" {
					t.Skipf("links unavailable: %v", err)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			write(archive, archiveContents, 0600)
			target := working
			switch tc.shape {
			case "readonly":
				write(working, workingContents, 0444)
			case "head-readonly":
				workingContents = fixture(t, "head.txt")
				write(working, workingContents, 0444)
			case "unreadable":
				write(working, workingContents, 0000)
				t.Cleanup(func() {
					if err := os.Chmod(working, 0600); err != nil {
						t.Error(err)
					}
					assertDiffFile(t, working, workingContents, true)
				})
				if _, err := os.ReadFile(working); !errors.Is(err, os.ErrPermission) {
					t.Skipf("working file remains readable: %v", err)
				}
				target = ""
			case "symlink":
				target = filepath.Join(dir, "target.txt")
				write(target, workingContents, 0600)
				link(os.Symlink("target.txt", working))
			case "hardlink":
				target, workingContents = archive, archiveContents
				link(os.Link(archive, working))
			case "dangling":
				target = ""
				link(os.Symlink("missing.txt", working))
			case "directory":
				target = ""
				if err := os.Mkdir(working, 0700); err != nil {
					t.Fatal(err)
				}
			case "missing":
				target = ""
			}

			beforeArchive := mergeInputInfo(t, archive)
			beforeWorking := mergeInputInfo(t, working)
			beforeTarget := mergeInputInfo(t, target)
			args := append([]string{"merge", "-q"}, tc.args...)
			child := exec.Command(binary, append(args, "input.txt")...)
			child.Dir = dir
			var stdout, stderr bytes.Buffer
			child.Stdout, child.Stderr = &stdout, &stderr
			status := 0
			if err := child.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				status = exit.ExitCode()
			}

			wantStatus := 2
			var wantOutput []byte
			if tc.refuseWrite {
				if !strings.Contains(stderr.String(), "refusing to replace") {
					t.Errorf("expected a replacement refusal, got %q", stderr.String())
				}
			} else {
				var err error
				wantStatus, err = strconv.Atoi(strings.TrimSpace(string(fixture(t, tc.name+".status"))))
				if err != nil {
					t.Fatal(err)
				}
				wantOutput, err = base64.StdEncoding.DecodeString(string(fixture(t, tc.name+".stdout.base64")))
				if err != nil {
					t.Fatal(err)
				}
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if !bytes.Equal(stdout.Bytes(), wantOutput) {
				t.Errorf("stdout = %q, want %q", stdout.String(), wantOutput)
			}
			assertMergeInputUnchanged(t, archive, beforeArchive)
			assertMergeInputUnchanged(t, working, beforeWorking)
			assertDiffFile(t, archive, archiveContents, true)
			if target != "" {
				assertMergeInputUnchanged(t, target, beforeTarget)
				assertDiffFile(t, target, workingContents, true)
			}
		})
	}
}

func mergeInputInfo(t *testing.T, path string) os.FileInfo {
	t.Helper()
	if path == "" {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return info
}

func assertMergeInputUnchanged(t *testing.T, path string, before os.FileInfo) {
	t.Helper()
	after := mergeInputInfo(t, path)
	if before == nil && after == nil {
		return
	}
	if before == nil || after == nil || !os.SameFile(before, after) ||
		before.Mode() != after.Mode() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		t.Errorf("merge changed %s", path)
	}
}
