package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	rcs "github.com/arran4/golang-rcs"
	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-date-only.txtar
var checkoutDateOnlyFixture []byte

func TestCheckoutDateOnly(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutDateOnlyFixture)
	if err != nil {
		t.Fatal(err)
	}
	archive := ar.MustBytes(t, "input.rcs")
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"dash", []string{"-d2026-01-03"}},
		{"slash", []string{"-d", "2026/01/03"}},
		{"next-day", []string{"-d2026-01-04"}},
		{"east-of-utc", []string{"-z+0230", "-d2026-01-03"}},
		{"west-of-utc", []string{"-z-05", "-d2026/01/03"}},
		{"leap-day", []string{"-d2028-02-29"}},
		{"invalid-dash", []string{"-d2026-02-29"}},
		{"invalid-slash", []string{"-d2026/02/29"}},
		{"full-timestamp", []string{"-d2026/01/03 03:04:05"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mem := cli.NewMemFS(fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: archive, Mode: 0o600},
			})
			var stdout, stderr bytes.Buffer
			root, err := NewRootWithContext("gorcs", version, commit, date, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
			if err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-q", "-wtester"}, tc.args...)
			err = root.NewCo().Execute(append(args, "input.txt"))
			got, readErr := mem.ReadFile("work/input.txt")
			wantStatus, statusErr := ar.OptionalStatus(tc.name + ".status")
			if statusErr != nil {
				t.Fatal(statusErr)
			}
			switch wantStatus {
			case 0:
				if err != nil {
					t.Fatal(err)
				}
				expected := ar.MustBytes(t, tc.name+".working")
				if readErr != nil || !bytes.Equal(got, expected) {
					t.Errorf("working file = %q, %v, want %q from GNU RCS", got, readErr, expected)
				}
			case 1:
				if !errors.Is(err, rcs.ErrDateParse) || !errors.Is(readErr, os.ErrNotExist) {
					t.Errorf("checkout error = %v, working file error = %v, want ErrDateParse with no working file", err, readErr)
				}
			default:
				t.Fatalf("unexpected native status %d", wantStatus)
			}
			gotArchive, err := mem.ReadFile("work/input.txt,v")
			if err != nil || !bytes.Equal(gotArchive, archive) {
				t.Errorf("checkout changed archive, read error = %v (trim:%s)", err, strings.TrimSpace(stderr.String()))
			}
		})
	}
}
