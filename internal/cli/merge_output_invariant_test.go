package cli

import (
	"math/rand"
	"strings"
	"testing"
)

func TestMergeHunksInvariants(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	alpha := []string{"a\n", "b\n", "c\n", "d\n"}
	gen := func(minLen, maxLen, k int) []string {
		n := minLen + rng.Intn(maxLen-minLen+1)
		out := make([]string, 0, n)
		for len(out) < n {
			line := alpha[rng.Intn(k)]
			run := 1 + rng.Intn(3)
			for r := 0; r < run && len(out) < n; r++ {
				out = append(out, line)
			}
		}
		return out
	}

	for i := range 2000 {
		base := gen(0, 18, 3+(i%2))
		changed := gen(0, 18, 3+(i%2))
		hunks := mergeHunks(base, changed)
		prevBase, prevChanged := 0, 0
		for idx, h := range hunks {
			if h.baseStart < prevBase || h.baseEnd < h.baseStart || h.baseEnd > len(base) {
				t.Fatalf("iter %d hunk[%d]=%+v invalid base bounds (prev=%d, len=%d)", i, idx, h, prevBase, len(base))
			}
			if h.changedStart < prevChanged || h.changedEnd < h.changedStart || h.changedEnd > len(changed) {
				t.Fatalf("iter %d hunk[%d]=%+v invalid changed bounds (prev=%d, len=%d)", i, idx, h, prevChanged, len(changed))
			}
			prevBase = h.baseEnd
			prevChanged = h.changedEnd
		}
		if got, want := mergeSide(base, changed, hunks, 0, len(base)), strings.Join(changed, ""); got != want {
			t.Fatalf("iter %d mergeSide=%q, want %q", i, got, want)
		}
	}
}

func TestMergeContentsInvariants(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	alpha := []string{"a\n", "b\n", "c\n", "d\n"}
	gen := func(minLen, maxLen, k int) string {
		n := minLen + rng.Intn(maxLen-minLen+1)
		var out strings.Builder
		for i := 0; i < n; {
			line := alpha[rng.Intn(k)]
			run := 1 + rng.Intn(3)
			for r := 0; r < run && i < n; r, i = r+1, i+1 {
				out.WriteString(line)
			}
		}
		return out.String()
	}

	labels := mergeLabels{working: "working", base: "1.1", incoming: "1.2"}
	for i := range 1000 {
		base := gen(0, 16, 3+(i%2))
		local := gen(0, 16, 3+(i%2))
		remote := gen(0, 16, 3+(i%2))
		_, _ = mergeContents(local, base, remote, labels, false)
		_, _ = mergeContents(local, base, remote, labels, true)
		if out, conflict := mergeContents(base, base, remote, labels, false); conflict || out != remote {
			t.Fatalf("iter %d identity (base,base,R) = (%q, %v), want (%q, false)", i, out, conflict, remote)
		}
		if out, conflict := mergeContents(local, base, base, labels, false); conflict || out != local {
			t.Fatalf("iter %d identity (L,base,base) = (%q, %v), want (%q, false)", i, out, conflict, local)
		}
		if out, conflict := mergeContents(local, base, local, labels, false); conflict || out != local {
			t.Fatalf("iter %d identity (L,base,L) = (%q, %v), want (%q, false)", i, out, conflict, local)
		}
	}
}
