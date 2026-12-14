package cli

import (
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// DescriptionSet is a subcommand `gorcs description set` -- Replace the archive description
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	text: --text Inline description, or an empty string to clear it
//	from: --from File containing the description
//	seen: (flag presence) Explicitly supplied description source
//	archives: ... RCS archive paths
func DescriptionSet(rt *Runtime, text, from string, seen map[string]bool, archives ...string) error {
	if seen["text"] == seen["from"] {
		return fmt.Errorf("provide either --text or --from")
	}
	if len(archives) == 0 {
		return fmt.Errorf("no archives provided")
	}
	if seen["from"] {
		content, err := rt.fs().ReadFile(rt.path(from))
		if err != nil {
			return fmt.Errorf("read description from %s: %w", from, err)
		}
		text = string(content)
	}

	// Match GNU rcs -t. Preserve carriage returns as part of the text.
	text = strings.Trim(text, " \t\n")
	if text != "" {
		text += "\n"
	}
	for _, path := range archives {
		if err := editArchiveFile(path, func(original []byte) ([]byte, error) {
			return rcs.EditDescription(original, text)
		}, rt); err != nil {
			return err
		}
	}
	return nil
}
