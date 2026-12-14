package rcs

import "testing"

func TestCheckinDoesNotAppendNewline(t *testing.T) {
	f := NewFile()
	for _, text := range []string{"no newline", "two lines\nno final"} {
		v, err := f.Checkin("alice", "revision", text, WithSetLock)
		if err != nil {
			t.Fatal(err)
		}
		if v.AppendedNewline {
			t.Fatal("checkin reported newline normalization")
		}
		got, err := f.Checkout("alice")
		if err != nil || got.Content != text {
			t.Fatalf("checkout = %+v, %v; want %q", got, err, text)
		}
	}
}
