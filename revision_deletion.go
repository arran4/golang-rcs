package rcs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

type revisionArchiveSpans struct {
	head    quotedTextSpan
	headers map[string]*revisionHeaderSpans
	texts   map[string]*quotedTextSpan
}

type revisionHeaderSpans struct {
	block    quotedTextSpan
	next     quotedTextSpan
	branches []quotedTextSpan
}

type revisionArchiveEdit struct {
	span    quotedTextSpan
	content string
}

// DeleteArchiveRevisions removes revisions selected by a GNU RCS deletion
// range. It retains symbols and other archive data and rebuilds deltas only
// where a surviving revision needs a new base. The input slice is unchanged.
func DeleteArchiveRevisions(archive []byte, selector string) ([]byte, error) {
	spans := revisionArchiveSpans{
		headers: make(map[string]*revisionHeaderSpans),
		texts:   make(map[string]*quotedTextSpan),
	}
	var description quotedTextSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{description: &description, revisions: &spans})
	if err != nil {
		return nil, err
	}
	headers, err := file.indexDeletionGraph()
	if err != nil {
		return nil, err
	}
	deleted, err := file.selectDeletedRevisions(selector)
	if err != nil {
		return nil, err
	}
	if len(deleted) == 0 {
		return archive, nil
	}
	for revision := range deleted {
		if len(headers[revision].Branches) != 0 {
			return nil, fmt.Errorf("cannot delete branch point %s", revision)
		}
	}
	for _, lock := range file.Locks {
		if deleted[lock.Revision] {
			return nil, fmt.Errorf("cannot delete locked revision %s", lock.Revision)
		}
	}

	skipDeleted := func(revision string) string {
		for deleted[revision] {
			revision = headers[revision].NextRevision.String()
		}
		return revision
	}
	var edits []revisionArchiveEdit
	newBases := make(map[string]string)
	if head := skipDeleted(file.Head); head != file.Head {
		edits = append(edits, revisionArchiveEdit{spans.head, head})
		if head != "" {
			newBases[head] = ""
		}
	}

	for _, header := range file.RevisionHeads {
		id := header.Revision.String()
		record := spans.headers[id]
		if deleted[id] {
			edits = append(edits, revisionArchiveEdit{span: record.block})
			continue
		}
		next := header.NextRevision.String()
		if survivor := skipDeleted(next); survivor != next {
			edits = append(edits, revisionArchiveEdit{record.next, survivor})
			if survivor != "" {
				newBases[survivor] = id
			}
		}
		for i, child := range header.Branches {
			branch := child.String()
			survivor := skipDeleted(branch)
			if survivor == branch {
				continue
			}
			span := record.branches[i]
			if survivor != "" {
				span.start = span.end - len(branch)
				newBases[survivor] = id
			}
			edits = append(edits, revisionArchiveEdit{span, survivor})
		}
	}

	afterLine := func(end int) int {
		switch {
		case bytes.HasPrefix(archive[end:], []byte("\r\n")):
			return end + 2
		case bytes.HasPrefix(archive[end:], []byte("\n")):
			return end + 1
		default:
			return end
		}
	}
	cursor := afterLine(description.end)
	for _, revision := range file.RevisionContents {
		id := revision.Revision
		text := *spans.texts[id]
		end := afterLine(text.end)
		if text.start < cursor || text.end <= text.start {
			return nil, fmt.Errorf("missing deltatext for %s", id)
		}
		if deleted[id] {
			edits = append(edits, revisionArchiveEdit{span: quotedTextSpan{cursor, end}})
		} else if base, ok := newBases[id]; ok {
			content, err := file.deletedRevisionReplacement(base, id)
			if err != nil {
				return nil, err
			}
			edits = append(edits, revisionArchiveEdit{text, AtQuote(content)})
		}
		cursor = end
	}
	return applyRevisionArchiveEdits(archive, edits)
}

