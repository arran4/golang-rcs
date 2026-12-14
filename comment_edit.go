package rcs

import "bytes"

type commentLeaderSpan struct {
	start      int
	valueStart int
	end        int
	expand     int
	headerEnd  int
}

// EditCommentLeader sets the archive's comment leader or removes the comment
// field when leader is empty. It preserves the rest of the archive and leaves
// the input slice unchanged.
func EditCommentLeader(archive []byte, leader string) ([]byte, error) {
	var span commentLeaderSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{comment: &span})
	if err != nil {
		return nil, err
	}
	if span.end == 0 {
		if leader == "" {
			return archive, nil
		}
		return span.insert(archive, leader), nil
	}
	if leader == "" {
		return span.remove(archive), nil
	}
	if file.Comment == leader {
		return archive, nil
	}
	// The last byte of the field is the semicolon.
	return patchCommentField(archive, span.valueStart, span.end-1, AtQuote(leader)), nil
}

func (s commentLeaderSpan) insert(archive []byte, leader string) []byte {
	field := "comment\t" + AtQuote(leader) + ";"
	nl := archiveLineEnding(archive)
	if s.expand == 0 {
		return patchCommentField(archive, s.headerEnd, s.headerEnd, nl+field)
	}
	lineStart := bytes.LastIndexByte(archive[:s.expand], '\n') + 1
	if len(bytes.Trim(archive[lineStart:s.expand], " \t")) == 0 {
		return patchCommentField(archive, lineStart, lineStart, field+nl)
	}
	return patchCommentField(archive, s.expand, s.expand, field+" ")
}

func (s commentLeaderSpan) remove(archive []byte) []byte {
	start, end := s.start, s.end
	lineStart := bytes.LastIndexByte(archive[:start], '\n') + 1
	if len(bytes.Trim(archive[lineStart:start], " \t")) == 0 {
		trailing := bytes.TrimLeft(archive[end:], " \t")
		if bytes.HasPrefix(trailing, []byte("\r\n")) {
			start, end = lineStart, len(archive)-len(trailing)+2
		} else if bytes.HasPrefix(trailing, []byte("\n")) {
			start, end = lineStart, len(archive)-len(trailing)+1
		}
	}
	return patchCommentField(archive, start, end, "")
}

func patchCommentField(archive []byte, start, end int, field string) []byte {
	updated := make([]byte, 0, len(archive)-(end-start)+len(field))
	updated = append(updated, archive[:start]...)
	updated = append(updated, field...)
	return append(updated, archive[end:]...)
}
