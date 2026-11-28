package rcs

import "testing"

func TestCheckinRejectsMalformedTrunkBeforeMutation(t *testing.T) {
	for _, tc := range []struct {
		name string
		corrupt func(*File)
	}{
		{"duplicate header", func(f *File) { f.RevisionHeads = append(f.RevisionHeads, f.RevisionHeads[0]) }},
		{"duplicate text", func(f *File) { f.RevisionContents = append(f.RevisionContents, f.RevisionContents[0]) }},
		{"cycle", func(f *File) { f.RevisionHeads[1].NextRevision = Num(f.Head) }},
		{"unreachable", func(f *File) { f.RevisionHeads[0].NextRevision = "" }},
		{"malformed delta", func(f *File) { f.RevisionContents[1].Text = "not a delta" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFile()
			for _, s := range []string{"old\n", "new\n"} {
				if _, err := f.Checkin("alice", "revision", s, WithSetLock); err != nil {
					t.Fatal(err)
				}
			}
			tc.corrupt(f)
			before := f.String()
			if _, err := f.Checkin("alice", "must fail", "attempt\n"); err == nil {
				t.Fatal("accepted malformed archive")
			}
			if f.String() != before {
				t.Fatal("invalid archive mutated")
			}
		})
	}
}

func TestCheckinRejectsNonIncreasingOrInvalidRevision(t *testing.T) {
	f := NewFile()
	if _, err := f.Checkin("alice", "initial", "old\n", WithRevision("2.1"), WithSetLock); err != nil {
		t.Fatal(err)
	}
	for _, revision := range []string{"1.999", "2.0", "2.x", "2.01"} {
		before := f.String()
		if _, err := f.Checkin("alice", "invalid", "new\n", WithRevision(revision)); err == nil {
			t.Fatalf("accepted invalid revision %q", revision)
		}
		if f.String() != before {
			t.Fatalf("invalid revision %q mutated archive", revision)
		}
	}
}

func TestIncrementLargeRevision(t *testing.T) {
	got, err := incrementNum(Num("1.999999999999999999999999999999"))
	if err != nil || got != "1.1000000000000000000000000000000" {
		t.Fatalf("large revision: %q %v", got, err)
	}
}
