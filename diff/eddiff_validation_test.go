package diff

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	rcstesting "github.com/arran4/golang-rcs/internal/testing"
)

type testEditLineReader struct {
	err error
}

func (r testEditLineReader) ReadLine() (string, error) { return "", r.err }

func TestEdDiffRejectsInvalidCoordinates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit EdDiff
	}{
		{"zero deletion count", EdDiff{Delete{1, 0}}},
		{"negative deletion count", EdDiff{Delete{1, -1}}},
		{"zero deletion start", EdDiff{Delete{0, 1}}},
		{"overflowing deletion end", EdDiff{Delete{math.MaxInt, 2}}},
		{"overlap", EdDiff{Delete{2, 1}, Delete{1, 2}}},
		{"duplicate deletion", EdDiff{Delete{1, 1}, Delete{1, 2}}},
		{"negative addition", EdDiff{Add{LineStart: -1, Lines: []string{"new"}}}},
		{"addition inside deletion", EdDiff{Delete{1, 2}, Add{LineStart: 1, Lines: []string{"new"}}}},
		{"nil command", EdDiff{nil}},
		{"nil addition pointer", EdDiff{(*Add)(nil)}},
		{"nil deletion pointer", EdDiff{(*Delete)(nil)}},
		{"invalid deletion pointer", EdDiff{&Delete{1, 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unexpectedRead := errors.New("validation attempted to read the source")
			output := &rcstesting.StringLineWriter{}
			err := tc.edit.Apply(testEditLineReader{unexpectedRead}, output)
			if err == nil || errors.Is(err, unexpectedRead) || len(output.Lines()) != 0 {
				t.Errorf("invalid coordinates returned error %v and %q output", err, output.String())
			}
		})
	}
}

func TestEdDiffRejectsCommandsBeyondEOF(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit EdDiff
	}{
		{"addition", EdDiff{Add{LineStart: 2, Lines: []string{"new"}}}},
		{"deletion", EdDiff{Delete{3, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := rcstesting.NewStringLineReader("base")
			output := &rcstesting.StringLineWriter{}
			if err := tc.edit.Apply(source, output); err == nil || !strings.Contains(err.Error(), "end of source") {
				t.Errorf("error = %v, want an out-of-range %s error", err, tc.name)
			}
		})
	}
}

func TestEdDiffPreservesAddsAtDeletionBoundaries(t *testing.T) {
	t.Parallel()
	edit := EdDiff{
		&Delete{3, 1},
		Add{LineStart: 2, Lines: []string{"first"}},
		Delete{1, 2},
		&Add{LineStart: 2, Lines: []string{"second"}},
		Add{LineStart: 0, Lines: []string{"start"}},
	}
	source := rcstesting.NewStringLineReader([]string{"a", "b", "c", "remain"})
	output := &rcstesting.StringLineWriter{}
	if err := edit.Apply(source, output); err != nil {
		t.Fatal(err)
	}
	if want := []string{"start", "first", "second", "remain"}; !reflect.DeepEqual(want, output.Lines()) {
		t.Errorf("output = %q, want %q", output.Lines(), want)
	}
}
