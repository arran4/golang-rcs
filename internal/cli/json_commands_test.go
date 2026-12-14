package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
)

func TestCircularJson(t *testing.T) {
	input := loadTestInput(t)
	parsedOriginal, err := rcs.ParseFile(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("parse original: %v", err)
	}

	// 1. ToJson logic
	jsonData, err := json.Marshal(parsedOriginal)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}

	// 2. FromJson logic
	var parsedNew rcs.File
	if err := json.Unmarshal(jsonData, &parsedNew); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}

	// 3. Compare structs
	if diff := cmp.Diff(parsedOriginal, &parsedNew); diff != "" {
		t.Errorf("Struct mismatch (-want +got):\n%s", diff)
	}

	// 4. Compare string representation
	originalString := parsedOriginal.String()
	newString := parsedNew.String()
	if diff := cmp.Diff(originalString, newString); diff != "" {
		t.Errorf("String representation mismatch (-want +got):\n%s", diff)
	}
}

func TestJsonCommandsStdIO(t *testing.T) {
	t.Parallel()
	var jsonOutput, archiveOutput bytes.Buffer
	if err := runToJSON(bytes.NewReader(truncatedDateTestFile), &jsonOutput, "", false, false, false, "-"); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(jsonOutput.Bytes()) {
		t.Fatalf("to-json returned invalid JSON: %q", jsonOutput.Bytes())
	}
	if err := runFromJSON(&jsonOutput, &archiveOutput, "", false, false, "-"); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(string(truncatedDateTestFile), archiveOutput.String()); diff != "" {
		t.Errorf("round trip output mismatch (-want +got):\n%s", diff)
	}
}

func TestFromJSONRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if err := runFromJSON(bytes.NewBufferString("{"), &output, "", false, false, "-"); err == nil {
		t.Fatal("from-json accepted invalid JSON")
	}
	if output.Len() != 0 {
		t.Errorf("from-json wrote output for malformed JSON: %q", output.Bytes())
	}
}

func TestJsonCommandsFileToFile(t *testing.T) {
	dir := t.TempDir()
	input := loadTestInput(t)
	inputFile := filepath.Join(dir, "input,v")
	if err := os.WriteFile(inputFile, input, 0644); err != nil {
		t.Fatal(err)
	}

	// 1. ToJson default output
	if err := ToJson("", false, false, false, inputFile); err != nil {
		t.Errorf("ToJson failed: %v", err)
	}
	expectedJsonFile := inputFile + ".json"
	if _, err := os.Stat(expectedJsonFile); os.IsNotExist(err) {
		t.Fatalf("Expected output file %s does not exist", expectedJsonFile)
	}

	// 2. FromJson default output
	// Need to handle potential overwrite issue if we write back to input,v?
	// FromJson writes to trimmed suffix. input,v.json -> input,v
	// input,v already exists. Should fail without force.

	if err := FromJson("", false, false, expectedJsonFile); err == nil {
		t.Errorf("Expected error due to existing output file without force, got nil")
	}

	// 3. FromJson with force
	if err := FromJson("", true, false, expectedJsonFile); err != nil {
		t.Errorf("FromJson failed: %v", err)
	}
	// Verify content matches original
	content, err := os.ReadFile(inputFile)
	if err != nil {
		t.Fatal(err)
	}
	parsedOriginal, _ := rcs.ParseFile(bytes.NewReader(input))
	// input might vary slightly due to whitespace, compare via rcs struct or string()
	// parsedOriginal.String() is the normalized output.
	// But `content` is what FromJson wrote.
	if diff := cmp.Diff(parsedOriginal.String(), string(content)); diff != "" {
		t.Errorf("File to File content mismatch:\n%s", diff)
	}

	// 4. Custom output
	customOut := filepath.Join(dir, "custom.json")
	if err := ToJson(customOut, false, false, false, inputFile); err != nil {
		t.Errorf("ToJson failed: %v", err)
	}
	if _, err := os.Stat(customOut); os.IsNotExist(err) {
		t.Fatalf("Expected custom output file %s", customOut)
	}
}
