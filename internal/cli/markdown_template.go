package cli

import (
	_ "embed"
	"strings"
	"text/template"
)

//go:embed markdown.tmpl
var markdownTmpl string

// Normalize the template's line endings before inserting archive content.
var markdownTemplate = template.Must(template.New("markdown").Funcs(template.FuncMap{
	"phrases": markdownRevisionPhrases,
	"quote": func(content string) string {
		var sb strings.Builder
		// A final empty quote represents the line after a trailing LF.
		for line := range strings.SplitSeq(content, "\n") {
			sb.WriteString("> ")
			sb.WriteString(line)
			sb.WriteByte('\n')
		}
		return sb.String()
	},
	"tableCell": escapeMarkdownTableCell,
}).Parse(strings.ReplaceAll(markdownTmpl, "\r\n", "\n")))
