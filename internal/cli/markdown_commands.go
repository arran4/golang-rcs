package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	rcs "github.com/arran4/golang-rcs"
)

// ToMarkdownCommand is a subcommand `gorcs to-markdown` -- Convert an RCS archive to Markdown
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	files: ... List of files to process, or - for stdin
func ToMarkdownCommand(rt *Runtime, output string, force bool, files ...string) error {
	return toMarkdownWithRuntime(rt, output, force, files...)
}

func ToMarkdown(output string, force bool, files ...string) error {
	return toMarkdownWithRuntime(nil, output, force, files...)
}

func toMarkdownWithRuntime(rt *Runtime, output string, force bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	return runToMarkdownWithRuntime(rt, output, force, files...)
}

func runToMarkdown(stdin io.Reader, stdout io.Writer, output string, force bool, files ...string) error {
	return runToMarkdownWithRuntime(&Runtime{Stdin: stdin, Stdout: stdout}, output, force, files...)
}

func runToMarkdownWithRuntime(rt *Runtime, output string, force bool, files ...string) error {
	if output != "" && output != "-" && len(files) > 1 {
		return fmt.Errorf("cannot specify output file with multiple input files")
	}
	for _, fn := range files {
		if err := processFileToMarkdown(rt, fn, output, force); err != nil {
			return err
		}
	}
	return nil
}

func processFileToMarkdown(rt *Runtime, fn string, output string, force bool) error {
	if output == "" {
		output = "-"
		if fn != "-" {
			output = fn + ".md"
		}
	}
	write, err := prepareConversionOutput(output, force, rt)
	if err != nil {
		return err
	}
	f, err := openMarkdownInput(rt, fn, false)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	r, err := rcs.ParseFile(f)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}

	outString, err := rcsFileToMarkdown(r)
	if err != nil {
		return fmt.Errorf("error converting %s to markdown: %w", fn, err)
	}
	return write([]byte(outString))
}

func rcsFileToMarkdown(f *rcs.File) (string, error) {
	var sb strings.Builder

	contentsMap := make(map[string]*rcs.RevisionContent)
	for _, rc := range f.RevisionContents {
		contentsMap[rc.Revision] = rc
	}

	t, err := markdownTemplate.Clone()
	if err != nil {
		return "", fmt.Errorf("failed to clone template: %w", err)
	}

	type RevisionPair struct {
		Head    *rcs.RevisionHead
		Content *rcs.RevisionContent
	}

	var revisions []RevisionPair
	for _, rh := range f.RevisionHeads {
		rev := rh.Revision.String()
		rc := contentsMap[rev]
		if rc == nil {
			rc = &rcs.RevisionContent{}
		}
		revisions = append(revisions, RevisionPair{Head: rh, Content: rc})
	}

	data := struct {
		*rcs.File
		Revisions []RevisionPair
	}{
		File:      f,
		Revisions: revisions,
	}

	if err := t.Execute(&sb, data); err != nil {
		return "", err
	}

	return sb.String(), nil
}

// FromMarkdownCommand is a subcommand `gorcs from-markdown` -- Convert Markdown to an RCS archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func FromMarkdownCommand(rt *Runtime, output string, force, useMmap, globalMmap bool, files ...string) error {
	return fromMarkdownWithRuntime(rt, output, force, useMmap || globalMmap, files...)
}

func FromMarkdown(output string, force, useMmap bool, files ...string) error {
	return fromMarkdownWithRuntime(nil, output, force, useMmap, files...)
}

func fromMarkdownWithRuntime(rt *Runtime, output string, force, useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	return runFromMarkdownWithRuntime(rt, output, force, useMmap, files...)
}

func runFromMarkdown(stdin io.Reader, stdout io.Writer, output string, force, useMmap bool, files ...string) error {
	return runFromMarkdownWithRuntime(&Runtime{Stdin: stdin, Stdout: stdout}, output, force, useMmap, files...)
}

func runFromMarkdownWithRuntime(rt *Runtime, output string, force, useMmap bool, files ...string) error {
	if output != "" && output != "-" && len(files) > 1 {
		return fmt.Errorf("cannot specify output file with multiple input files")
	}
	for _, fn := range files {
		if err := processFileFromMarkdown(rt, fn, output, force, useMmap); err != nil {
			return err
		}
	}
	return nil
}

