package rcs

import (
	"fmt"
	"strings"
)

// ValidateTrunk verifies that a trunk-only archive contains a unique, complete,
// reachable revision chain and that every delta can be applied. It does not
// rewrite or normalize an archive. Archives with branches require separate
// validation; refuse them here rather than claiming full recovery.
func (file *File) ValidateTrunk() error {
	if file == nil {
		return fmt.Errorf("nil archive")
	}
	if file.Branch != "" {
		return fmt.Errorf("default branch is unsupported by trunk validation")
	}
	headers := make(map[string]*RevisionHead, len(file.RevisionHeads))
	texts := make(map[string]string, len(file.RevisionContents))
	for _, h := range file.RevisionHeads {
		if h == nil {
			return fmt.Errorf("nil revision header")
		}
		id := h.Revision.String()
		if !validTrunkRevision(id) || headers[id] != nil {
			return fmt.Errorf("invalid or duplicate revision header %q", id)
		}
		if len(h.Branches) != 0 {
			return fmt.Errorf("branch revision is unsupported by trunk validation")
		}
		headers[id] = h
	}
	for _, content := range file.RevisionContents {
		if content == nil {
			return fmt.Errorf("nil revision text")
		}
		if _, ok := texts[content.Revision]; ok {
			return fmt.Errorf("duplicate revision text %q", content.Revision)
		}
		if headers[content.Revision] == nil {
			return fmt.Errorf("orphan revision text %q", content.Revision)
		}
		texts[content.Revision] = content.Text
	}
	if len(headers) != len(texts) {
		return fmt.Errorf("revision headers and texts do not match")
	}
	if file.Head == "" {
		if len(headers) != 0 {
			return fmt.Errorf("missing head")
		}
		return nil
	}
	current, ok := texts[file.Head]
	if !ok {
		return fmt.Errorf("missing head %q", file.Head)
	}
	visited := make(map[string]bool, len(headers))
	for rev := file.Head; rev != ""; {
		h := headers[rev]
		if h == nil || visited[rev] {
			return fmt.Errorf("missing or cyclic revision %q", rev)
		}
		visited[rev] = true
		next := h.NextRevision.String()
		if next == "" {
			break
		}
		if !validTrunkRevision(next) || compareTrunkRevisions(next, rev) >= 0 {
			return fmt.Errorf("invalid reverse revision link %q → %q", rev, next)
		}
		delta, ok := texts[next]
		if !ok {
			return fmt.Errorf("missing delta %q", next)
		}
		var err error
		current, err = applyDelta(current, delta)
		if err != nil {
			return fmt.Errorf("invalid delta %q: %w", next, err)
		}
		rev = next
	}
	if len(visited) != len(headers) {
		return fmt.Errorf("unreachable revisions")
	}
	return nil
}

func validRevisionComponent(s string) bool {
	if s == "" || s[0] == '0' {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func validMinorRevisionComponent(s string) bool {
	return s == "0" || validRevisionComponent(s)
}

func validTrunkRevision(s string) bool {
	major, minor, ok := strings.Cut(s, ".")
	return ok && validRevisionComponent(major) && validMinorRevisionComponent(minor)
}

// Compare canonical decimal components without machine integer limits.
func compareTrunkRevisions(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		if len(x[i]) < len(y[i]) {
			return -1
		}
		if len(x[i]) > len(y[i]) {
			return 1
		}
		if c := strings.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return 0
}
