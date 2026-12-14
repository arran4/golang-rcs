package cli

import (
	"fmt"
	"strings"
)

func escapeMarkdownTableCell(value fmt.Stringer) string {
	text := value.String()
	if !strings.Contains(text, "|") {
		return text
	}
	var cell strings.Builder
	for {
		prefix, rest, found := strings.Cut(text, "|")
		cell.WriteString(prefix)
		if !found {
			return cell.String()
		}
		// Double the literal backslashes before adding the pipe escape.
		slashes := len(prefix) - len(strings.TrimRight(prefix, "\\"))
		cell.WriteString(strings.Repeat("\\", slashes+1))
		cell.WriteByte('|')
		text = rest
	}
}

func splitMarkdownTableRow(line string) []string {
	var cells []string
	var cell strings.Builder
	for {
		prefix, rest, found := strings.Cut(line, "|")
		if !found {
			cell.WriteString(prefix)
			return append(cells, strings.TrimSpace(cell.String()))
		}
		slashes := len(prefix) - len(strings.TrimRight(prefix, "\\"))
		if slashes%2 == 0 {
			cell.WriteString(prefix)
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
		} else {
			cell.WriteString(prefix[:len(prefix)-(slashes+1)/2])
			cell.WriteByte('|')
		}
		line = rest
	}
}
