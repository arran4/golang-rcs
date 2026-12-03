package cli

import (
	"fmt"
	"slices"
	"strings"

	linediff "znkr.io/diff"
)

type mergeLabels struct {
	working, base, incoming string
}

type mergeHunk struct {
	baseStart, baseEnd       int
	changedStart, changedEnd int
}

func (h mergeHunk) insertion() bool { return h.baseStart == h.baseEnd }

func (h mergeHunk) deletion() bool { return h.changedStart == h.changedEnd }

func (h *mergeHunk) shift(lines int) {
	h.baseStart += lines
	h.baseEnd += lines
	h.changedStart += lines
	h.changedEnd += lines
}

func mergeHunks(base, changed []string) []mergeHunk {
	hunks := linediff.Hunks(base, changed, linediff.Context(0))
	result := make([]mergeHunk, 0, len(hunks))
	for i, hunk := range hunks {
		edit := mergeHunk{hunk.PosX, hunk.EndX, hunk.PosY, hunk.EndY}
		precedingReplacement := false
		if len(result) != 0 {
			previous := &result[len(result)-1]
			left := edit
			for left.baseStart > previous.baseEnd &&
				((left.insertion() && changed[left.changedStart-1] == changed[left.changedEnd-1]) ||
					(left.deletion() && base[left.baseStart-1] == base[left.baseEnd-1])) {
				left.shift(-1)
			}
			if left.baseStart == previous.baseEnd {
				previous.baseEnd = left.baseEnd
				previous.changedEnd = left.changedEnd
				continue
			}
			// Fold the deletion prefix into the earlier insertion when the
			// identical context between them can serve as either match.
			gap := edit.baseStart - previous.baseEnd
			if previous.insertion() && edit.deletion() &&
				edit.baseEnd-edit.baseStart > gap &&
				slices.Equal(base[previous.baseEnd:edit.baseStart], base[edit.baseStart:edit.baseStart+gap]) {
				previous.baseEnd += gap
				edit.baseStart += gap
			} else if previous.insertion() && edit.deletion() && edit.baseEnd-edit.baseStart > 1 && i+1 < len(hunks) {
				// Identical insertions can mark two replacements separated by
				// repeated lines. Move only the deletion prefix that leaves
				// the intervening context unchanged.
				next := hunks[i+1]
				line := base[previous.baseEnd]
				if next.PosX == next.EndX &&
					slices.Equal(changed[previous.changedStart:previous.changedEnd], changed[next.PosY:next.EndY]) &&
					!slices.ContainsFunc(base[previous.baseEnd:edit.baseStart+1], func(s string) bool { return s != line }) {
					for edit.baseStart+1 < edit.baseEnd && base[edit.baseStart] == line {
						previous.baseEnd++
						edit.baseStart++
					}
				}
			}
			if previous.insertion() && !edit.insertion() && !edit.deletion() {
				added := edit.changedEnd - edit.changedStart
				if slices.Equal(base[previous.baseEnd:edit.baseStart], changed[previous.changedEnd+added:edit.changedEnd]) {
					// Keep the matched gap unchanged by assigning the
					// replacement's added lines to the earlier insertion.
					previous.changedEnd += added
					edit.changedStart = edit.changedEnd
				}
			}
			precedingReplacement = !previous.insertion() && !previous.deletion()
		}
		hasNext := i+1 < len(hunks)
		limit := len(base)
		if hasNext {
			limit = hunks[i+1].PosX
		}
		shifted := edit
		// An insertion or deletion can rotate past an identical following
		// line without changing either input. Slide it before testing overlap.
		for shifted.baseEnd < limit &&
			((shifted.insertion() && changed[shifted.changedStart] == changed[shifted.changedEnd]) ||
				(shifted.deletion() && base[shifted.baseStart] == base[shifted.baseEnd])) {
			shifted.shift(1)
		}
		// Preserve the left alignment of a deletion after a replacement
		// unless moving it joins the next change.
		if edit.insertion() || !precedingReplacement || hasNext && shifted.baseEnd == limit {
			edit = shifted
		}
		result = append(result, edit)
	}
	return result
}

// alignSharedDeletion recognizes deletions within a run of the same line when
// unchanged context anchors the run. It returns any separate deletion prefix
// that must be applied before the shared edit.
func alignSharedDeletion(base []string, local, remote []mergeHunk, mergedEnd int, deletionsOnly bool, lastLocal, lastRemote mergeHunk) (int, int) {
	if len(local) == 0 || len(remote) == 0 {
		return 0, 0
	}
	earlier, later, previous := local, remote, lastLocal
	if local[0].baseStart > remote[0].baseStart {
		earlier, later, previous = remote, local, lastRemote
	}
	a, b := &earlier[0], later[0]
	suffix := a.baseEnd - (b.baseEnd - b.baseStart)
	if !a.deletion() || !b.deletion() || a.baseEnd >= b.baseStart || suffix < a.baseStart ||
		len(earlier) > 1 && earlier[1].baseStart <= b.baseEnd {
		return 0, 0
	}
	repeated := base[suffix]
	if suffix > a.baseStart {
		// A grouped deletion can bridge into the trailing run. Split off its
		// one-line prefix when the previous single deletion leads directly
		// into the untouched run before the shared tail.
		if !deletionsOnly || b.baseEnd != len(base) || suffix-a.baseStart != 1 ||
			previous.baseEnd != mergedEnd || previous.baseEnd-previous.baseStart != 1 ||
			base[suffix-1] == repeated {
			return 0, 0
		}
		for _, line := range base[mergedEnd:a.baseStart] {
			if line != base[a.baseStart] {
				return 0, 0
			}
		}
	}
	if b.baseEnd == len(base) {
		if !hasUnchangedRunBefore(base, suffix, mergedEnd) {
			return 0, 0
		}
	} else if base[b.baseEnd] == repeated {
		return 0, 0
	}
	for _, line := range base[suffix+1 : b.baseEnd] {
		if line != repeated {
			return 0, 0
		}
	}
	prefixStart := a.baseStart
	a.baseStart = suffix
	a.shift(b.baseStart - suffix)
	return prefixStart, suffix
}

