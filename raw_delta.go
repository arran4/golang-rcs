package rcs

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/arran4/golang-rcs/diff"
)

// rawLines retains the delimiter as part of each line, including CR and an
// unterminated final line. RCS delta payloads are data, not command tokens.
func rawLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func rawHunk(b *strings.Builder, prefix, deleted int, added []string) {
	if deleted > 0 {
		fmt.Fprintf(b, "d%d %d\n", prefix+1, deleted)
	}
	if len(added) > 0 {
		fmt.Fprintf(b, "a%d %d\n", prefix+deleted, len(added))
		for _, line := range added {
			b.WriteString(line)
		}
	}
}

// generateRawDelta uses the existing LCS engine on a bounded changed region.
// Its add-before-delete representation is converted to conventional RCS
// delete-then-add commands. Large changes use a linear single-hunk fallback.
func generateRawDelta(from, to string) string {
	a, b := rawLines(from), rawLines(to)
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	i, j := len(a), len(b)
	for i > p && j > p && a[i-1] == b[j-1] {
		i--
		j--
	}
	var fallback strings.Builder
	rawHunk(&fallback, p, i-p, b[p:j])
	if i == p || j == p || i-p > 250000/(j-p) {
		return fallback.String()
	}
	commands, err := diff.GenerateEdDiffFromLines(a[p:i], b[p:j])
	if err != nil {
		return fallback.String()
	}
	// Group operations without intervening source lines. Add commands emitted
	// before deletes are anchored at the beginning of the same edit region.
	var compact strings.Builder
	begin, deleted := -1, 0
	var added []string
	flush := func() {
		if begin >= 0 {
			rawHunk(&compact, p+begin, deleted, added)
		}
		begin, deleted, added = -1, 0, nil
	}
	for _, command := range commands {
		var anchor int
		switch c := command.(type) {
		case diff.Add:
			anchor = c.LineStart
		case diff.Delete:
			anchor = c[0] - 1
		default:
			return fallback.String()
		}
		if begin >= 0 && anchor > begin+deleted {
			flush()
		}
		if begin < 0 {
			begin = anchor
		}
		switch c := command.(type) {
		case diff.Add:
			added = append(added, c.Lines...)
		case diff.Delete:
			deleted += c[1]
		}
	}
	flush()
	candidate := compact.String()
	if len(candidate) < fallback.Len() {
		if restored, err := applyDelta(from, candidate); err == nil && restored == to {
			return candidate
		}
	}
	return fallback.String()
}

func applyDelta(from, delta string) (string, error) {
	lines := rawLines(from)
	adds := make(map[int][]string)
	dels := make(map[int]int)
	for delta != "" {
		command, rest, ok := strings.Cut(delta, "\n")
		if !ok || len(command) < 4 {
			return "", fmt.Errorf("unterminated or malformed delta command")
		}
		delta = rest
		start, countText, ok := strings.Cut(command[1:], " ")
		pos, posErr := strconv.Atoi(start)
		count, countErr := strconv.Atoi(countText)
		if !ok || posErr != nil || countErr != nil || pos < 0 || count <= 0 || pos > len(lines) {
			return "", fmt.Errorf("invalid delta command %q", command)
		}
		switch command[0] {
		case 'd':
			if pos == 0 || count > len(lines)-pos+1 || dels[pos] != 0 {
				return "", fmt.Errorf("invalid delete range %q", command)
			}
			dels[pos] = count
		case 'a':
			if count > len(delta) {
				return "", fmt.Errorf("truncated delta payload")
			}
			for n := 0; n < count; n++ {
				if delta == "" {
					return "", fmt.Errorf("truncated delta payload")
				}
				i := strings.IndexByte(delta, '\n')
				if i < 0 {
					if n != count-1 {
						return "", fmt.Errorf("truncated delta payload")
					}
					adds[pos] = append(adds[pos], delta)
					delta = ""
					break
				}
				adds[pos] = append(adds[pos], delta[:i+1])
				delta = delta[i+1:]
			}
		default:
			return "", fmt.Errorf("invalid delta command %q", command)
		}
	}
	var out strings.Builder
	for pos := 0; pos <= len(lines); {
		for _, line := range adds[pos] {
			out.WriteString(line)
		}
		delete(adds, pos)
		if pos == len(lines) {
			break
		}
		if count := dels[pos+1]; count > 0 {
			delete(dels, pos+1)
			pos += count
			continue
		}
		out.WriteString(lines[pos])
		pos++
	}
	if len(adds) != 0 || len(dels) != 0 {
		return "", fmt.Errorf("overlapping or unreachable delta operations")
	}
	return out.String(), nil
}
