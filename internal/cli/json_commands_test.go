package cli

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/json_binary_archive.base64
var jsonBinaryArchiveBase64 string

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

func TestJsonCommandsProcessStdio(t *testing.T) {
	input := loadTestInput(t)
	runWithStdio := func(input []byte, run func() error) []byte {
		t.Helper()
		dir := t.TempDir()
		inputPath := filepath.Join(dir, "stdin")
		outputPath := filepath.Join(dir, "stdout")
		if err := os.WriteFile(inputPath, input, 0600); err != nil {
			t.Fatal(err)
		}
		stdin, err := os.Open(inputPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := stdin.Close(); err != nil {
				t.Errorf("close stdin: %v", err)
			}
		}()
		stdout, err := os.Create(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		oldStdin, oldStdout := os.Stdin, os.Stdout
		os.Stdin, os.Stdout = stdin, stdout
		defer func() { os.Stdin, os.Stdout = oldStdin, oldStdout }()
		runErr := run()
		if err := stdout.Close(); err != nil {
			t.Fatalf("close stdout: %v", err)
		}
		if runErr != nil {
			t.Fatal(runErr)
		}
		output, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		return output
	}

	jsonOutput := runWithStdio(input, func() error { return ToJson("", false, false, false, "-") })
	finalOutput := runWithStdio(jsonOutput, func() error { return FromJson("", false, false, "-") })

	parsedOriginal, err := rcs.ParseFile(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("parse original: %v", err)
	}
	if diff := cmp.Diff(parsedOriginal.String(), string(finalOutput)); diff != "" {
		t.Errorf("Round trip output mismatch (-want +got):\n%s", diff)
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
	parsed, err := rcs.ParseFile(bytes.NewReader(truncatedDateTestFile))
	if err != nil {
		t.Fatal(err)
	}
	expectedJSON, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(string(expectedJSON), jsonOutput.String()); diff != "" {
		t.Errorf("UTF-8 output changed (-want +got):\n%s", diff)
	}
	if err := runFromJSON(&jsonOutput, &archiveOutput, "", false, false, "-"); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(string(truncatedDateTestFile), archiveOutput.String()); diff != "" {
		t.Errorf("round trip output mismatch (-want +got):\n%s", diff)
	}
}

func TestJsonCommandsBinaryArchive(t *testing.T) {
	t.Parallel()
	input, err := base64.StdEncoding.DecodeString(jsonBinaryArchiveBase64)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("streams", func(t *testing.T) {
		var jsonOutput, archiveOutput bytes.Buffer
		if err := runToJSON(bytes.NewReader(input), &jsonOutput, "", false, false, false, "-"); err != nil {
			t.Fatal(err)
		}
		if err := runFromJSON(&jsonOutput, &archiveOutput, "", false, false, "-"); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(string(input), archiveOutput.String()); diff != "" {
			t.Errorf("binary round trip changed the archive (-want +got):\n%s", diff)
		}
	})
	t.Run("files", func(t *testing.T) {
		dir := t.TempDir()
		inputPath := filepath.Join(dir, "input,v")
		if err := os.WriteFile(inputPath, input, 0600); err != nil {
			t.Fatal(err)
		}
		jsonPath := filepath.Join(dir, "input.json")
		if err := runToJSON(nil, nil, jsonPath, false, true, false, inputPath); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(jsonPath)
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(data) || !bytes.Contains(data, []byte("\n  ")) {
			t.Fatalf("expected indented JSON, got %q", data)
		}
		outputPath := filepath.Join(dir, "output,v")
		if err := runFromJSON(nil, nil, outputPath, false, false, jsonPath); err != nil {
			t.Fatal(err)
		}
		output, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(string(input), string(output)); diff != "" {
			t.Errorf("binary round trip changed the archive (-want +got):\n%s", diff)
		}
	})
}

func TestFromJSONRejectsInvalidBinaryArchive(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"invalid base64", `{"$gorcs_archive_v1":"!"}`},
		{"empty archive", `{"$gorcs_archive_v1":""}`},
		{"wrong value type", `{"$gorcs_archive_v1":[97,98,99]}`},
		{"invalid archive", `{"$gorcs_archive_v1":"YWJj"}`},
		{"trailing data", `{"$gorcs_archive_v1":"` + strings.ReplaceAll(strings.TrimSpace(jsonBinaryArchiveBase64), "\n", "") + `"}{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := runFromJSON(strings.NewReader(tc.input), &output, "", false, false, "-"); err == nil {
				t.Fatal("from-json accepted an invalid binary archive")
			}
			if output.Len() != 0 {
				t.Errorf("from-json wrote output for malformed binary JSON: %q", output.Bytes())
			}
		})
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
