package cli

import (
	"bytes"
	"encoding/base64"
	"io"
	"testing"
)

func TestJSONForcedOutputPreservesConcurrentChanges(t *testing.T) {
	t.Parallel()
	archive, err := base64.StdEncoding.DecodeString(jsonBinaryArchiveBase64)
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := runToJSON(bytes.NewReader(archive), &encoded, "-", false, false, false, "-"); err != nil {
		t.Fatal(err)
	}
	testForcedConversionOutput(t, []forcedOutputConversion{
		{"to-json", archive, encoded.Bytes(), func(in io.Reader, output string) error {
			return runToJSON(in, io.Discard, output, true, false, false, "-")
		}},
		{"from-json", encoded.Bytes(), archive, func(in io.Reader, output string) error {
			return runFromJSON(in, io.Discard, output, true, false, "-")
		}},
	})
}
