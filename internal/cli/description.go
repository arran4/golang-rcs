package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// DescriptionSet is a subcommand `gorcs description set` -- Replace the archive description
//
// Flags:
//
//	text: --text Inline description, or an empty string to clear it
//	from: --from File containing the description
//	seen: (flag presence) Explicitly supplied description source
//	archives: ... RCS archive paths
func DescriptionSet(text, from string, seen map[string]bool, archives ...string) error {
	if seen["text"] == seen["from"] {
		return fmt.Errorf("provide either --text or --from")
	}
	if len(archives) == 0 {
		return fmt.Errorf("no archives provided")
	}
	if seen["from"] {
		content, err := os.ReadFile(from)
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
		if err := setArchiveDescription(path, text); err != nil {
			return err
		}
	}
	return nil
}

func setArchiveDescription(path, text string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular archive", path)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	updated, err := rcs.EditDescription(original, text)
	if err != nil {
		return fmt.Errorf("edit description in %s: %w", path, err)
	}
	if bytes.Equal(original, updated) {
		return nil
	}
	if err := replaceArchive(path, updated); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
