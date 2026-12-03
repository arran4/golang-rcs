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

func (h mergeHunk) leftmost(base, changed []string, limit int) mergeHunk {
	for h.baseStart > limit &&
		((h.insertion() && changed[h.changedStart-1] == changed[h.changedEnd-1]) ||
			(h.deletion() && base[h.baseStart-1] == base[h.baseEnd-1])) {
		h.shift(-1)
	}
	return h
}

func mergeHunks(base, changed []string) []mergeHunk {
	hunks := linediff.Hunks(base, changed, linediff.Context(0))
	result := make([]mergeHunk, 0, len(hunks))
	for i := 0; i < len(hunks); i++ {
		hunk := hunks[i]
		edit := mergeHunk{hunk.PosX, hunk.EndX, hunk.PosY, hunk.EndY}
		preserveEditPosition := false
		if len(result) != 0 {
			if moveDeletionAcrossInsertion(base, changed, result, &edit, hunks[i+1:]) {
				if !edit.deletion() {
					result = append(result, edit)
				}
				continue
			}
			previous := &result[len(result)-1]
			left := edit.leftmost(base, changed, previous.baseEnd)
			if left.baseStart == previous.baseEnd {
				// Keep the insertion separate when this deletion can join
				// a following multi-line deletion through repeated context.
				if previous.insertion() && edit.deletion() && i+1 < len(hunks) {
					following := hunks[i+1]
					next := mergeHunk{following.PosX, following.EndX, following.PosY, following.EndY}
					if next.deletion() && next.baseEnd-next.baseStart > 1 &&
						next.leftmost(base, changed, edit.baseEnd).baseStart == edit.baseEnd {
						result = append(result, edit)
						continue
					}
				}
				previous.baseEnd = left.baseEnd
				previous.changedEnd = left.changedEnd
				continue
			}
			if replacement, ok := joinReplacementAcrossRun(base, changed, previous, edit, hunks[i+1:]); ok {
				result = append(result, replacement)
				i += 2
				continue
			}
			preserveEditPosition = foldRepeatedDeletionPrefix(base, changed, previous, &edit, hunks[i+1:])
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
			foldDeletionBetweenEdits(base, changed, previous, &edit, hunks[i+1:], len(result) == 1)
			if previous.insertion() && !edit.insertion() && !edit.deletion() {
				added := edit.changedEnd - edit.changedStart
				if slices.Equal(base[previous.baseEnd:edit.baseStart], changed[previous.changedEnd+added:edit.changedEnd]) {
					// Keep the matched gap unchanged by assigning the
					// replacement's added lines to the earlier insertion.
					previous.changedEnd += added
					edit.changedStart = edit.changedEnd
				}
			}
			if previous.baseEnd-previous.baseStart == 1 &&
				previous.changedEnd-previous.changedStart == 1 &&
				edit.deletion() && edit.baseEnd-edit.baseStart == 1 &&
				edit.baseStart-previous.baseEnd == 1 &&
				changed[previous.changedStart] == base[previous.baseEnd] {
				// The earlier inserted line can match the intervening
				// context. Assign the extra copy to the later deletion.
				previous.changedEnd--
				edit.changedStart--
			}
			if edit.deletion() && !previous.insertion() && !previous.deletion() {
				anchor := unchangedRunStart(base, edit.baseStart, previous.baseEnd)
				added := changed[previous.changedEnd-1]
				// A replacement that adds to the start of the anchor run
				// changes that run even if its base lines are still present.
				preserveEditPosition = anchor < 0 || anchor == previous.baseEnd && added == base[anchor]
				// A shorter replacement at the start can anchor a single
				// deletion in the next run when another edit follows it.
				if anchor < 0 && i+1 < len(hunks) && previous.baseStart == 0 &&
					edit.baseEnd-edit.baseStart == 1 &&
					previous.baseEnd > previous.changedEnd-previous.changedStart &&
					base[0] != base[edit.baseStart] && added != base[0] && added != base[edit.baseStart] &&
					!slices.ContainsFunc(base[:edit.baseStart], func(line string) bool { return line != base[0] }) {
					preserveEditPosition = false
				}
			}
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
		// Keep an insertion at the run it extends. A deletion can still
		// move to join the next change.
		if !preserveEditPosition || edit.deletion() && hasNext && shifted.baseEnd == limit {
			edit = shifted
		}
		result = append(result, edit)
	}
	return result
}

// moveDeletionAcrossInsertion joins deleted lines across an insertion into a
// repeated run. The insertion stays in the same place in the changed input
// while the intervening lines match at later base coordinates.
func moveDeletionAcrossInsertion(base, changed []string, prior []mergeHunk, edit *mergeHunk, following []linediff.Hunk[string]) bool {
	if len(prior) < 2 || edit.insertion() || edit.baseEnd-edit.baseStart > 2 {
		return false
	}
	earlier, insertion := &prior[len(prior)-2], &prior[len(prior)-1]
	if !earlier.deletion() || earlier.baseEnd-earlier.baseStart != 1 ||
		!insertion.insertion() || insertion.changedEnd-insertion.changedStart != 1 ||
		earlier.baseEnd >= insertion.baseStart || insertion.baseEnd >= edit.baseStart {
		return false
	}
	repeated := base[earlier.baseEnd]
	inserted := changed[insertion.changedStart]
	if base[earlier.baseEnd-1] == repeated || inserted == repeated ||
		slices.ContainsFunc(base[earlier.baseEnd:edit.baseEnd], func(line string) bool { return line != repeated }) {
		return false
	}
	if !edit.deletion() &&
		(edit.changedEnd-edit.changedStart != 1 || changed[edit.changedStart] == repeated) {
		return false
	}
	if len(following) != 0 {
		next := following[0].PosX
		// A later edit in this run can change how the deletions group.
		if next < len(base) && base[next] == repeated &&
			!slices.ContainsFunc(base[edit.baseEnd:next], func(line string) bool { return line != repeated }) {
			return false
		}
	}
	count := edit.baseEnd - edit.baseStart
	earlier.baseEnd += count
	insertion.baseStart += count
	insertion.baseEnd += count
	edit.baseStart = edit.baseEnd
	return true
}

// joinReplacementAcrossRun can use the earlier insertion to replace the
// removed line and assign the repeated added lines to the later replacement.
func joinReplacementAcrossRun(base, changed []string, previous *mergeHunk, edit mergeHunk, following []linediff.Hunk[string]) (mergeHunk, bool) {
	if !previous.insertion() || edit.baseEnd-edit.baseStart != 1 ||
		edit.deletion() || len(following) < 2 {
		return mergeHunk{}, false
	}
	insertion, deletion := following[0], following[1]
	if insertion.PosX != insertion.EndX || deletion.PosY != deletion.EndY ||
		deletion.EndX-deletion.PosX != 1 || edit.changedEnd-edit.changedStart != deletion.PosX-insertion.PosX {
		return mergeHunk{}, false
	}
	removed, repeated := base[edit.baseStart], base[edit.baseEnd]
	if removed == repeated || base[deletion.PosX] == repeated ||
		slices.ContainsFunc(base[previous.baseEnd:edit.baseStart], func(line string) bool { return line != removed }) ||
		slices.ContainsFunc(base[edit.baseEnd:deletion.PosX], func(line string) bool { return line != repeated }) ||
		slices.ContainsFunc(changed[edit.changedStart:edit.changedEnd], func(line string) bool { return line != repeated }) {
		return mergeHunk{}, false
	}
	previous.baseEnd++
	return mergeHunk{deletion.PosX, deletion.EndX, insertion.PosY, deletion.EndY}, true
}

// foldRepeatedDeletionPrefix moves a deletion across identical context to
// join an earlier deletion while leaving the matched lines intact. It reports
// whether the remaining insertion belongs at the start of the next run.
func foldRepeatedDeletionPrefix(base, changed []string, previous, edit *mergeHunk, following []linediff.Hunk[string]) bool {
	if !previous.deletion() || edit.insertion() {
		return false
	}
	repeated := base[edit.baseStart]
	if base[previous.baseEnd-1] == repeated ||
		slices.ContainsFunc(base[previous.baseEnd:edit.baseStart], func(line string) bool { return line != repeated }) {
		return false
	}
	anchorInsertion := false
	prefixEnd := edit.baseStart
	for prefixEnd < edit.baseEnd && base[prefixEnd] == repeated {
		prefixEnd++
	}
	if edit.deletion() {
		// Keep the remaining deletion available to join the insertion
		// inside the next run.
		if prefixEnd == edit.baseEnd || prefixEnd-edit.baseStart != 1 ||
			previous.baseEnd-previous.baseStart != 1 || len(following) == 0 {
			return false
		}
		next := following[0]
		suffixLine := base[prefixEnd]
		if next.PosX != next.EndX || next.PosX == len(base) || base[next.PosX] != suffixLine ||
			slices.ContainsFunc(base[prefixEnd:next.PosX], func(line string) bool { return line != suffixLine }) {
			return false
		}
	} else {
		// A replacement can split inside a run or add copies to the next
		// run at the boundary.
		if prefixEnd != edit.baseEnd || edit.baseEnd == len(base) || changed[edit.changedEnd-1] == repeated {
			return false
		}
		followingLine := base[edit.baseEnd]
		anchorInsertion = followingLine != repeated &&
			!slices.ContainsFunc(changed[edit.changedStart:edit.changedEnd], func(line string) bool { return line != followingLine })
		if followingLine != repeated && !anchorInsertion {
			return false
		}
		// A nearby deletion uses the replacement as an alignment boundary.
		if len(following) != 0 {
			next := following[0]
			if next.PosY == next.EndY && unchangedRunStart(base, next.PosX, edit.baseEnd) < 0 {
				return false
			}
		}
	}
	previous.baseEnd += prefixEnd - edit.baseStart
	edit.baseStart = prefixEnd
	return anchorInsertion
}

// foldDeletionBetweenEdits lets the two lines of a grouped deletion join
// the edits on either side when repeated context supports both moves.
func foldDeletionBetweenEdits(base, changed []string, previous, edit *mergeHunk, following []linediff.Hunk[string], firstEdit bool) {
	priorInsertion := previous.insertion() && previous.changedEnd-previous.changedStart == 1
	priorDeletion := previous.deletion() && previous.baseEnd-previous.baseStart == 2 &&
		base[previous.baseStart] == base[previous.baseStart+1]
	if !priorInsertion && !priorDeletion || !edit.deletion() || edit.baseEnd-edit.baseStart != 2 || len(following) == 0 {
		return
	}
	prefix, suffix := base[edit.baseStart], base[edit.baseStart+1]
	next := following[0]
	if prefix == suffix || priorDeletion && base[previous.baseStart] == prefix ||
		slices.ContainsFunc(base[previous.baseEnd:edit.baseStart], func(line string) bool { return line != prefix }) ||
		slices.ContainsFunc(base[edit.baseStart+1:next.PosX], func(line string) bool { return line != suffix }) {
		return
	}

	if next.PosX == next.EndX {
		// The insertion inside the second run copies a line from the
		// next run.
		if next.PosX == len(base) || base[next.PosX] != suffix || next.EndY-next.PosY != 1 {
			return
		}
		end := next.PosX
		for end < len(base) && base[end] == suffix {
			end++
		}
		if end == len(base) || changed[next.PosY] != base[end] {
			return
		}
	} else {
		// The final deletion begins another run and leaves a copy there.
		if !priorInsertion || len(following) != 1 || next.PosY != next.EndY || next.EndX-next.PosX != 1 ||
			next.EndX == len(base) || base[next.PosX] == suffix || base[next.PosX] != base[next.EndX] {
			return
		}
		start := previous.baseEnd
		for start > 0 && base[start-1] == prefix {
			start--
		}
		inserted := changed[previous.changedStart]
		copiesEarlierRun := start > 0 && inserted == base[start-1]
		copiesNextRun := firstEdit && inserted == suffix
		if !copiesEarlierRun && !copiesNextRun {
			return
		}
	}
	previous.baseEnd++
	edit.baseStart++
}

// alignSharedDeletion recognizes deletions within a run of the same line when
// unchanged context anchors the run. It returns any separate deletion prefix
// that must be applied before the shared edit.
func alignSharedDeletion(base []string, local, remote []mergeHunk, mergedEnd int, deletionsOnly bool, lastLocal, lastRemote mergeHunk) (int, int) {
	if len(local) == 0 || len(remote) == 0 {
		return 0, 0
	}
	if local[0].baseStart == remote[0].baseStart {
		alignSharedDeletionPrefix(base, local, remote)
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
		if unchangedRunStart(base, suffix, mergedEnd) < 0 {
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

// alignSharedDeletionPrefix compares deletions spanning two runs when one
// side grouped part of the deletion with a later change.
func alignSharedDeletionPrefix(base []string, local, remote []mergeHunk) {
	shorter, longer := local, remote
	if local[0].baseEnd > remote[0].baseEnd {
		shorter, longer = remote, local
	}
	a, b := &shorter[0], longer[0]
	if !a.deletion() || !b.deletion() || a.baseEnd-a.baseStart != 1 || b.baseEnd-a.baseEnd != 1 ||
		len(shorter) < 2 || len(longer) < 2 {
		return
	}
	next := &shorter[1]
	line := base[a.baseEnd]
	if !next.deletion() || next.baseEnd-next.baseStart < 2 || next.baseStart <= b.baseEnd ||
		base[a.baseStart] == line ||
		slices.ContainsFunc(base[a.baseEnd:next.baseStart+1], func(value string) bool { return value != line }) {
		return
	}
	split := next.baseStart + 1
	for split < next.baseEnd && base[split] == line {
		split++
	}
	if split == next.baseEnd {
		return
	}
	// With two deleted lines in each of three runs, the later group
	// retains one line from the middle run.
	if split-next.baseStart == 2 && next.baseEnd-split == 2 && len(shorter) > 2 &&
		shorter[2].baseEnd-shorter[2].baseStart == 2 {
		split--
	}
	if longer[len(longer)-1].baseEnd >= split {
		return
	}
	a.baseEnd += split - next.baseStart
	next.baseStart = split
}

// unchangedRunStart locates the preceding run of a distinct line. It returns
// -1 if the last edit touched that run.
func unchangedRunStart(base []string, start, mergedEnd int) int {
	repeated := base[start]
	for start > mergedEnd && base[start-1] == repeated {
		start--
	}
	if start == mergedEnd {
		return -1
	}
	anchor := base[start-1]
	for start > mergedEnd && base[start-1] == anchor {
		start--
	}
	if start == mergedEnd && mergedEnd > 0 && base[mergedEnd-1] == anchor {
		return -1
	}
	return start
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
