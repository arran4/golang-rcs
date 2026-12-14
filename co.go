package rcs

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/arran4/golang-rcs/diff"
	"github.com/arran4/golang-rcs/internal/checkout"
)

// COVerdict is the result of resolving a checkout request.
type COVerdict struct {
	Revision     string
	Content      string
	FileModified bool
	LockSet      bool
	LockCleared  bool
}

type WithLock int

const (
	WithNoLockChange WithLock = iota
	WithSetLock
	WithClearLock
)

type WithRevision string

// WithRevisionCeiling opts into GNU RCS selection, including compound symbolic
// selectors. A complete revision number selects the greatest revision on its
// branch at or below that number. Date and state conditions apply to that revision.
type WithRevisionCeiling bool

type WithDate time.Time

// WithState limits checkout to revisions with the supplied state.
type WithState string

type WithTimeZoneOffset int // Seconds East of UTC

type WithLocation struct {
	*time.Location
}

// Checkout resolves revision content and applies lock changes to the file.
//
// Options:
//   - WithRevision("1.2") picks a revision, branch, or symbolic name (defaults to file head)
//   - WithRevisionCeiling(true) allows numeric selectors to resolve to older revisions on the same branch
//   - WithDate(time.Time) picks the latest revision on the selected branch/trunk <= date
//   - WithState("Rel") limits the selection to revisions with that state
//   - WithTimeZoneOffset(int) sets the timezone offset (in seconds) for parsing revision dates
//   - WithLocation(*time.Location) sets the location for parsing revision dates
//   - WithSetLock / WithClearLock controls lock mutation
//   - WithKeywordMode enables substitution, with optional WithKeywordSet,
//     WithKeyword, WithKeywordSource, and WithKeywordZone options
//
// The default checkout returns raw revision text.
func (file *File) Checkout(user string, ops ...any) (*COVerdict, error) {
	if file == nil {
		return nil, fmt.Errorf("nil file")
	}
	revision := file.Head
	explicitRevision, useCeiling := false, false
	lockMode := WithNoLockChange
	var targetDate time.Time
	var targetState string
	var targetLocation *time.Location
	keywords := checkoutKeywords{names: standardKeywords}

	for _, op := range ops {
		switch v := op.(type) {
		case WithRevision:
			revision = string(v)
			explicitRevision = true
		case WithRevisionCeiling:
			useCeiling = bool(v)
		case WithDate:
			targetDate = time.Time(v)
		case WithState:
			targetState = string(v)
		case WithLock:
			lockMode = v
		case WithTimeZoneOffset:
			targetLocation = time.FixedZone("", int(v))
		case WithLocation:
			targetLocation = v.Location
		case WithKeywordMode:
			keywords.mode = v
			keywords.enabled = true
		case WithKeywordSet:
			keywords.names = slices.Clone(v)
		case WithKeyword:
			keywords.names = append(slices.Clone(keywords.names), string(v))
		case WithKeywordSource:
			keywords.source = string(v)
		case WithKeywordZone:
			keywords.zone = v.Location
		default:
			return nil, fmt.Errorf("unsupported checkout option type %T", op)
		}
	}

	var selectedSymbol *Symbol
	fixedRevision := false
	if revision != file.Head || useCeiling && explicitRevision {
		if !useCeiling || canonicalRevisionFields(revision) == nil {
			selectedSymbol = file.symbolByName(revision)
			if selectedSymbol != nil {
				revision = selectedSymbol.Revision
			}
		}
		var err error
		if useCeiling {
			revision, fixedRevision, err = file.checkoutCeilingRevision(revision)
		} else {
			revision, err = file.checkoutStartRevision(revision)
		}
		if err != nil {
			return nil, &checkout.Refusal{Err: err}
		}
	}
	if !targetDate.IsZero() || targetState != "" {
		defaultZone := time.UTC
		if targetLocation != nil {
			defaultZone = targetLocation
		}
		resolved, err := file.resolveRevisionByCriteria(revision, targetState, targetDate, defaultZone, fixedRevision)
		if err != nil {
			return nil, err
		}
		revision = resolved
	}

	if revision == "" {
		return nil, fmt.Errorf("missing target revision")
	}
	if lockMode == WithSetLock || lockMode == WithClearLock {
		if user == "" {
			return nil, fmt.Errorf("lock operation requires user")
		}
	}

	content, err := file.resolveRevisionContent(revision)
	if err != nil {
		return nil, err
	}

	if keywords.enabled {
		tag := ""
		// GNU RCS expands Name only for a name bound to the selected revision.
		if selectedSymbol != nil && (!useCeiling || selectedSymbol.Revision == revision) {
			tag = selectedSymbol.Name
		}
		content, err = file.substituteCheckoutKeywords(content, revision, tag, user, lockMode, keywords)
		if err != nil {
			return nil, err
		}
	}

	v := &COVerdict{Revision: revision, Content: content}
	switch lockMode {
	case WithNoLockChange:
	case WithSetLock:
		changed := file.SetLock(user, revision)
		v.FileModified = changed
		v.LockSet = changed
	case WithClearLock:
		changed := file.ClearLock(user, revision)
		v.FileModified = changed
		v.LockCleared = changed
	default:
		return nil, fmt.Errorf("invalid lock mode %d", lockMode)
	}

	return v, nil
}

