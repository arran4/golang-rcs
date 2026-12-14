package rcs

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/arran4/golang-rcs/internal/checkout"
)

// WithKeywordMode enables keyword substitution in Checkout. Use "kv", "kvl",
// "k", "o", "b", or "v". An empty mode uses the archive's mode, or "kv"
// when the archive does not specify one.
type WithKeywordMode string

// WithKeywordSet replaces the set of keywords recognized by Checkout.
// An empty set disables recognition. Later WithKeyword options extend the set.
type WithKeywordSet []string

// WithKeyword adds an individual standard RCS keyword to the current set.
type WithKeyword string

// WithKeywordSource supplies the archive pathname used by path-related
// substitutions. WithKeywordSource should usually contain an absolute path.
type WithKeywordSource string

// WithKeywordZone formats substituted dates in the supplied time zone.
// Archive revision timestamps are interpreted as UTC.
type WithKeywordZone struct{ *time.Location }

var standardKeywords = []string{
	"Author", "Date", "Header", "Id", "Locker", "Log",
	"Name", "RCSfile", "Revision", "Source", "State",
}

var keywordPathEscapes = strings.NewReplacer(
	`\`, `\\`, " ", `\040`, "\t", `\t`, "\n", `\n`, "$", `\044`,
)

type checkoutKeywords struct {
	mode    WithKeywordMode
	enabled bool
	names   []string
	source  string
	zone    *time.Location
}

func (f *File) substituteCheckoutKeywords(content, revision, symbol, user string, lock WithLock, options checkoutKeywords) (string, error) {
	if options.mode == "" {
		options.mode = WithKeywordMode(f.Expand)
		if options.mode == "" {
			options.mode = "kv"
		}
	}
	switch options.mode {
	case "o", "b":
		return content, nil
	case "kv", "kvl", "k":
	case "v":
		if lock == WithSetLock {
			return "", &checkout.Refusal{Err: fmt.Errorf("keyword mode v cannot be combined with locking")}
		}
	default:
		return "", fmt.Errorf("unknown keyword mode %q", options.mode)
	}
	for _, name := range options.names {
		if !slices.Contains(standardKeywords, name) {
			return "", fmt.Errorf("unknown RCS keyword %q", name)
		}
	}
	if start, _, _ := options.nextKeyword(content); start < 0 {
		return content, nil
	}

	var head *RevisionHead
	for _, candidate := range f.RevisionHeads {
		if candidate.Revision.String() == revision {
			head = candidate
			break
		}
	}
	if head == nil {
		return "", fmt.Errorf("revision header %q not found", revision)
	}

	date, err := ParseDate(head.Date.String(), time.Time{}, time.UTC)
	if err != nil {
		return "", fmt.Errorf("parse date for revision %s: %w", revision, err)
	}
	stamp := date.Format("2006/01/02 15:04:05")
	if options.zone != nil {
		local := date.In(options.zone)
		stamp = local.Format("2006-01-02 15:04:05-07:00")
		stamp = strings.TrimSuffix(stamp, ":00")
	}

	locker := ""
	if lock == WithSetLock {
		locker = user
	} else if options.mode == "kvl" {
		for _, entry := range f.Locks {
			if entry.Revision == revision && (lock != WithClearLock || entry.User != user) {
				locker = entry.User
				break
			}
		}
	}
	log := ""
	for _, entry := range f.RevisionContents {
		if entry.Revision == revision {
			log = entry.Log
			break
		}
	}

	base := ""
	if options.source != "" {
		base = keywordPathEscapes.Replace(filepath.Base(options.source))
	}
	source := keywordPathEscapes.Replace(options.source)
	metadata := revision + " " + stamp + " " + head.Author.String() + " " + head.State.String()
	if locker != "" {
		metadata += " " + locker
	}
	values := map[string]string{
		"Author":   head.Author.String(),
		"Date":     stamp,
		"Header":   source + " " + metadata,
		"Id":       base + " " + metadata,
		"Locker":   locker,
		"Log":      base,
		"Name":     symbol,
		"RCSfile":  base,
		"Revision": revision,
		"Source":   source,
		"State":    head.State.String(),
	}
	return options.expand(content, values, stamp, log), nil
}

func (options checkoutKeywords) nextKeyword(content string) (start, end int, name string) {
	for offset := 0; ; {
		dollar := strings.IndexByte(content[offset:], '$')
		if dollar < 0 {
			return -1, 0, ""
		}
		start = offset + dollar
		// Only a recognized keyword consumes its closing dollar.
		offset = start + 1
		tail := content[offset:]
		delimiter := strings.IndexAny(tail, ":$\n")
		if delimiter < 0 {
			return -1, 0, ""
		}
		name = tail[:delimiter]
		if !slices.Contains(options.names, name) {
			continue
		}
		switch tail[delimiter] {
		case '$':
			return start, offset + delimiter + 1, name
		case ':':
			value := tail[delimiter+1:]
			closing := strings.IndexAny(value, "$\n")
			if closing >= 0 && value[closing] == '$' {
				return start, offset + delimiter + closing + 2, name
			}
		}
	}
}

func (options checkoutKeywords) expand(content string, values map[string]string, stamp, log string) string {
	var out strings.Builder
	end := 0
	for {
		start, next, name := options.nextKeyword(content[end:])
		if start < 0 {
			break
		}
		start += end
		out.WriteString(content[end:start])
		value := values[name]
		switch options.mode {
		case "k":
			fmt.Fprintf(&out, "$%s$", name)
		case "v":
			out.WriteString(value)
		default:
			fmt.Fprintf(&out, "$%s: %s $", name, value)
		}
		if name == "Log" {
			lineStart := strings.LastIndexByte(content[:start], '\n') + 1
			prefix := content[lineStart:start]
			writeKeywordLog(&out, prefix, values, stamp, log)
		}
		end += next
	}
	out.WriteString(content[end:])
	return out.String()
}

func writeKeywordLog(out *strings.Builder, prefix string, values map[string]string, stamp, log string) {
	// A leading C block-comment opener continues as a comment body.
	indent := strings.TrimLeft(prefix, " \t")
	if strings.HasPrefix(indent, "/*") && strings.TrimSpace(indent[2:]) == "" {
		start := len(prefix) - len(indent)
		prefix = prefix[:start] + " *" + indent[2:]
	}
	blankPrefix := strings.TrimRight(prefix, " \t")
	fmt.Fprintf(out, "\n%sRevision %s  %s  %s\n", prefix, values["Revision"], stamp, values["Author"])
	for _, line := range strings.Split(strings.TrimSuffix(log, "\n"), "\n") {
		if line == "" {
			out.WriteString(blankPrefix)
		} else {
			out.WriteString(prefix)
			out.WriteString(line)
		}
		out.WriteByte('\n')
	}
	out.WriteString(blankPrefix)
}
