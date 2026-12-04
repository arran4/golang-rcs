package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/checkout-date-only.txtar
var checkoutDateOnlyFixture []byte

func TestCheckoutDateOnly(t *testing.T) {
	parts := make(map[string][]byte)
	for _, part := range txtar.Parse(checkoutDateOnlyFixture).Files {
		parts[part.Name] = part.Data
	}
	archive, ok := parts["input.rcs"]
	if !ok {
		t.Fatal("native fixture is missing input.rcs")
	}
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
			working := filepath.Join(t.TempDir(), "input.txt")
			archivePath := working + ",v"
			if err := os.WriteFile(archivePath, archive, 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-q", "-wtester"}, tc.args...)
			err := (&RootCmd{}).NewCo().Execute(append(args, working))
			got, readErr := os.ReadFile(working)
			switch status := strings.TrimSpace(string(parts[tc.name+".status"])); status {
			case "0":
				if err != nil {
					t.Fatal(err)
				}
				expected, ok := parts[tc.name+".working"]
				if !ok || readErr != nil || !bytes.Equal(got, expected) {
					t.Errorf("working file = %q, %v, want %q from GNU RCS", got, readErr, expected)
				}
			case "1":
				if !errors.Is(err, rcs.ErrDateParse) || !errors.Is(readErr, os.ErrNotExist) {
					t.Errorf("checkout error = %v, working file error = %v, want ErrDateParse with no working file", err, readErr)
				}
			default:
				t.Fatalf("unexpected native status %q", status)
			}
			gotArchive, err := os.ReadFile(archivePath)
			if err != nil || !bytes.Equal(gotArchive, archive) {
				t.Errorf("checkout changed archive, read error = %v", err)
			}
		})
	}
}
