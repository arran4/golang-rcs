package rcs

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
	"github.com/google/go-cmp/cmp"
)

//go:embed testdata/co/checkout-keywords.txtar
var checkoutKeywordFixture []byte

func TestCheckoutKeywordModes(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutKeywordFixture)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(bytes.NewReader(ar.MustBytes(t, "input.rcs")))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := parsed.Checkout("tester")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(ar.MustString(t, "o.txt"), raw.Content); diff != "" {
		t.Errorf("default checkout changed raw bytes (-want +got):\n%s", diff)
	}
	for _, mode := range []string{"kv", "kvl", "k", "o", "b", "v", "zoned"} {
		t.Run(mode, func(t *testing.T) {
			ops := []any{WithRevision("REL"), WithKeywordSource("/fixture/file with $.c,v")}
			if mode == "zoned" {
				ops = append(ops, WithKeywordMode("kv"), WithKeywordZone{time.FixedZone("", 2*3600+30*60)})
			} else {
				ops = append(ops, WithKeywordMode(mode))
			}
			got, err := parsed.Checkout("tester", ops...)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(ar.MustString(t, mode+".txt"), got.Content); diff != "" {
				t.Errorf("checkout differs from GNU co (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCheckoutKeywordOptions(t *testing.T) {
	file := NewFile()
	file.Head = "1.1"
	file.RevisionHeads = []*RevisionHead{{Revision: "1.1", Date: "2026.01.02.03.04.05", Author: "alice", State: "Exp"}}
	file.RevisionContents = []*RevisionContent{{Revision: "1.1", Text: "$Author$ $State$ $Revision$ $Other$"}}

	got, err := file.Checkout("tester", WithKeywordMode("kv"),
		WithKeywordSet{"Author"}, WithKeyword("State"),
		WithKeywordSet{"Revision"}, WithKeyword("Author"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "$Author: alice $ $State$ $Revision: 1.1 $ $Other$"; got.Content != want {
		t.Errorf("checkout = %q, want %q", got.Content, want)
	}
	for _, tc := range []struct {
		option any
		want   string
	}{
		{WithKeywordMode("bad"), "unknown keyword mode"},
		{WithKeyword("Other"), "unknown RCS keyword"},
		{WithKeywordMode("v"), "cannot be combined with locking"},
	} {
		_, err := file.Checkout("tester", WithKeywordMode("kv"), WithSetLock, tc.option)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("checkout error for %v = %v, want %q", tc.option, err, tc.want)
		}
		if len(file.Locks) != 0 {
			t.Fatal("failed checkout changed locks")
		}
	}

	file.RevisionContents[0].Text = "$Author$Revision$"
	got, err = file.Checkout("tester", WithKeywordMode("kv"), WithKeywordSet{"Revision"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "$Author$Revision: 1.1 $"; got.Content != want {
		t.Errorf("checkout with a restricted keyword set = %q, want %q", got.Content, want)
	}
}
