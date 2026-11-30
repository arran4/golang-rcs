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

func mergeContents(working, base, incoming string, labels mergeLabels, showBase bool) (string, bool) {
	baseLines := slices.Collect(strings.Lines(base))
	workingLines := slices.Collect(strings.Lines(working))
	incomingLines := slices.Collect(strings.Lines(incoming))
	local := linediff.Hunks(baseLines, workingLines, linediff.Context(0))
	remote := linediff.Hunks(baseLines, incomingLines, linediff.Context(0))
	var out strings.Builder
	conflict := false
	end := 0
	for len(local) != 0 || len(remote) != 0 {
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
		local, remote = local[localCount:], remote[remoteCount:]
	}
	appendMergeLines(&out, baseLines[end:])
	return out.String(), conflict
}

func nextMergeStart(local, remote []linediff.Hunk[string]) int {
	if len(remote) == 0 || len(local) != 0 && local[0].PosX <= remote[0].PosX {
		return local[0].PosX
	}
	return remote[0].PosX
}

// A region includes touching changes as well as changes sharing base lines.
func mergeRegion(local, remote []linediff.Hunk[string], start int) (int, int, int) {
	l, r, end := 0, 0, start
	for {
		before := end
		for l < len(local) && local[l].PosX <= end {
			end = max(end, local[l].EndX)
			l++
		}
		for r < len(remote) && remote[r].PosX <= end {
			end = max(end, remote[r].EndX)
			r++
		}
		if end == before {
			return l, r, end
		}
	}
}

func mergeSide(base, changed []string, hunks []linediff.Hunk[string], start, end int) string {
	var out strings.Builder
	for _, hunk := range hunks {
		appendMergeLines(&out, base[start:hunk.PosX])
		appendMergeLines(&out, changed[hunk.PosY:hunk.EndY])
		start = hunk.EndX
	}
	appendMergeLines(&out, base[start:end])
	return out.String()
}

func appendMergeLines(out *strings.Builder, lines []string) {
	for _, line := range lines {
		out.WriteString(line)
	}
}
