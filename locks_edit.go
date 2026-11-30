package rcs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// LockRevision locks an existing revision. By default it moves the user's
// first lock. KeepExisting leaves the user's other revision locks in place.
type LockRevision struct {
	User, Revision string
	KeepExisting   bool
}

// UnlockRevision removes the user's lock for the exact revision.
type UnlockRevision struct {
	User, Revision string
}

// SetStrictLocking enables or disables strict locking.
type SetStrictLocking bool

type lockByteSpan struct {
	start, end int
}

type archiveLocksSpan struct {
	insert, afterName, afterTerminator int
	items, strict                      []lockByteSpan
}

// EditArchiveLocks applies a LockRevision, UnlockRevision, or SetStrictLocking
// edit without rewriting the rest of the archive or modifying the input slice.
func EditArchiveLocks(archive []byte, edit any) ([]byte, error) {
	var span archiveLocksSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{locks: &span})
	if err != nil {
		return nil, err
	}
	switch e := edit.(type) {
	case LockRevision:
		return span.lock(archive, file, e)
	case UnlockRevision:
		var removed []lockByteSpan
		for i, lock := range file.Locks {
			if lock.User == e.User && lock.Revision == e.Revision {
				removed = append(removed, span.items[i])
			}
		}
		return removeLockSpans(archive, removed), nil
	case SetStrictLocking:
		return span.setStrict(archive, bool(e)), nil
	default:
		return nil, fmt.Errorf("unknown archive locks edit %T", edit)
	}
}

func (s archiveLocksSpan) lock(archive []byte, file *File, edit LockRevision) ([]byte, error) {
	if user, err := ScanTokenId(NewScanner(strings.NewReader(edit.User))); err != nil || user != edit.User {
		return nil, fmt.Errorf("invalid RCS lock user %q", edit.User)
	}
	if !slices.ContainsFunc(file.RevisionHeads, func(head *RevisionHead) bool {
		return string(head.Revision) == edit.Revision
	}) {
		return nil, fmt.Errorf("revision %s does not exist", edit.Revision)
	}

	firstOwned := -1
	targetOwned := false
	for i, lock := range file.Locks {
		if lock.Revision == edit.Revision {
			if lock.User != edit.User {
				return nil, fmt.Errorf("revision %s is already locked by %s", edit.Revision, lock.User)
			}
			targetOwned = true
		}
		if firstOwned == -1 && lock.User == edit.User {
			firstOwned = i
		}
	}
	if targetOwned {
		return archive, nil
	}
	if firstOwned >= 0 && !edit.KeepExisting {
		end := s.items[firstOwned].end
		return spliceLockBytes(archive, end-len(file.Locks[firstOwned].Revision), end, edit.Revision), nil
	}
	return s.add(archive, file.Locks, edit), nil
}

func (s archiveLocksSpan) add(archive []byte, locks []*Lock, edit LockRevision) []byte {
	nl := archiveLineEnding(archive)
	entry := edit.User + ":" + edit.Revision
	if s.afterName == 0 {
		return spliceLockBytes(archive, s.insert, s.insert, nl+"locks"+nl+"\t"+entry+";")
	}
	insert, separator := s.afterName, nl+"\t"
	if len(locks) > 0 {
		first, last := s.items[0], s.items[len(s.items)-1]
		prefixEnd := first.end - len(locks[0].User) - len(locks[0].Revision) - 1
		if prefixEnd > first.start {
			separator = string(archive[first.start:prefixEnd])
		} else if edit.KeepExisting {
			entry += separator
		}
		if !edit.KeepExisting {
			insert = last.end
		}
	}
	return spliceLockBytes(archive, insert, insert, separator+entry)
}

func (s archiveLocksSpan) setStrict(archive []byte, enabled bool) []byte {
	if enabled == (len(s.strict) > 0) {
		return archive
	}
	if enabled {
		if s.afterTerminator == 0 {
			return spliceLockBytes(archive, s.insert, s.insert, archiveLineEnding(archive)+"strict;")
		}
		return spliceLockBytes(archive, s.afterTerminator, s.afterTerminator, " strict;")
	}
	for i, span := range s.strict {
		s.strict[i] = wholeStrictLine(archive, span)
	}
	return removeLockSpans(archive, s.strict)
}

func wholeStrictLine(archive []byte, span lockByteSpan) lockByteSpan {
	lineStart := bytes.LastIndexByte(archive[:span.start], '\n') + 1
	if len(bytes.Trim(archive[lineStart:span.start], " \t")) == 0 {
		trailing := bytes.TrimLeft(archive[span.end:], " \t")
		switch {
		case bytes.HasPrefix(trailing, []byte("\r\n")):
			return lockByteSpan{start: lineStart, end: len(archive) - len(trailing) + 2}
		case bytes.HasPrefix(trailing, []byte("\n")):
			return lockByteSpan{start: lineStart, end: len(archive) - len(trailing) + 1}
		}
	}
	return span
}

func spliceLockBytes(archive []byte, start, end int, value string) []byte {
	out := make([]byte, 0, len(archive)-(end-start)+len(value))
	out = append(out, archive[:start]...)
	out = append(out, value...)
	return append(out, archive[end:]...)
}

func removeLockSpans(archive []byte, spans []lockByteSpan) []byte {
	if len(spans) == 0 {
		return archive
	}
	out := make([]byte, 0, len(archive))
	copied := 0
	for _, span := range spans {
		out = append(out, archive[copied:span.start]...)
		copied = span.end
	}
	return append(out, archive[copied:]...)
}
