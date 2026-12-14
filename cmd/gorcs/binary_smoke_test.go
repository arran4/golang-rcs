package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	rcs "github.com/arran4/golang-rcs"
)

var (
	smokeBinaryOnce sync.Once
	smokeBinaryPath string
	smokeBinaryErr  error
)

func buildSmokeBinary(t *testing.T, dir string) string {
	t.Helper()
	smokeBinaryOnce.Do(func() {
		// Built once for genuine process entrypoint/exit-status/pipe smoke checks.
		out := filepath.Join(dir, "gorcs.exe")
		cmd := exec.Command("go", "build", "-o", out, ".")
		if log, err := cmd.CombinedOutput(); err != nil {
			smokeBinaryErr = errors.New(string(log))
			return
		}
		smokeBinaryPath = out
	})
	if smokeBinaryErr != nil {
		t.Fatalf("build gorcs binary: %v", smokeBinaryErr)
	}
	return smokeBinaryPath
}

func TestBinaryEntrypointSmoke(t *testing.T) {
	binary := buildSmokeBinary(t, t.TempDir())

	t.Run("exit statuses and root delimiter", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			args   []string
			status int
			want   string
		}{
			{name: "version", args: []string{"version"}, status: 0, want: "Version:"},
			{name: "delimited version", args: []string{"--", "version"}, status: 0, want: "Version:"},
			{name: "invalid root flag", args: []string{"--unknown"}, status: 2, want: "unknown flag"},
			{name: "unknown command", args: []string{"unknown"}, status: 1, want: "unknown command"},
			{name: "invalid subcommand flag", args: []string{"format", "--unknown"}, status: 1, want: "unknown flag"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				cmd := exec.Command(binary, tc.args...)
				cmd.Stdout = &stdout
				cmd.Stderr = &stderr
				err := cmd.Run()
				got := 0
				if err != nil {
					var exitErr *exec.ExitError
					if !errors.As(err, &exitErr) {
						t.Fatalf("exec failed: %v", err)
					}
					got = exitErr.ExitCode()
				}
				if got != tc.status {
					t.Fatalf("exit status = %d, want %d (stdout=%q stderr=%q)", got, tc.status, stdout.String(), stderr.String())
				}
				if !strings.Contains(stdout.String()+stderr.String(), tc.want) {
					t.Errorf("output missing %q: stdout=%q stderr=%q", tc.want, stdout.String(), stderr.String())
				}
			})
		}
	})

	t.Run("process stdio json round trip", func(t *testing.T) {
		archive := rcs.NewFile().String()
		toJSON := exec.Command(binary, "to-json", "-")
		toJSON.Stdin = bytes.NewBufferString(archive)
		encoded, err := toJSON.Output()
		if err != nil {
			t.Fatalf("gorcs to-json: %v", err)
		}
		if !json.Valid(encoded) {
			t.Fatalf("gorcs to-json wrote invalid JSON: %q", encoded)
		}

		fromJSON := exec.Command(binary, "from-json", "-")
		fromJSON.Stdin = bytes.NewReader(encoded)
		decoded, err := fromJSON.Output()
		if err != nil {
			t.Fatalf("gorcs from-json: %v", err)
		}
		if string(decoded) != archive {
			t.Errorf("decoded archive = %q, want %q", decoded, archive)
		}
	})
}
