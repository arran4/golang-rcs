package rcs

import "bytes"

type descriptionSpan struct {
	start int
	end   int
}

// EditDescription replaces an archive's description and leaves the bytes
// outside its quoted field intact. The description is quoted as supplied,
// including any leading or trailing whitespace. It leaves the input slice unchanged.
func EditDescription(archive []byte, description string) ([]byte, error) {
	var span descriptionSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{description: &span})
	if err != nil {
		return nil, err
	}
	if file.Description == description {
		return archive, nil
	}

	var out bytes.Buffer
	out.Write(archive[:span.start])
	if _, err := WriteAtQuote(&out, description); err != nil {
		return nil, err
	}
	out.Write(archive[span.end:])
	return out.Bytes(), nil
}
