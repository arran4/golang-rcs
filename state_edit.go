package rcs

import (
	"bytes"
	"fmt"
	"strings"
)

type revisionStateSpan struct {
	revision string
	selected bool
	start    int
	end      int
}

// EditState replaces a revision's state token and preserves all other archive
// bytes. An empty revision selects the archive head. State must be an RCS
// identifier. The input slice is left unchanged.
func EditState(archive []byte, revision, state string) ([]byte, error) {
	token, err := ScanTokenId(NewScanner(strings.NewReader(state)))
	if err != nil || token != state {
		return nil, fmt.Errorf("invalid RCS state %q", state)
	}
	target := revisionStateSpan{revision: revision}
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{state: &target})
	if err != nil {
		return nil, err
	}
	previous, err := file.GetState(target.revision)
	if err != nil {
		return nil, err
	}
	if target.end == 0 {
		return nil, fmt.Errorf("revision %s lacks a state field", target.revision)
	}
	if previous == state {
		return archive, nil
	}
	return bytes.Join([][]byte{archive[:target.start], []byte(state), archive[target.end:]}, nil), nil
}
