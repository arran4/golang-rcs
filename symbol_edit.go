package rcs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// AddSymbol associates a name with a revision or branch. An empty revision
// selects the latest revision on the default branch. An identical binding is a no-op.
type AddSymbol Symbol

// ReplaceSymbol is like AddSymbol and also permits reassigning an existing name.
type ReplaceSymbol Symbol

// RemoveSymbol removes a name if present.
type RemoveSymbol string

type symbolsSpan struct {
	insert   int
	start    int
	end      int
	leading  []string
	trailing string
}

type symbolEntry struct {
	Symbol
	leading string
}

// EditSymbols applies symbol edits in order without changing the input slice.
// Bytes outside the symbols field and spacing of existing entries are preserved.
func EditSymbols(archive []byte, edits ...any) ([]byte, error) {
	var span symbolsSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{symbols: &span})
	if err != nil {
		return nil, err
	}
	entries := make([]symbolEntry, len(file.Symbols))
	for i, symbol := range file.Symbols {
		entries[i] = symbolEntry{Symbol: *symbol, leading: span.leading[i]}
	}
	nl := archiveLineEnding(archive)
	for _, edit := range edits {
		entries, err = applySymbolEdit(file, entries, nl, edit)
		if err != nil {
			return nil, err
		}
	}
	return span.patch(archive, entries, nl), nil
}

func symbolIndex(entries []symbolEntry, name string) int {
	return slices.IndexFunc(entries, func(entry symbolEntry) bool {
		return entry.Name == name
	})
}

func applySymbolEdit(file *File, entries []symbolEntry, nl string, edit any) ([]symbolEntry, error) {
	var symbol Symbol
	var replace, remove bool
	switch option := edit.(type) {
	case AddSymbol:
		symbol = Symbol(option)
	case ReplaceSymbol:
		symbol = Symbol(option)
		replace = true
	case RemoveSymbol:
		symbol.Name = string(option)
		remove = true
	default:
		return nil, fmt.Errorf("unsupported symbol edit %T", edit)
	}
	if symbol.Name == "" || !utf8.ValidString(symbol.Name) || strings.ContainsFunc(symbol.Name, func(r rune) bool { return !isIdChar(r) }) {
		return nil, fmt.Errorf("invalid symbol name %q", symbol.Name)
	}
	index := symbolIndex(entries, symbol.Name)
	if remove {
		if index >= 0 {
			entries = slices.Delete(entries, index, index+1)
		}
		return entries, nil
	}
	revision, err := resolveSymbolTarget(file, entries, symbol.Revision)
	if err != nil {
		return nil, err
	}
	symbol.Revision = revision
	if index >= 0 {
		entry := &entries[index]
		if entry.Revision != revision && !replace {
			return nil, fmt.Errorf("symbol %q is already bound to %s", symbol.Name, entry.Revision)
		}
		entry.Revision = revision
		return entries, nil
	}
	leading := nl + "\t"
	if len(entries) > 0 {
		if entries[0].leading == "" {
			entries[0].leading = leading
		}
		leading = entries[0].leading
	}
	return slices.Insert(entries, 0, symbolEntry{Symbol: symbol, leading: leading}), nil
}

func resolveSymbolTarget(file *File, entries []symbolEntry, target string) (string, error) {
	target = strings.TrimLeft(target, " \t")
	if target == "" || target == "." {
		return latestSymbolRevision(file, file.Branch)
	}
	if suffix, relative := strings.CutPrefix(target, "."); relative {
		branch := file.Branch
		if branch == "" {
			branch = file.Head
		}
		branch, _ = revisionBranch(branch)
		suffix = strings.TrimLeft(suffix, ".")
		if branch == "" || suffix == "" {
			return "", fmt.Errorf("invalid relative revision %q", target)
		}
		target = branch + "." + suffix
	}

	latest := strings.HasSuffix(target, ".")
	parts := strings.Split(strings.TrimSuffix(target, "."), ".")
	alias := false
	for i, part := range parts {
		if part == "" {
			if i == 0 || i == len(parts)-1 {
				return "", fmt.Errorf("invalid symbol target %q", target)
			}
			continue
		}
		if strings.ContainsFunc(part, func(r rune) bool { return !isDigit(r) }) {
			index := symbolIndex(entries, part)
			if index < 0 {
				return "", fmt.Errorf("unknown symbol %q in target %q", part, target)
			}
			parts[i] = entries[index].Revision
			alias = true
		}
	}
	revision := strings.Join(parts, ".")
	if !latest {
		return revision, nil
	}
	if _, exact := revisionBranch(revision); exact && !(alias && len(parts) == 1) {
		return "", fmt.Errorf("invalid branch tip selector %q", target)
	}
	return latestSymbolRevision(file, revision)
}

// revisionBranch returns a branch number and reports whether the selector
// included a revision within that branch.
func revisionBranch(selector string) (string, bool) {
	if strings.Count(selector, ".")%2 == 0 {
		return selector, false
	}
	return selector[:strings.LastIndexByte(selector, '.')], true
}

func latestSymbolRevision(file *File, selector string) (string, error) {
	if selector == "" && file.Head != "" {
		return file.Head, nil
	}
	branch, exact := revisionBranch(selector)
	best := ""
	for _, head := range file.RevisionHeads {
		revision := head.Revision.String()
		candidate, isRevision := revisionBranch(revision)
		if isRevision && compareRevisions(candidate, branch) == 0 &&
			(!exact || compareRevisions(revision, selector) <= 0) &&
			(best == "" || compareRevisions(revision, best) > 0) {
			best = revision
		}
	}
	if best == "" {
		return "", fmt.Errorf("no latest revision for branch %q", selector)
	}
	return best, nil
}

func (s symbolsSpan) patch(archive []byte, entries []symbolEntry, nl string) []byte {
	start, end := s.start, s.end
	var field strings.Builder
	if start == 0 {
		if len(entries) == 0 {
			return archive
		}
		start, end = s.insert, s.insert
		field.WriteString(nl + "symbols")
	}
	for _, entry := range entries {
		field.WriteString(entry.leading)
		field.WriteString(entry.Name)
		field.WriteByte(':')
		field.WriteString(entry.Revision)
	}
	field.WriteString(s.trailing)
	if s.start == 0 {
		field.WriteByte(';')
	}
	value := field.String()
	if string(archive[start:end]) == value {
		return archive
	}
	out := make([]byte, 0, len(archive)-(end-start)+len(value))
	out = append(out, archive[:start]...)
	out = append(out, value...)
	return append(out, archive[end:]...)
}
