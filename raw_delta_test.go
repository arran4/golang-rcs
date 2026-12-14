package rcs

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckinExactReparsedRevisions(t *testing.T) {
	revisions := []string{"", "a", "a\r\n", "literal $Id$ @\n", strings.Repeat("x", 100000) + "\n", "\x00\xff\r\nlast", "\n", ""}
	f := NewFile()
	for i, content := range revisions {
		if _, err := f.Checkin("alice", "revision", content, WithSetLock); err != nil {
			t.Fatalf("checkin %d: %v", i, err)
		}
		var err error
		f, err = ParseFile(strings.NewReader(f.String()))
		if err != nil {
			t.Fatal(err)
		}
		for j, want := range revisions[:i+1] {
			got, err := f.Checkout("", WithRevision(fmt.Sprintf("1.%d", j+1)))
			if err != nil || got.Content != want {
				t.Fatalf("after %d, revision %d: exact checkout failed: %v", i+1, j+1, err)
			}
		}
	}
}

func TestRawDeltaCompactSeparatedEdits(t *testing.T) {
	middle := strings.Repeat("unchanged middle\n", 50)
	from, to := "new\n"+middle+"new end", "old\n"+middle+"old end"
	delta := generateRawDelta(from, to)
	if len(delta) >= len(to)/2 {
		t.Fatalf("separated edits generated oversized delta: %d", len(delta))
	}
	got, err := applyDelta(from, delta)
	if err != nil || got != to {
		t.Fatalf("raw delta failed: %v", err)
	}
}

func TestRawDeltaRejectsUnreachableOperations(t *testing.T) {
	for _, delta := range []string{"d0 1\n", "a9 1\nx\n", "d1 3\n", "d1 2\na1 1\nx\n", "a0 2\nx\n"} {
		if _, err := applyDelta("a\nb\n", delta); err == nil {
			t.Errorf("accepted malformed delta %q", delta)
		}
	}
}