func (file *File) checkoutCeilingRevision(selector string) (string, bool, error) {
	fields := file.checkoutRevisionFields(selector)
	if fields == nil {
		start, err := file.checkoutStartRevision(selector)
		return start, false, err
	}
	if hasCVSMagicComponent(fields) {
		fields = slices.Delete(fields, len(fields)-2, len(fields)-1)
	}
	fixed := len(fields)%2 == 0
	var maximum string
	if fixed {
		maximum = fields[len(fields)-1]
		fields = fields[:len(fields)-1]
	}

	best, bestOrdinal := "", ""
	for _, head := range file.RevisionHeads {
		revision := head.Revision.String()
		if fixed && revision == selector {
			return revision, true, nil
		}
		candidate := canonicalRevisionFields(revision)
		if len(candidate) != len(fields)+1 || !slices.Equal(candidate[:len(fields)], fields) {
			continue
		}
		ordinal := candidate[len(fields)]
		if fixed && compareRevisionOrdinal(ordinal, maximum) > 0 {
			continue
		}
		if best == "" || compareRevisionOrdinal(ordinal, bestOrdinal) > 0 {
			best, bestOrdinal = revision, ordinal
		}
	}
	if best == "" {
		return "", false, fmt.Errorf("no revision on branch %q matches %q", strings.Join(fields, "."), selector)
	}
	return best, fixed, nil
}

func (file *File) checkoutRevisionFields(selector string) []string {
	if selector == "." {
		return file.relativeRevisionFields(".")
	}
	number, terminalDot := strings.CutSuffix(selector, ".")
	if fields := canonicalRevisionFields(number); fields != nil {
		if terminalDot && (len(fields)%2 == 0 || strings.Join(fields, ".") != number) {
			return nil
		}
		return fields
	}
	if terminalDot && strings.ContainsRune(number, '.') {
		return nil
	}

	var fields []string
	for number != "" {
		if strings.HasPrefix(number, ".") {
			// A relative selector starts again from the default branch.
			fields = file.relativeRevisionFields(".")
			if fields == nil {
				return nil
			}
			number = strings.TrimLeft(number, ".")
		}
		component, rest, _ := strings.Cut(number, ".")
		if field := canonicalRevisionFields(component); field != nil {
			if strings.HasPrefix(rest, ".") {
				return nil
			}
			fields = append(fields, field[0])
		} else {
			symbol := file.symbolByName(component)
			if symbol == nil {
				return nil
			}
			value := canonicalRevisionFields(symbol.Revision)
			if value == nil {
				return nil
			}
			if hasCVSMagicComponent(value) {
				value = slices.Delete(value, len(value)-2, len(value)-1)
			}
			fields = append(fields, value...)
		}
		number = rest
	}
	return fields
}

func (file *File) symbolByName(name string) *Symbol {
	for _, symbol := range file.Symbols {
		if symbol != nil && symbol.Name == name {
			return symbol
		}
	}
	return nil
}

func (file *File) relativeRevisionFields(selector string) []string {
	base := file.Branch
	if base == "" {
		base = file.Head
	}
	fields := canonicalRevisionFields(base)
	if fields == nil {
		return nil
	}
	if hasCVSMagicComponent(fields) {
		fields = slices.Delete(fields, len(fields)-2, len(fields)-1)
	} else if len(fields)%2 == 0 {
		fields = fields[:len(fields)-1]
	}
	if selector == "." {
		return fields
	}
	suffix := canonicalRevisionFields(strings.TrimLeft(selector, "."))
	if suffix == nil {
		return nil
	}
	return append(fields, suffix...)
}

