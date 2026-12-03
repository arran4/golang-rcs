package rcs

import "bytes"

type quotedTextSpan struct {
	start int
	end   int
}

// EditDescription replaces an archive's description and leaves the bytes
// outside its quoted field intact. The description is quoted as supplied,
// including any leading or trailing whitespace. It leaves the input slice unchanged.
func EditDescription(archive []byte, description string) ([]byte, error) {
	var span quotedTextSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{description: &span})
	if err != nil {
		return nil, err
	}
	if file.Description == description {
		return archive, nil
	}

	return span.replace(archive, AtQuote(description)), nil
}

func (s quotedTextSpan) replace(archive []byte, field string) []byte {
	updated := make([]byte, 0, len(archive)-(s.end-s.start)+len(field))
	updated = append(updated, archive[:s.start]...)
	updated = append(updated, field...)
	return append(updated, archive[s.end:]...)
}
