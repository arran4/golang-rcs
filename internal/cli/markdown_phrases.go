package cli

import (
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

type markdownPhraseField struct {
	key    string
	values *rcs.PhraseValues
}

func markdownPhraseFields(head *rcs.RevisionHead) []markdownPhraseField {
	return []markdownPhraseField{
		{"owner", &head.Owner},
		{"group", &head.Group},
		{"permissions", &head.Permissions},
		{"hardlinks", &head.Hardlinks},
		{"deltatype", &head.Deltatype},
		{"kopt", &head.Kopt},
		{"mergepoint", &head.Mergepoint},
		{"filename", &head.Filename},
		{"username", &head.Username},
	}
}

func markdownRevisionPhrases(head *rcs.RevisionHead) string {
	var text strings.Builder
	write := func(key string, values rcs.PhraseValues) {
		if text.Len() != 0 {
			text.WriteByte('\n')
		}
		text.WriteString(key)
		for _, value := range values {
			text.WriteByte(' ')
			text.WriteString(value.String())
		}
		text.WriteByte(';')
	}
	for _, field := range markdownPhraseFields(head) {
		if *field.values != nil {
			write(field.key, *field.values)
		}
	}
	for _, phrase := range head.NewPhrases {
		write(phrase.Key.String(), phrase.Value)
	}
	return text.String()
}

func parseMarkdownRevisionPhrases(head *rcs.RevisionHead, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("empty revision phrase block")
	}
	scanner := rcs.NewScanner(strings.NewReader(text))
	fields := markdownPhraseFields(head)
	for {
		if err := rcs.ScanWhiteSpace(scanner, 0); err != nil {
			return err
		}
		if err := rcs.ScanStrings(scanner, ""); err == nil {
			return nil
		}
		key, err := rcs.ScanTokenId(scanner)
		if err != nil {
			return err
		}
		values, err := rcs.ParseNewPhraseValue(scanner)
		if err != nil {
			return fmt.Errorf("phrase %q: %w", key, err)
		}

		var target *rcs.PhraseValues
		for _, field := range fields {
			if key == field.key {
				target = field.values
				break
			}
			if strings.HasPrefix(key, field.key) {
				return fmt.Errorf("phrase %q starts with the reserved key %q", key, field.key)
			}
		}
		if target != nil {
			if *target != nil {
				return fmt.Errorf("duplicate phrase %q", key)
			}
			if values == nil {
				values = rcs.PhraseValues{}
			}
			*target = values
			continue
		}
		if key == "desc" || strings.HasPrefix(key, "date") || strings.HasPrefix(key, "branches") ||
			strings.HasPrefix(key, "next") || strings.HasPrefix(key, "commitid") {
			return fmt.Errorf("reserved revision key %q", key)
		}
		head.NewPhrases = append(head.NewPhrases, &rcs.NewPhrase{Key: rcs.ID(key), Value: values})
	}
}