func (f *File) deletedRevisionReplacement(base, revision string) (string, error) {
	content, err := f.resolveRevisionContent(revision)
	if base == "" || err != nil {
		return content, err
	}
	parent, err := f.resolveRevisionContent(base)
	if err != nil {
		return "", err
	}
	delta := generateRawDelta(parent, content)
	if reconstructed, err := applyDelta(parent, delta); err != nil || reconstructed != content {
		return "", fmt.Errorf("cannot generate exact delta from %s to %s", base, revision)
	}
	return delta, nil
}

func (f *File) indexDeletionGraph() (map[string]*RevisionHead, error) {
	headers := make(map[string]*RevisionHead, len(f.RevisionHeads))
	numberFields := make(map[string][]string, len(f.RevisionHeads))
	for _, header := range f.RevisionHeads {
		id := header.Revision.String()
		fields := canonicalRevisionFields(id)
		if len(fields) < 2 || len(fields)%2 != 0 || headers[id] != nil {
			return nil, fmt.Errorf("invalid or duplicate revision header %q", id)
		}
		headers[id] = header
		numberFields[id] = fields
	}
	texts := make(map[string]bool, len(f.RevisionContents))
	for _, text := range f.RevisionContents {
		if headers[text.Revision] == nil || texts[text.Revision] {
			return nil, fmt.Errorf("missing header or duplicate deltatext for %q", text.Revision)
		}
		texts[text.Revision] = true
	}
	if f.Head == "" && len(headers) == 0 {
		return headers, nil
	}
	if len(numberFields[f.Head]) != 2 {
		return nil, fmt.Errorf("invalid trunk head %q", f.Head)
	}

	visited := make(map[string]bool, len(headers))
	pending := []string{f.Head}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		header := headers[id]
		if header == nil || !texts[id] || visited[id] {
			return nil, fmt.Errorf("invalid revision link to %q", id)
		}
		visited[id] = true
		number := numberFields[id]
		if header.NextRevision != "" {
			nextID := header.NextRevision.String()
			next := numberFields[nextID]
			order := slices.CompareFunc(number, next, compareRevisionOrdinal)
			valid := len(next) == len(number)
			if len(number) == 2 {
				valid = valid && order > 0
			} else {
				valid = valid && order < 0 && slices.Equal(number[:len(number)-1], next[:len(number)-1])
			}
			if !valid {
				return nil, fmt.Errorf("invalid next link from %s to %s", id, nextID)
			}
			pending = append(pending, nextID)
		}
		for _, child := range header.Branches {
			branch := numberFields[child.String()]
			if len(branch) != len(number)+2 || !slices.Equal(number, branch[:len(number)]) {
				return nil, fmt.Errorf("invalid branch from %s to %s", id, child)
			}
			pending = append(pending, child.String())
		}
	}
	if len(visited) != len(headers) {
		return nil, fmt.Errorf("archive has revisions unreachable from head")
	}
	return headers, nil
}

func applyRevisionArchiveEdits(archive []byte, edits []revisionArchiveEdit) ([]byte, error) {
	slices.SortFunc(edits, func(a, b revisionArchiveEdit) int { return a.span.start - b.span.start })
	result := make([]byte, 0, len(archive))
	previous := 0
	for _, edit := range edits {
		span := edit.span
		if span.start <= 0 || span.start < previous || span.end < span.start || span.end > len(archive) {
			return nil, fmt.Errorf("invalid or overlapping revision spans")
		}
		result = append(result, archive[previous:span.start]...)
		result = append(result, edit.content...)
		previous = span.end
	}
	return append(result, archive[previous:]...), nil
}

func (f *File) deletionFields(selector string) ([]string, error) {
	if selector == "" {
		return nil, nil
	}
	fields := canonicalRevisionFields(selector)
	if fields == nil {
		if strings.HasPrefix(selector, ".") {
			fields = f.relativeRevisionFields(selector)
		} else {
			for _, symbol := range f.Symbols {
				if symbol.Name == selector {
					fields = canonicalRevisionFields(symbol.Revision)
					break
				}
			}
		}
	}
	if fields == nil {
		return nil, fmt.Errorf("invalid revision selector %q", selector)
	}
	if hasCVSMagicComponent(fields) {
		fields = slices.Delete(fields, len(fields)-2, len(fields)-1)
	}
	return fields, nil
}

