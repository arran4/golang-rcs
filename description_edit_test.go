package rcs

import (
	"bytes"
	"testing"
)

func TestEditDescription(t *testing.T) {
	original := bytes.Clone(accessSymbolsv)
	const value = " \tDescription @\r\n "
	updated, err := EditDescription(original, value)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(bytes.NewReader(updated))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Description != value {
		t.Errorf("description = %q, want %q", parsed.Description, value)
	}
	if !bytes.Equal(original, accessSymbolsv) {
		t.Fatal("EditDescription mutated the input slice")
	}
	malformed := bytes.Replace(original, []byte("\ndesc\n@"), []byte("\ndesc\n?"), 1)
	if _, err := EditDescription(malformed, value); err == nil {
		t.Fatal("EditDescription accepted an invalid description field")
	}
}
