package txtarfixture

import (
	"encoding/base64"
	"fmt"
	"path"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/tools/txtar"
)

// Entry represents a single decoded fixture file inside an Archive.
type Entry struct {
	RawName string
	Name    string
	Data    []byte
}

// Archive holds a parsed TXTAR fixture with optional encoding suffixes
// unwrapped right-to-left into validated logical filenames.
type Archive struct {
	Comment []byte
	Entries []Entry
	byName  map[string]Entry
}

// SuffixDecoder decodes payload bytes for a recognized outer filename suffix
// such as ".base64" or ".quote".
type SuffixDecoder struct {
	Suffix string
	Decode func([]byte) ([]byte, error)
}

var defaultDecoders = []SuffixDecoder{
	{Suffix: ".base64", Decode: decodeBase64},
	{Suffix: ".quote", Decode: decodeQuote},
}

// Parse parses raw TXTAR bytes, unwraps recognized suffix encodings from right
// to left, validates logical filenames, and rejects collisions and malformed
// encodings without trimming or normalizing decoded payload bytes.
func Parse(raw []byte, ops ...any) (*Archive, error) {
	decoders := append([]SuffixDecoder(nil), defaultDecoders...)
	for _, op := range ops {
		switch opt := op.(type) {
		case SuffixDecoder:
			if !strings.HasPrefix(opt.Suffix, ".") || len(opt.Suffix) <= 1 || opt.Decode == nil {
				return nil, fmt.Errorf("invalid suffix decoder %q", opt.Suffix)
			}
			replaced := false
			for i := range decoders {
				if decoders[i].Suffix == opt.Suffix {
					decoders[i] = opt
					replaced = true
					break
				}
			}
			if !replaced {
				decoders = append(decoders, opt)
			}
		default:
			return nil, fmt.Errorf("unsupported parse option %T", op)
		}
	}

	parsed := txtar.Parse(raw)
	out := &Archive{
		Comment: append([]byte(nil), parsed.Comment...),
		Entries: make([]Entry, 0, len(parsed.Files)),
		byName:  make(map[string]Entry, len(parsed.Files)),
	}

	for _, f := range parsed.Files {
		logical, decoded, err := unwrapEntry(f.Name, f.Data, decoders)
		if err != nil {
			return nil, err
		}
		if err := validateLogicalName(logical, f.Name); err != nil {
			return nil, err
		}
		if _, exists := out.byName[logical]; exists {
			return nil, fmt.Errorf("duplicate logical entry %q", logical)
		}
		entry := Entry{
			RawName: f.Name,
			Name:    logical,
			Data:    nonNilBytes(decoded),
		}
		out.Entries = append(out.Entries, entry)
		out.byName[logical] = entry
	}
	return out, nil
}

func unwrapEntry(rawName string, rawData []byte, decoders []SuffixDecoder) (string, []byte, error) {
	name := rawName
	data := append([]byte(nil), rawData...)
	for {
		matched := false
		for _, dec := range decoders {
			if strings.HasSuffix(name, dec.Suffix) {
				decoded, err := dec.Decode(data)
				if err != nil {
					return "", nil, fmt.Errorf("decode %q: %w", rawName, err)
				}
				name = strings.TrimSuffix(name, dec.Suffix)
				data = decoded
				matched = true
				break
			}
		}
		if !matched {
			return name, data, nil
		}
	}
}

func decodeBase64(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return []byte{}, nil
	}
	return base64.StdEncoding.DecodeString(trimmed)
}

func decodeQuote(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, fmt.Errorf("empty quoted payload")
	}
	if strings.HasPrefix(trimmed, "\"") && strings.HasSuffix(trimmed, "\"") {
		if unquoted, err := strconv.Unquote(trimmed); err == nil {
			return []byte(unquoted), nil
		}
	}

	lines := strings.Split(trimmed, "\n")
	var out strings.Builder
	quotedCount := 0
	for i, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "\"") || !strings.HasSuffix(line, "\"") {
			return nil, fmt.Errorf("line %d must be a Go double-quoted string", i+1)
		}
		unquoted, err := strconv.Unquote(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out.WriteString(unquoted)
		quotedCount++
	}
	if quotedCount == 0 {
		return nil, fmt.Errorf("empty quoted payload")
	}
	return []byte(out.String()), nil
}