func (f *File) selectDeletedRevisions(selector string) (map[string]bool, error) {
	if selector == "" {
		return nil, fmt.Errorf("missing revision to delete")
	}
	first, last, isRange := strings.Cut(selector, ":")
	lower, err := f.deletionFields(first)
	if err != nil {
		return nil, err
	}
	upper, err := f.deletionFields(last)
	if err != nil {
		return nil, err
	}
	compare := func(a, b []string) int { return slices.CompareFunc(a, b, compareRevisionOrdinal) }
	deleted := make(map[string]bool)
	if !isRange {
		best, bestFields := "", []string(nil)
		for _, head := range f.RevisionHeads {
			id := head.Revision.String()
			fields := canonicalRevisionFields(id)
			if slices.Equal(fields, lower) {
				return map[string]bool{id: true}, nil
			}
			if len(lower)%2 == 1 && len(fields) == len(lower)+1 && slices.Equal(fields[:len(lower)], lower) &&
				(best == "" || compare(fields, bestFields) > 0) {
				best, bestFields = id, fields
			}
		}
		if best == "" {
			return nil, fmt.Errorf("revision %q does not exist", selector)
		}
		return map[string]bool{best: true}, nil
	}

	if len(lower)%2 != 0 || len(upper)%2 != 0 || len(lower)+len(upper) == 0 {
		return nil, fmt.Errorf("invalid revision range %q", selector)
	}
	if lower != nil && upper != nil {
		sameTrunk := len(lower) == 2 && len(upper) == 2
		if !sameTrunk && !slices.Equal(lower[:len(lower)-1], upper[:len(upper)-1]) {
			return nil, fmt.Errorf("revision range %q crosses branches", selector)
		}
		if compare(lower, upper) > 0 {
			lower, upper = upper, lower
		}
	}

	// Each endpoint must be on an existing branch. Open ranges are bound to
	// the endpoint's branch. Two explicit trunk endpoints can cross majors.
	branchMin := func(endpoint []string) []string {
		var minimum []string
		for _, head := range f.RevisionHeads {
			fields := canonicalRevisionFields(head.Revision.String())
			if len(fields) == len(endpoint) && slices.Equal(fields[:len(fields)-1], endpoint[:len(endpoint)-1]) &&
				(minimum == nil || compare(fields, minimum) < 0) {
				minimum = fields
			}
		}
		return minimum
	}
	for _, bound := range [][]string{lower, upper} {
		if bound != nil {
			minimum := branchMin(bound)
			if minimum == nil || compare(bound, minimum) < 0 {
				return nil, fmt.Errorf("revision bound %q is below or outside existing history", strings.Join(bound, "."))
			}
		}
	}

	bound := lower
	if bound == nil {
		bound = upper
	}
	lowerMatched, upperMatched := false, false
	for _, head := range f.RevisionHeads {
		id := head.Revision.String()
		fields := canonicalRevisionFields(id)
		if len(fields) != len(bound) {
			continue
		}
		if (lower == nil || upper == nil || len(bound) != 2) &&
			!slices.Equal(fields[:len(fields)-1], bound[:len(bound)-1]) {
			continue
		}
		if (lower == nil || compare(fields, lower) >= 0) &&
			(upper == nil || compare(fields, upper) <= 0) {
			deleted[id] = true
			lowerMatched = lowerMatched || slices.Equal(fields, lower)
			upperMatched = upperMatched || slices.Equal(fields, upper)
		}
	}
	// GNU rejects an empty closed range and a lower endpoint that is the
	// sole match when its explicitly supplied upper endpoint is absent.
	if lower != nil && upper != nil && (len(deleted) == 0 || len(deleted) == 1 && lowerMatched && !upperMatched) {
		return nil, fmt.Errorf("revision range %q is absent", selector)
	}
	return deleted, nil
}
