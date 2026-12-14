package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootInvocationCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		status int
		output string
	}{
		{"root option error", []string{"--unknown"}, 2, "unknown flag"},
		{"unknown command", []string{"unknown"}, 1, "unknown command"},
		{"child option error", []string{"format", "--unknown"}, 1, "unknown flag"},
		{"delimited command", []string{"--", "version"}, 0, "Version:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := generatedRunWithStreams(tc.args, &stdout, &stderr); got != tc.status {
				t.Fatalf("status = %d, want %d, stderr = %q", got, tc.status, stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), tc.output) {
				t.Errorf("stdout = %q, stderr = %q, want %q", stdout.String(), stderr.String(), tc.output)
			}
		})
	}
}
