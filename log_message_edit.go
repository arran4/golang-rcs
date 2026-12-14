package rcs

import "bytes"

type revisionLogSpan struct {
	revision string
	insert   int
	value    quotedTextSpan
}

// EditLogMessage replaces the quoted log message for the exact revision.
// It preserves the remainder of the archive and leaves the input slice intact.
// The message is stored as supplied, including its leading and trailing whitespace.
func EditLogMessage(archive []byte, revision, message string) ([]byte, error) {
	target := revisionLogSpan{revision: revision}
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{log: &target})
	if err != nil {
		return nil, err
	}
	previous, err := file.GetLogMessage(revision)
	if err != nil {
		return nil, err
	}
	if target.value.end == 0 {
		// Old archives accepted by the parser can omit the log field. Use the
		// line ending of the selected revision when inserting it.
		nl := "\n"
		if bytes.HasSuffix(archive[:target.insert], []byte("\r\n")) {
			nl = "\r\n"
		}
		insertion := quotedTextSpan{start: target.insert, end: target.insert}
		return insertion.replace(archive, "log"+nl+AtQuote(message)+nl), nil
	}
	if previous == message {
		return archive, nil
	}
	return target.value.replace(archive, AtQuote(message)), nil
}
