package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	rcs "github.com/arran4/golang-rcs"
)

func TestJSONCommandsProcessStdio(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gorcs.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if log, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build gorcs: %v\n%s", err, log)
	}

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
}
