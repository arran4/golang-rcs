package rcs

import "testing"

func TestCheckinRejectsMalformedTrunkBeforeMutation(t *testing.T) {
	for _, tc := range []struct {
		name    string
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

func TestCheckinHistoricalRevision10(t *testing.T) {
	f := NewFile()
	v1, err := f.Checkin("alice", "initial", "first\r\nno final newline", WithRevision("1.0"), WithSetLock)
	if err != nil {
		t.Fatalf("initial 1.0 checkin failed: %v", err)
	}
	if v1.Revision != "1.0" {
		t.Fatalf("initial revision = %q, want 1.0", v1.Revision)
	}
	v2, err := f.Checkin("alice", "second", "second\n")
	if err != nil {
		t.Fatalf("follow-up checkin after 1.0 failed: %v", err)
	}
	if v2.Revision != "1.1" {
		t.Fatalf("follow-up revision = %q, want 1.1", v2.Revision)
	}
	co10, err := f.Checkout("", WithRevision("1.0"))
	if err != nil || co10.Content != "first\r\nno final newline" {
		t.Fatalf("checkout 1.0 = (%+v, %v), want exact first bytes", co10, err)
	}
	co11, err := f.Checkout("", WithRevision("1.1"))
	if err != nil || co11.Content != "second\n" {
		t.Fatalf("checkout 1.1 = (%+v, %v), want exact second bytes", co11, err)
	}

	// Still reject malformed 1.0 graphs and non-canonical zero revisions.
	for _, badRev := range []string{"0.1", "0.0", "1.00", "1.01"} {
		bad := NewFile()
		if _, err := bad.Checkin("alice", "bad", "x\n", WithRevision(badRev)); err == nil {
			t.Fatalf("accepted invalid revision %q", badRev)
		}
	}
	reversed := NewFile()
	if _, err := reversed.Checkin("alice", "init", "first\n", WithRevision("1.0"), WithSetLock); err != nil {
		t.Fatal(err)
	}
	if _, err := reversed.Checkin("alice", "second", "second\n"); err != nil {
		t.Fatal(err)
	}
	reversed.Head = "1.0"
	reversed.RevisionHeads[0].NextRevision = ""
	reversed.RevisionHeads[1].NextRevision = "1.1"
	if err := reversed.ValidateTrunk(); err == nil {
		t.Fatal("accepted reversed 1.0 -> 1.1 trunk link")
	}
}
