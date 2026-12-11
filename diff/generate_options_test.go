package diff_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/arran4/golang-rcs/diff"
	_ "github.com/arran4/golang-rcs/diff/hashline"
	_ "github.com/arran4/golang-rcs/diff/znkr_diff"
)

func TestGenerateWithOptions(t *testing.T) {
	for _, name := range []string{"lcs", "znkr", "hashline"} {
		t.Run(name, func(t *testing.T) {
			got, err := diff.GenerateWithOptions([]string{"before"}, []string{"after"}, diff.WithAlgorithm(name))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got.String(), "after") {
				t.Errorf("%s generated %q", name, got)
			}
		})
	}
	injectedErr := errors.New("caller algorithm")
	injected := diff.DiffAlgorithm(func(_, _ []string) (diff.EdDiff, error) {
		return nil, injectedErr
	})
	_, err := diff.GenerateWithOptions(nil, nil, diff.WithAlgorithm("lcs"), injected)
	if !errors.Is(err, injectedErr) {
		t.Fatalf("injected algorithm error = %v", err)
	}

	for _, option := range []any{diff.WithAlgorithm("missing"), diff.DiffAlgorithm(nil), false} {
		if _, err := diff.GenerateWithOptions(nil, nil, option); err == nil {
			t.Errorf("invalid option %v was accepted", option)
		}
	}
}