func processFileFromMarkdown(rt *Runtime, fn string, output string, force, useMmap bool) error {
	if output == "" {
		output = "-"
		if fn != "-" {
			output = strings.TrimSuffix(fn, ".md")
			if !strings.HasSuffix(output, ",v") {
				output += ",v"
			}
		}
	}
	write, err := prepareConversionOutput(output, force, rt)
	if err != nil {
		return err
	}
	f, err := openMarkdownInput(rt, fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file %s: %w", fn, err)
	}
	r, err := parseMarkdownFile(f)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("error parsing markdown %s: %w", fn, err)
	}

	return write([]byte(r.String()))
}

func openMarkdownInput(rt *Runtime, filename string, useMmap bool) (io.ReadCloser, error) {
	return OpenFile(filename, useMmap, rt)
}

const (
	stateStart = iota
	stateHeader
	stateDescription
	stateRevisions
	stateRevision
	stateLog
	stateText
	statePhrases
)

func parseMarkdownFile(r io.Reader) (*rcs.File, error) {
	reader := bufio.NewReader(r)

	f := rcs.NewFile()
	f.Access = true
	var state = stateStart
	var subState string

	var currentContent *rcs.RevisionContent
	var currentHead *rcs.RevisionHead
	revisionHeads := make(map[string]*rcs.RevisionHead)
	phraseSections := make(map[string]bool)

	var multilineBuilder strings.Builder
	inQuote := false

	commitQuote := func() error {
		inQuote = false
		content := strings.TrimSuffix(multilineBuilder.String(), "\n")

		switch state {
		case stateDescription:
			f.Description = content
			state = stateStart
		case stateLog:
			if currentContent != nil {
				currentContent.Log = content
			}
			state = stateRevision
		case stateText:
			if currentContent != nil {
				currentContent.Text = content
			}
			state = stateRevision
		case statePhrases:
			if err := parseMarkdownRevisionPhrases(currentHead, content); err != nil {
				return fmt.Errorf("revision %s: %w", currentHead.Revision, err)
			}
			state = stateRevision
		case stateHeader:
			switch subState {
			case "Comment":
				f.Comment = content
			case "Integrity":
				f.Integrity = content
			}
		}
		multilineBuilder.Reset()
		return nil
	}

	var lineEnding string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return nil, err
			}
			if line == "" {
				break
			}
		}
		trimmed := strings.TrimSpace(line)
		if lineEnding == "" && trimmed != "" {
			// The first nonblank line determines the Markdown document's
			// separator. Any additional carriage return belongs to the quote.
			lineEnding = "\n"
			if strings.HasSuffix(line, "\r\n") {
				lineEnding = "\r\n"
			}
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, lineEnding), "\n")

		// Check if we expect a quote
		expectingQuote := state == stateDescription || state == stateLog || state == stateText ||
			state == statePhrases || (state == stateHeader && (subState == "Comment" || subState == "Integrity"))

		if expectingQuote && strings.HasPrefix(trimmed, ">") {
			inQuote = true
			quote := strings.TrimLeftFunc(line, unicode.IsSpace)
			content := strings.TrimPrefix(quote[1:], " ")
			multilineBuilder.WriteString(content)
			multilineBuilder.WriteByte('\n')
			continue
		}

		// If we were quoting, but this line is not a quote, or we are not expecting one anymore
		if inQuote {
			if err := commitQuote(); err != nil {
				return nil, err
			}
		}

		if trimmed == "" {
			continue
		}
		if state == statePhrases {
			return nil, fmt.Errorf("revision %s: missing revision phrase block", currentHead.Revision)
		}

		if strings.HasPrefix(line, "# RCS File") {
			continue
		}
		if strings.HasPrefix(line, "## Header") {
			state = stateHeader
			subState = ""
			continue
		}
		if strings.HasPrefix(line, "## Description") {
			state = stateDescription
			subState = ""
			continue
		}
		if strings.HasPrefix(line, "## Revisions") {
			state = stateRevisions
			subState = ""
			continue
		}

		if strings.HasPrefix(line, "### ") {
			revStr := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			revStr = strings.Trim(revStr, "`")

			found := false
			for _, rc := range f.RevisionContents {
				if rc.Revision == revStr {
					currentContent = rc
					found = true
					break
				}
			}
			if !found {
				currentContent = &rcs.RevisionContent{Revision: revStr}
				f.RevisionContents = append(f.RevisionContents, currentContent)
			}
			state = stateRevision
			currentHead = revisionHeads[revStr]
			subState = ""
			continue
		}

		if line == "#### Phrases" && state == stateRevision {
			revision := currentContent.Revision
			if currentHead == nil {
				return nil, fmt.Errorf("revision %s has phrases but no revision table entry", revision)
			}
			if phraseSections[revision] {
				return nil, fmt.Errorf("duplicate phrase block for revision %s", revision)
			}
			phraseSections[revision] = true
			state = statePhrases
			continue
		}

		if strings.HasPrefix(line, "#### Log") && state == stateRevision {
			state = stateLog
			continue
		}
		if strings.HasPrefix(line, "#### Text") && state == stateRevision {
			state = stateText
			continue
		}

		if state == stateHeader && strings.HasPrefix(trimmed, ":") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, ":"))
			unquote := func(s string) string {
				return strings.Trim(s, "`")
			}

			switch subState {
			case "Head":
				f.Head = unquote(val)
			case "Branch":
				f.Branch = unquote(val)
			case "Strict":
				switch val {
				case "true":
					f.Strict = true
				case "false":
					f.Strict = false
				}
			case "Expand":
				f.Expand = unquote(val)
			case "Access":
				f.AccessUsers = append(f.AccessUsers, unquote(val))
			case "Symbols":
				parts := strings.SplitN(val, ":", 2)
				if len(parts) == 2 {
					f.Symbols = append(f.Symbols, &rcs.Symbol{Name: unquote(strings.TrimSpace(parts[0])), Revision: unquote(strings.TrimSpace(parts[1]))})
				}
			case "Locks":
				parts := strings.SplitN(val, ":", 2)
				if len(parts) == 2 {
					f.Locks = append(f.Locks, &rcs.Lock{User: unquote(strings.TrimSpace(parts[0])), Revision: unquote(strings.TrimSpace(parts[1]))})
				}
			}
			continue
		}

		if state == stateHeader && trimmed != "" && !strings.HasPrefix(trimmed, ":") {
			subState = strings.TrimSpace(trimmed)
			continue
		}

		if state == stateRevisions && strings.HasPrefix(trimmed, "|") {
			cols := splitMarkdownTableRow(trimmed)
			if len(cols) < 8 {
				continue
			}
			if len(cols) > 9 || (len(cols) == 9 && cols[8] != "") {
				return nil, errors.New("too many revision table columns")
			}

			// Clean column 1: `[`1.2`](#1.2)` or `1.2` or `[1.2](#1.2)`
			// We want to extract just the revision number.
			rawRev := cols[1]

			// Remove backticks
			// If it's a link: [text](url)
			if strings.HasPrefix(rawRev, "[") && strings.Contains(rawRev, "](") {
				// Extract text part [text]
				idx := strings.LastIndex(rawRev, "](")
				if idx > 1 {
					rawRev = rawRev[1:idx]
				}
			}

			rev := strings.Trim(rawRev, "`")
			if rev == "Revision" || strings.HasPrefix(rev, ":") || rev == "" {
				continue
			}

			rh := &rcs.RevisionHead{
				Revision: rcs.Num(rev),
				Date:     rcs.DateTime(cols[2]),
				Author:   rcs.ID(cols[3]),
				State:    rcs.ID(cols[4]),
			}

			branchesStr := cols[5]
			if branchesStr != "" {
				bs := strings.Fields(branchesStr)
				for _, b := range bs {
					rh.Branches = append(rh.Branches, rcs.Num(strings.Trim(b, "`")))
				}
			}

			rh.NextRevision = rcs.Num(strings.Trim(cols[6], "`"))
			rh.CommitID = rcs.Sym(strings.Trim(cols[7], "`"))

			f.RevisionHeads = append(f.RevisionHeads, rh)
			revisionHeads[rev] = rh

			exists := false
			for _, rc := range f.RevisionContents {
				if rc.Revision == rev {
					exists = true
					break
				}
			}
			if !exists {
				f.RevisionContents = append(f.RevisionContents, &rcs.RevisionContent{Revision: rev})
			}

			continue
		}
	}

	if inQuote {
		if err := commitQuote(); err != nil {
			return nil, err
		}
	}
	if state == statePhrases {
		return nil, fmt.Errorf("revision %s: missing revision phrase block", currentHead.Revision)
	}

	return f, nil
}