func validateLogicalName(name, rawName string) error {
	if name == "" {
		return fmt.Errorf("missing logical name for %q", rawName)
	}
	if strings.ContainsRune(name, '\x00') || strings.Contains(name, "\\") {
		return fmt.Errorf("invalid path %q", rawName)
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") {
		return fmt.Errorf("invalid path %q", rawName)
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("invalid path %q", rawName)
		}
	}
	if cleaned := path.Clean(name); cleaned != name || cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return fmt.Errorf("invalid path %q", rawName)
	}
	return nil
}

func nonNilBytes(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

// Has reports whether the logical filename exists in the archive.
func (a *Archive) Has(name string) bool {
	_, ok := a.byName[name]
	return ok
}

// Names returns all logical filenames in archive order.
func (a *Archive) Names() []string {
	names := make([]string, len(a.Entries))
	for i, e := range a.Entries {
		names[i] = e.Name
	}
	return names
}

// Bytes returns a copy of the exact decoded bytes for the logical filename.
func (a *Archive) Bytes(name string) ([]byte, bool) {
	e, ok := a.byName[name]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), e.Data...), true
}

// String returns the exact decoded content as a string for the logical filename.
func (a *Archive) String(name string) (string, bool) {
	e, ok := a.byName[name]
	if !ok {
		return "", false
	}
	return string(e.Data), true
}

// MustBytes returns the decoded bytes for name or fails the test if absent.
func (a *Archive) MustBytes(t testing.TB, name string) []byte {
	t.Helper()
	b, ok := a.Bytes(name)
	if !ok {
		t.Fatalf("fixture missing required entry %q", name)
	}
	return b
}

// MustString returns the decoded string for name or fails the test if absent.
func (a *Archive) MustString(t testing.TB, name string) string {
	t.Helper()
	return string(a.MustBytes(t, name))
}

// OptionalBytes returns the exact decoded bytes of the first matching logical
// filename, or nil if none of the candidates are present.
func (a *Archive) OptionalBytes(names ...string) []byte {
	for _, name := range names {
		if b, ok := a.Bytes(name); ok {
			return b
		}
	}
	return nil
}

// OptionalStatus parses the first present status entry as a decimal integer,
// returning 0 when omitted and an error when a present status entry is invalid.
func (a *Archive) OptionalStatus(names ...string) (int, error) {
	for _, name := range names {
		raw, ok := a.String(name)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return 0, fmt.Errorf("empty status in %q", name)
		}
		code, err := strconv.Atoi(trimmed)
		if err != nil {
			return 0, fmt.Errorf("parse status in %q: %w", name, err)
		}
		return code, nil
	}
	return 0, nil
}

// StringMap returns a map of logical filenames to decoded payload strings.
func (a *Archive) StringMap() map[string]string {
	out := make(map[string]string, len(a.Entries))
	for _, e := range a.Entries {
		out[e.Name] = string(e.Data)
	}
	return out
}

// MapFS returns an fstest.MapFS populated with copies of every logical file.
func (a *Archive) MapFS() fstest.MapFS {
	out := make(fstest.MapFS, len(a.Entries))
	for _, e := range a.Entries {
		out[e.Name] = &fstest.MapFile{
			Data: append([]byte(nil), e.Data...),
			Mode: 0o644,
		}
	}
	return out
}

// SubMapFS returns an fstest.MapFS containing all entries under prefix (for
// example "input/"), keyed with prefix stripped.
func (a *Archive) SubMapFS(prefix string) fstest.MapFS {
	out := fstest.MapFS{}
	for _, e := range a.Entries {
		if !strings.HasPrefix(e.Name, prefix) {
			continue
		}
		rel := strings.TrimPrefix(e.Name, prefix)
		if rel == "" {
			continue
		}
		out[rel] = &fstest.MapFile{
			Data: append([]byte(nil), e.Data...),
			Mode: 0o644,
		}
	}
	return out
}

// Generator returns the first present native generator provenance section
// ("expected_generator.txt" or "generator.sh"). It never executes the script.
func (a *Archive) Generator() (string, []byte, bool) {
	for _, name := range []string{"expected_generator.txt", "generator.sh"} {
		if b, ok := a.Bytes(name); ok {
			return name, b, true
		}
	}
	return "", nil, false
}
