package rcs

import (
	"bytes"
	"testing"
)

func TestEditSymbols(t *testing.T) {
	original := bytes.Clone(accessSymbolsv)
	updated, err := EditSymbols(original,
		AddSymbol{Name: "BASE", Revision: "1.3"},
		AddSymbol{Name: "NEXT", Revision: "BASE.2"},
		RemoveSymbol("BASE"),
	)
	if err != nil {
		t.Fatal(err)
	}
	file, err := ParseFile(bytes.NewReader(updated))
	if err != nil {
		t.Fatal(err)
	}
	if symbols := file.SymbolMap(); symbols["NEXT"] != "1.3.2" || symbols["BASE"] != "" {
		t.Errorf("unexpected symbols after ordered edits: %v", symbols)
	}
	if _, err := EditSymbols(original,
		RemoveSymbol("rel"),
		AddSymbol{Name: "NEW", Revision: "rel"},
	); err == nil {
		t.Error("a removed name remains available as a target")
	}
	if !bytes.Equal(original, accessSymbolsv) {
		t.Error("EditSymbols mutated the input slice")
	}
}

func TestEditSymbolsWithMissingField(t *testing.T) {
	prefix, field, ok := bytes.Cut(accessSymbolsv, []byte("\nsymbols\n"))
	if !ok {
		t.Fatal("fixture has no symbols field")
	}
	_, suffix, ok := bytes.Cut(field, []byte(";"))
	if !ok {
		t.Fatal("fixture has an unterminated symbols field")
	}
	original := bytes.Join([][]byte{prefix, suffix}, nil)
	updated, err := EditSymbols(original, AddSymbol{Name: "NEW", Revision: "1.1"})
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Join([][]byte{prefix, []byte("\nsymbols\n\tNEW:1.1;"), suffix}, nil)
	if !bytes.Equal(updated, want) {
		t.Errorf("updated archive = %q, want %q", updated, want)
	}
}