// At EOF, use the preceding run as an anchor only if both sides left it whole.
func hasUnchangedRunBefore(base []string, start, mergedEnd int) bool {
	repeated := base[start]
	for start > mergedEnd && base[start-1] == repeated {
		start--
	}
	if start == mergedEnd {
		return false
	}
	anchor := base[start-1]
	for start > mergedEnd && base[start-1] == anchor {
		start--
	}
	return start > mergedEnd || mergedEnd == 0 || base[mergedEnd-1] != anchor
}

func mergeContents(working, base, incoming string, labels mergeLabels, showBase bool) (string, bool) {
	baseLines := slices.Collect(strings.Lines(base))
	workingLines := slices.Collect(strings.Lines(working))
	incomingLines := slices.Collect(strings.Lines(incoming))
	local := mergeHunks(baseLines, workingLines)
	remote := mergeHunks(baseLines, incomingLines)
	hasInsertion := func(hunk mergeHunk) bool { return !hunk.deletion() }
	deletionsOnly := !slices.ContainsFunc(local, hasInsertion) && !slices.ContainsFunc(remote, hasInsertion)
	var out strings.Builder
	conflict := false
	end := 0
	var lastLocal, lastRemote mergeHunk
	for len(local) != 0 || len(remote) != 0 {
		prefixStart, prefixEnd := alignSharedDeletion(baseLines, local, remote, end, deletionsOnly, lastLocal, lastRemote)
		if prefixStart < prefixEnd {
			appendMergeLines(&out, baseLines[end:prefixStart])
			end = prefixEnd
		}
		start := nextMergeStart(local, remote)
		appendMergeLines(&out, baseLines[end:start])
		localCount, remoteCount, nextEnd := mergeRegion(local, remote, start)
		baseRegion := baseLines[start:nextEnd]
		mine := mergeSide(baseLines, workingLines, local[:localCount], start, nextEnd)
		theirs := mergeSide(baseLines, incomingLines, remote[:remoteCount], start, nextEnd)
		switch {
		case localCount == 0:
			out.WriteString(theirs)
		case remoteCount == 0 || (mine == theirs && !showBase):
			out.WriteString(mine)
		case mine == theirs:
			fmt.Fprintf(&out, "<<<<<<< %s\n", labels.base)
			appendMergeLines(&out, baseRegion)
			fmt.Fprintf(&out, "=======\n%s>>>>>>> %s\n", theirs, labels.incoming)
			conflict = true
		default:
			fmt.Fprintf(&out, "<<<<<<< %s\n%s", labels.working, mine)
			if showBase {
				fmt.Fprintf(&out, "||||||| %s\n", labels.base)
				appendMergeLines(&out, baseRegion)
			}
			fmt.Fprintf(&out, "=======\n%s>>>>>>> %s\n", theirs, labels.incoming)
			conflict = true
		}
		end = nextEnd
		if localCount > 0 {
			lastLocal = local[localCount-1]
		}
		if remoteCount > 0 {
			lastRemote = remote[remoteCount-1]
		}
		local, remote = local[localCount:], remote[remoteCount:]
	}
	appendMergeLines(&out, baseLines[end:])
	return out.String(), conflict
}

func nextMergeStart(local, remote []mergeHunk) int {
	if len(remote) == 0 || len(local) != 0 && local[0].baseStart <= remote[0].baseStart {
		return local[0].baseStart
	}
	return remote[0].baseStart
}

// A region includes touching changes as well as changes sharing base lines.
func mergeRegion(local, remote []mergeHunk, start int) (int, int, int) {
	l, r, end := 0, 0, start
	for {
		before := end
		for l < len(local) && local[l].baseStart <= end {
			end = max(end, local[l].baseEnd)
			l++
		}
		for r < len(remote) && remote[r].baseStart <= end {
			end = max(end, remote[r].baseEnd)
			r++
		}
		if end == before {
			return l, r, end
		}
	}
}

func mergeSide(base, changed []string, hunks []mergeHunk, start, end int) string {
	var out strings.Builder
	for _, hunk := range hunks {
		appendMergeLines(&out, base[start:hunk.baseStart])
		appendMergeLines(&out, changed[hunk.changedStart:hunk.changedEnd])
		start = hunk.baseEnd
	}
	appendMergeLines(&out, base[start:end])
	return out.String()
}

func appendMergeLines(out *strings.Builder, lines []string) {
	for _, line := range lines {
		out.WriteString(line)
	}
}
