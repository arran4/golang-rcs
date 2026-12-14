package main

import (
	"bytes"
	"encoding/json"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
)

func TestJSONCommandsInjectedStdio(t *testing.T) {
	archive := rcs.NewFile().String()

	var encoded, toErr bytes.Buffer
	if status := generatedRunWithRuntime([]string{"to-json", "-"}, &cli.Runtime{
		Stdin:  bytes.NewBufferString(archive),
		Stdout: &encoded,
		Stderr: &toErr,
	}); status != 0 {
		t.Fatalf("gorcs to-json exited %d: %s", status, toErr.String())
	}
	if !json.Valid(encoded.Bytes()) {
		t.Fatalf("gorcs to-json wrote invalid JSON: %q", encoded.String())
	}

	var decoded, fromErr bytes.Buffer
	if status := generatedRunWithRuntime([]string{"from-json", "-"}, &cli.Runtime{
		Stdin:  bytes.NewReader(encoded.Bytes()),
		Stdout: &decoded,
		Stderr: &fromErr,
	}); status != 0 {
		t.Fatalf("gorcs from-json exited %d: %s", status, fromErr.String())
	}
	if decoded.String() != archive {
		t.Errorf("decoded archive = %q, want %q", decoded.String(), archive)
	}
}
