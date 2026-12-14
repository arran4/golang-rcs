package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	rcs "github.com/arran4/golang-rcs"
)

func readWorkingSymbolRevision(rt *Runtime, archive string) (string, error) {
	dir, base := filepath.Split(filepath.Clean(archive))
	working, ok := strings.CutSuffix(base, ",v")
	inRCS := filepath.Base(dir) == "RCS"
	if (!inRCS && !ok) || working == "" {
		return "", fmt.Errorf("cannot derive working file from archive name %q", archive)
	}
	if inRCS {
		dir = filepath.Dir(filepath.Clean(dir))
	}
	path := filepath.Join(dir, working)
	content, err := rt.fs().ReadFile(rt.path(path))
	if err != nil {
		return "", fmt.Errorf("read working file %s: %w", path, err)
	}
	keywords, err := parseWorkingRevisionKeywords(string(content))
	if err != nil {
		return "", fmt.Errorf("read working revision from %s: %w", path, err)
	}
	return keywords.revision, nil
}

type workingRevisionKeywords struct {
	revision string
	name     string
}

func workingRevisionAt(path, content string) (workingRevisionKeywords, error) {
	keywords, err := parseWorkingRevisionKeywords(content)
	if err == nil && keywords.revision == "" {
		err = fmt.Errorf("working file lacks revision number")
	}
	if err != nil {
		return workingRevisionKeywords{}, fmt.Errorf("read working revision from %s: %w", path, err)
	}
	return keywords, nil
}

func (keywords workingRevisionKeywords) resolve(selector string) string {
	if selector == "$" {
		return keywords.revision
	}
	return selector
}

// Like GNU rcs -nname:$, read expanded working-file keywords in order.
// An empty mandatory value suppresses the symbol assignment.
func parseWorkingRevisionKeywords(content string) (workingRevisionKeywords, error) {
	var keywords workingRevisionKeywords
	for {
		_, after, ok := strings.Cut(content, "$")
		if !ok {
			break
		}
		content = after
		colon := strings.IndexAny(after, ":$\r\n")
		if colon < 0 || colon+1 == len(after) || after[colon] != ':' || !isKeywordBlank(after[colon+1]) {
			continue
		}
		name := after[:colon]
		var fieldsRequired int
		switch name {
		case "Revision", "Author", "State", "Name", "Locker":
			fieldsRequired = 1
		case "Date":
			fieldsRequired = 2
		case "Id", "Header":
			fieldsRequired = 6
		default:
			continue
		}
		value, rest, closed := strings.Cut(after[colon+2:], "$")
		if !closed || value == "" || !isKeywordBlank(value[len(value)-1]) || strings.ContainsAny(value, "\r\n") {
			return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
		}
		content = rest
		fields := strings.Split(strings.ReplaceAll(value[:len(value)-1], "\t", " "), " ")
		if len(fields) < fieldsRequired {
			return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
		}
		if len(fields) == 1 && fields[0] == "" && (name == "Name" || name == "Locker") {
			if name == "Name" {
				keywords.name = ""
			}
			continue
		}
		if slices.Contains(fields[:fieldsRequired], "") {
			return workingRevisionKeywords{}, nil
		}
		header := name == "Id" || name == "Header"
		if !header && len(fields) != fieldsRequired {
			return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
		}
		switch name {
		case "Revision", "Id", "Header":
			found := fields[0]
			if header {
				if !validKeywordIdentifier(fields[4], rcs.ScanTokenId) || !validKeywordIdentifier(fields[5], rcs.ScanTokenId) {
					return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
				}
				found = fields[1]
			}
			if !isWorkingRevisionNumber(found) {
				return workingRevisionKeywords{}, fmt.Errorf("invalid revision number %q in %s keyword", found, name)
			}
			keywords.revision = found
		case "Author", "State":
			if !validKeywordIdentifier(fields[0], rcs.ScanTokenId) {
				return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
			}
		case "Name":
			if !validKeywordIdentifier(fields[0], rcs.ScanTokenSym) {
				return workingRevisionKeywords{}, fmt.Errorf("malformed %s keyword", name)
			}
			keywords.name = fields[0]
		}
	}
	if keywords.revision == "" {
		return workingRevisionKeywords{}, fmt.Errorf("working file lacks revision number")
	}
	return keywords, nil
}

func isKeywordBlank(ch byte) bool {
	return ch == ' ' || ch == '\t'
}

func isWorkingRevisionNumber(value string) bool {
	parts := strings.Split(value, ".")
	return len(parts)%2 == 0 && !slices.ContainsFunc(parts, func(part string) bool {
		return part == "" || strings.ContainsFunc(part, func(r rune) bool {
			return r < '0' || r > '9'
		})
	})
}

func validKeywordIdentifier(value string, scan func(*rcs.Scanner) (string, error)) bool {
	if !utf8.ValidString(value) {
		return false
	}
	identifier, err := scan(rcs.NewScanner(strings.NewReader(value)))
	return err == nil && identifier == value
}
