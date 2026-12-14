package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	linediff "znkr.io/diff"
)

func renderDiff(left, right, leftLabel, rightLabel string, text bool, format diffFormat) string {
	if !text && (strings.ContainsRune(left, 0) || strings.ContainsRune(right, 0)) {
		return fmt.Sprintf("Binary files %s and %s differ\n", leftLabel, rightLabel)
	}
	before, after := slices.Collect(strings.Lines(left)), slices.Collect(strings.Lines(right))
	context := min(format.context, max(len(before), len(after)))
	hunks := linediff.Hunks(before, after, linediff.Context(context))
	if len(hunks) == 0 {
		return ""
	}
	var output strings.Builder
	switch format.style {
	case 'u':
		fmt.Fprintf(&output, "--- %s\n+++ %s\n", leftLabel, rightLabel)
	case 'c':
		fmt.Fprintf(&output, "*** %s\n--- %s\n", leftLabel, rightLabel)
	}
	for _, hunk := range hunks {
		switch format.style {
		case 'u':
			writeUnifiedHunk(&output, hunk)
		case 'c':
			writeContextHunk(&output, hunk)
		case 'n':
			if hunk.PosX != hunk.EndX {
				fmt.Fprintf(&output, "d%d %d\n", hunk.PosX+1, hunk.EndX-hunk.PosX)
			}
			if hunk.PosY != hunk.EndY {
				fmt.Fprintf(&output, "a%d %d\n", hunk.EndX, hunk.EndY-hunk.PosY)
				for _, line := range after[hunk.PosY:hunk.EndY] {
					output.WriteString(line)
				}
			}
		default:
			writeNormalHunk(&output, hunk, before, after)
		}
	}
	return output.String()
}

func writeNormalHunk(out *strings.Builder, hunk linediff.Hunk[string], before, after []string) {
	operation := 'c'
	switch {
	case hunk.PosX == hunk.EndX:
		operation = 'a'
	case hunk.PosY == hunk.EndY:
		operation = 'd'
	}
	fmt.Fprintf(out, "%s%c%s\n", diffRange(hunk.PosX, hunk.EndX), operation, diffRange(hunk.PosY, hunk.EndY))
	for _, line := range before[hunk.PosX:hunk.EndX] {
		writeDiffLine(out, "< ", line)
	}
	if operation == 'c' {
		out.WriteString("---\n")
	}
	for _, line := range after[hunk.PosY:hunk.EndY] {
		writeDiffLine(out, "> ", line)
	}
}

func diffRange(start, end int) string {
	if start == end {
		return strconv.Itoa(start)
	}
	if end == start+1 {
		return strconv.Itoa(end)
	}
	return fmt.Sprintf("%d,%d", start+1, end)
}

func unifiedRange(start, end int) string {
	if start == end {
		return fmt.Sprintf("%d,0", start)
	}
	if end == start+1 {
		return strconv.Itoa(end)
	}
	return fmt.Sprintf("%d,%d", start+1, end-start)
}

func writeUnifiedHunk(out *strings.Builder, hunk linediff.Hunk[string]) {
	fmt.Fprintf(out, "@@ -%s +%s @@\n", unifiedRange(hunk.PosX, hunk.EndX), unifiedRange(hunk.PosY, hunk.EndY))
	for _, edit := range hunk.Edits {
		switch edit.Op {
		case linediff.Delete:
			writeDiffLine(out, "-", edit.X)
		case linediff.Insert:
			writeDiffLine(out, "+", edit.Y)
		case linediff.Match:
			writeDiffLine(out, " ", edit.X)
		}
	}
}

func writeContextHunk(out *strings.Builder, hunk linediff.Hunk[string]) {
	var before, after strings.Builder
	removed, added := false, false
	for i := 0; i < len(hunk.Edits); {
		if edit := hunk.Edits[i]; edit.Op == linediff.Match {
			writeDiffLine(&before, "  ", edit.X)
			writeDiffLine(&after, "  ", edit.Y)
			i++
			continue
		}
		end := i
		hasDelete, hasInsert := false, false
		for end < len(hunk.Edits) && hunk.Edits[end].Op != linediff.Match {
			hasDelete = hasDelete || hunk.Edits[end].Op == linediff.Delete
			hasInsert = hasInsert || hunk.Edits[end].Op == linediff.Insert
			end++
		}
		deleteMark, insertMark := "- ", "+ "
		if hasDelete && hasInsert {
			deleteMark, insertMark = "! ", "! "
		}
		for _, edit := range hunk.Edits[i:end] {
			if edit.Op == linediff.Delete {
				writeDiffLine(&before, deleteMark, edit.X)
			} else {
				writeDiffLine(&after, insertMark, edit.Y)
			}
		}
		removed, added = removed || hasDelete, added || hasInsert
		i = end
	}
	fmt.Fprintf(out, "***************\n*** %s ****\n", diffRange(hunk.PosX, hunk.EndX))
	if removed {
		out.WriteString(before.String())
	}
	fmt.Fprintf(out, "--- %s ----\n", diffRange(hunk.PosY, hunk.EndY))
	if added {
		out.WriteString(after.String())
	}
}

func writeDiffLine(out *strings.Builder, prefix, line string) {
	out.WriteString(prefix)
	out.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		out.WriteString("\n\\ No newline at end of file\n")
	}
}
