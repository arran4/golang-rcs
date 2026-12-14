package rcs

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

type defaultBranchSpan struct {
	insert int
	start  int
	end    int
}

// EditDefaultBranch sets the archive's default branch to the supplied numeric
// selector. It preserves the other archive bytes and leaves the input slice unchanged.
func EditDefaultBranch(archive []byte, branch string) ([]byte, error) {
	token, err := ScanTokenNum(NewScanner(strings.NewReader(branch)))
	if err != nil || token != branch || slices.Contains(strings.Split(branch, "."), "") {
		return nil, fmt.Errorf("invalid default branch name: %q", branch)
	}
	var span defaultBranchSpan
	file, err := parseFile(bytes.NewReader(archive), archiveSpans{branch: &span})
	if err != nil {
		return nil, err
	}
	if file.Branch == branch {
		return archive, nil
	}
	if span.end == 0 {
		start := span.insert
		field := archiveLineEnding(archive) + "branch\t" + branch + ";"
		return bytes.Join([][]byte{archive[:start], []byte(field), archive[start:]}, nil), nil
	}
	return bytes.Join([][]byte{archive[:span.start], []byte(branch), archive[span.end:]}, nil), nil
}
