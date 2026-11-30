package rcs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// AddAccessUsers appends users that are absent from the access list.
type AddAccessUsers []string

// RemoveAccessUsers removes the listed users. An empty slice clears the list.
type RemoveAccessUsers []string

// ReplaceAccessUsers replaces the list and controls whether the field is present.
type ReplaceAccessUsers struct {
	Users   []string
	Present bool
}

type accessListSpan struct {
	insert int
	start  int
	end    int
}

// EditAccessList applies edits in order and preserves the bytes surrounding
// the existing access field. It leaves the input slice unchanged.
func EditAccessList(archive []byte, edits ...any) ([]byte, error) {
	var span accessListSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{access: &span})
	if err != nil {
		return nil, err
	}
	updated := *file
	updated.AccessUsers = slices.Clone(file.AccessUsers)
	for _, edit := range edits {
		switch e := edit.(type) {
		case AddAccessUsers:
			if err := validateAccessUsers(e); err != nil {
				return nil, err
			}
			updated.AppendAccessList(&File{AccessUsers: e})
		case RemoveAccessUsers:
			if err := validateAccessUsers(e); err != nil {
				return nil, err
			}
			if len(e) == 0 {
				updated.AccessUsers = nil
			} else {
				updated.AccessUsers = slices.DeleteFunc(updated.AccessUsers, func(user string) bool {
					return slices.Contains(e, user)
				})
			}
		case ReplaceAccessUsers:
			if err := validateAccessUsers(e.Users); err != nil {
				return nil, err
			}
			updated.CopyAccessList(&File{Access: e.Present, AccessUsers: e.Users})
		default:
			return nil, fmt.Errorf("unknown access list option %T", edit)
		}
	}
	if updated.Access == file.Access && slices.Equal(file.AccessUsers, updated.AccessUsers) {
		return archive, nil
	}
	return span.patch(archive, file, &updated), nil
}

func validateAccessUsers(users []string) error {
	for _, user := range users {
		if user == "" || !utf8.ValidString(user) || strings.ContainsFunc(user, func(r rune) bool {
			return r != '.' && !isIdChar(r)
		}) {
			return fmt.Errorf("invalid RCS access user %q", user)
		}
	}
	return nil
}

func (s accessListSpan) patch(archive []byte, before, after *File) []byte {
	nl := archiveLineEnding(archive)
	start, end := s.start, s.end
	var field string
	if !before.Access {
		start, end = s.insert, s.insert
		field = nl + formatAccessList(after.AccessUsers, "", nl)
	} else if !after.Access {
		// When the field is the only item on its line, remove its line
		// ending too so the next admin field remains part of the header.
		lineStart := bytes.LastIndexByte(archive[:start], '\n') + 1
		trailing := bytes.TrimLeft(archive[end:], " \t")
		if len(bytes.Trim(archive[lineStart:start], " \t")) == 0 && bytes.HasPrefix(trailing, []byte(nl)) {
			start = lineStart
			end = len(archive) - len(trailing) + len(nl)
		}
	} else {
		layout := string(archive[start+len("access") : end-1])
		field = formatAccessList(after.AccessUsers, layout, nl)
	}
	updated := make([]byte, 0, len(archive)-(end-start)+len(field))
	updated = append(updated, archive[:start]...)
	updated = append(updated, field...)
	return append(updated, archive[end:]...)
}

func archiveLineEnding(archive []byte) string {
	if end := bytes.IndexByte(archive, '\n'); end > 0 && archive[end-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func formatAccessList(users []string, previous, nl string) string {
	remaining := strings.TrimLeftFunc(previous, unicode.IsSpace)
	if remaining == "" {
		if len(users) == 0 {
			return "access" + previous + ";"
		}
		return "access" + nl + "\t" + strings.Join(users, nl+"\t") + ";"
	}
	if len(users) == 0 {
		return "access;"
	}

	first := previous[:len(previous)-len(remaining)]
	if first == "" {
		first = " "
	}
	between := first
	if index := strings.IndexFunc(remaining, unicode.IsSpace); index >= 0 {
		gap := remaining[index:]
		if next := strings.TrimLeftFunc(gap, unicode.IsSpace); next != "" {
			between = gap[:len(gap)-len(next)]
		}
	}
	trailing := remaining[len(strings.TrimRightFunc(remaining, unicode.IsSpace)):]
	return "access" + first + strings.Join(users, between) + trailing + ";"
}