func canonicalRevisionFields(number string) []string {
	fields := strings.Split(number, ".")
	for i, field := range fields {
		if field == "" || strings.ContainsFunc(field, func(r rune) bool { return !isDigit(r) }) {
			return nil
		}
		fields[i] = strings.TrimLeft(field, "0")
		if fields[i] == "" {
			fields[i] = "0"
		}
	}
	return fields
}

func compareRevisionOrdinal(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func hasCVSMagicComponent(fields []string) bool {
	return len(fields) > 3 && len(fields)%2 == 0 && fields[len(fields)-2] == "0"
}

func (file *File) checkoutStartRevision(selector string) (string, error) {
	parts := strings.Split(selector, ".")
	if hasCVSMagicComponent(parts) {
		// CVS represents symbolic branch numbers with a penultimate zero.
		parts = slices.Delete(parts, len(parts)-2, len(parts)-1)
		selector = strings.Join(parts, ".")
	}
	if len(parts)%2 == 0 || selector == "" || strings.ContainsFunc(selector, func(r rune) bool {
		return (r < '0' || r > '9') && r != '.'
	}) {
		return selector, nil
	}
	best := ""
	for _, head := range file.RevisionHeads {
		revision := head.Revision.String()
		if onBranch(revision, selector) && (best == "" || compareRevisions(revision, best) > 0) {
			best = revision
		}
	}
	if best == "" {
		return "", fmt.Errorf("branch %q has no revisions", selector)
	}
	return best, nil
}

func onBranch(revision, branch string) bool {
	remainder, ok := strings.CutPrefix(revision, branch+".")
	return ok && remainder != "" && !strings.ContainsRune(remainder, '.')
}

func (file *File) checkoutCandidates(start string, fixedRevision bool) ([]*RevisionHead, error) {
	if fixedRevision {
		for _, head := range file.RevisionHeads {
			if head.Revision.String() == start {
				return []*RevisionHead{head}, nil
			}
		}
		return nil, fmt.Errorf("revision %q not found", start)
	}
	var chain []*RevisionHead
	if strings.Count(start, ".") > 1 {
		branch := start[:strings.LastIndexByte(start, '.')]
		for _, head := range file.RevisionHeads {
			revision := head.Revision.String()
			if onBranch(revision, branch) && compareRevisions(revision, start) <= 0 {
				chain = append(chain, head)
			}
		}
		return chain, nil
	}

	byRevision := make(map[string]*RevisionHead, len(file.RevisionHeads))
	for _, head := range file.RevisionHeads {
		byRevision[head.Revision.String()] = head
	}
	seen := make(map[string]bool)
	for revision := start; revision != ""; {
		if seen[revision] {
			return nil, fmt.Errorf("loop detected while resolving revision for %q", start)
		}
		seen[revision] = true
		head, ok := byRevision[revision]
		if !ok {
			err := fmt.Errorf("revision %q not found", revision)
			if revision == start && start != file.Head {
				return nil, &checkout.Refusal{Err: err}
			}
			return nil, err
		}
		chain = append(chain, head)
		revision = head.NextRevision.String()
	}
	return chain, nil
}

func (file *File) resolveRevisionByCriteria(start, state string, targetDate time.Time, defaultZone *time.Location, fixedRevision bool) (string, error) {
	chain, err := file.checkoutCandidates(start, fixedRevision)
	if err != nil {
		return "", err
	}

	var bestRev string
	var bestTime time.Time
	for _, head := range chain {
		if state != "" && head.State.String() != state {
			continue
		}
		var candidateTime time.Time
		if !targetDate.IsZero() {
			candidateTime, err = ParseDate(head.Date.String(), time.Time{}, defaultZone)
			if err != nil {
				return "", fmt.Errorf("invalid date in revision %q: %w", head.Revision, err)
			}
			if candidateTime.After(targetDate) {
				continue
			}
		}
		revision := head.Revision.String()
		if bestRev == "" || candidateTime.After(bestTime) ||
			(candidateTime.Equal(bestTime) && compareRevisions(revision, bestRev) > 0) {
			bestRev = revision
			bestTime = candidateTime
		}
	}
	if bestRev != "" {
		return bestRev, nil
	}
	if state != "" {
		return "", &checkout.Refusal{Err: fmt.Errorf("no revision with state %q starting from %q", state, start)}
	}
	return "", &checkout.Refusal{Err: fmt.Errorf("no revision found on or before %v starting from %q", targetDate, start)}
}

// compareRevisions compares two revision strings (e.g. "1.2" vs "1.10").
// Returns 1 if a > b, -1 if a < b, 0 if a == b.
func compareRevisions(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")

	lenA := len(partsA)
	lenB := len(partsB)
	minLen := lenA
	if lenB < minLen {
		minLen = lenB
	}

	for i := 0; i < minLen; i++ {
		valA, _ := strconv.Atoi(partsA[i])
		valB, _ := strconv.Atoi(partsB[i])
		if valA > valB {
			return 1
		}
		if valA < valB {
			return -1
		}
	}

	if lenA > lenB {
		return 1
	}
	if lenA < lenB {
		return -1
	}
	return 0
}

func (file *File) resolveRevisionContent(targetRevision string) (string, error) {
	head := file.Head
	if head == "" {
		return "", fmt.Errorf("missing head revision")
	}
	rhByRevision := map[string]*RevisionHead{}
	rcByRevision := map[string]*RevisionContent{}
	for _, rh := range file.RevisionHeads {
		rhByRevision[rh.Revision.String()] = rh
	}
	for _, rc := range file.RevisionContents {
		rcByRevision[rc.Revision] = rc
	}

	headContent, ok := rcByRevision[head]
	if !ok {
		return "", fmt.Errorf("head revision %q content not found", head)
	}
	if targetRevision == head {
		return headContent.Text, nil
	}

	currentRevision := head
	currentContent := headContent.Text
	visited := map[string]bool{head: true}

	for {
		rh, ok := rhByRevision[currentRevision]
		if !ok {
			return "", fmt.Errorf("revision header %q not found", currentRevision)
		}
		nextRevision := rh.NextRevision.String()
		for _, start := range rh.Branches {
			startRevision := start.String()
			if end := strings.LastIndexByte(startRevision, '.'); end >= 0 && strings.HasPrefix(targetRevision, startRevision[:end+1]) {
				nextRevision = start.String()
				break
			}
		}
		if nextRevision == "" {
			err := fmt.Errorf("revision %q not reachable from head %q", targetRevision, head)
			_, hasHeader := rhByRevision[targetRevision]
			_, hasContent := rcByRevision[targetRevision]
			if !hasHeader && !hasContent {
				return "", &checkout.Refusal{Err: err}
			}
			return "", err
		}
		if visited[nextRevision] {
			return "", fmt.Errorf("loop detected while resolving revision %q", targetRevision)
		}
		visited[nextRevision] = true

		nextContentDelta, ok := rcByRevision[nextRevision]
		if !ok {
			return "", fmt.Errorf("revision content %q not found", nextRevision)
		}

		nextContent, err := applyDelta(currentContent, nextContentDelta.Text)
		if err != nil {
			return "", fmt.Errorf("apply delta for %q: %w", nextRevision, err)
		}

		if nextRevision == targetRevision {
			return nextContent, nil
		}
		currentRevision = nextRevision
		currentContent = nextContent
	}
}

func applyDelta(from, delta string) (string, error) {
	ed, err := diff.ParseEdDiff(strings.NewReader(delta))
	if err != nil {
		return "", err
	}
	r := &lineReader{lines: splitLines(from)}
	w := &lineWriter{}
	if err := ed.Apply(r, w); err != nil {
		return "", err
	}
	return strings.Join(w.lines, "\n") + trailingNewline(from), nil
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func trailingNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return "\n"
	}
	return ""
}

type lineReader struct {
	lines []string
	idx   int
}

func (r *lineReader) ReadLine() (string, error) {
	if r.idx >= len(r.lines) {
		return "", io.EOF
	}
	line := r.lines[r.idx]
	r.idx++
	return line, nil
}

type lineWriter struct {
	lines []string
}

func (w *lineWriter) WriteLine(line string) error {
	w.lines = append(w.lines, line)
	return nil
}

func (file *File) SetLock(user, revision string) bool {
	for _, l := range file.Locks {
		if l.User == user {
			if l.Revision == revision {
				return false
			}
			l.Revision = revision
			return true
		}
	}
	file.Locks = append(file.Locks, &Lock{User: user, Revision: revision})
	return true
}

func (file *File) ClearLock(user, revision string) bool {
	out := file.Locks[:0]
	changed := false
	for _, l := range file.Locks {
		if l.User == user && l.Revision == revision {
			changed = true
			continue
		}
		out = append(out, l)
	}
	file.Locks = out
	return changed
}
