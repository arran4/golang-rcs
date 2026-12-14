package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/clean-zone.txtar
var cleanZoneFixture []byte

func TestCleanKeywordZone(t *testing.T) {
	ar, err := txtarfixture.Parse(cleanZoneFixture)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, content []byte, args []string, wantStatus int, wantStdout []byte, workingRemains bool) {
		t.Helper()
		archive := ar.MustBytes(t, "input.rcs")
		mem := cli.NewMemFS(fstest.MapFS{
			"work/input.txt,v": &fstest.MapFile{Data: archive, Mode: 0o600},
			"work/input.txt":   &fstest.MapFile{Data: content, Mode: 0o600},
		})
		var stdout, stderr bytes.Buffer
		status := generatedRunWithRuntime(
			append(append([]string{"clean"}, args...), "input.txt"),
			&cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr},
		)
		if status != wantStatus {
			t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
		}
		if !bytes.Equal(stdout.Bytes(), wantStdout) {
			t.Errorf("stdout = %q, want %q", stdout.String(), wantStdout)
		}
		if got, err := mem.ReadFile("work/input.txt,v"); err != nil || !bytes.Equal(got, archive) {
			t.Errorf("clean changed the archive, read error = %v", err)
		}
		got, err := mem.ReadFile("work/input.txt")
		if workingRemains {
			if err != nil || !bytes.Equal(got, content) {
				t.Errorf("working file = %q, %v, want %q", got, err, content)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected clean to remove the working file, read error = %v", err)
		}
	}
	for _, tc := range []struct {
		name, input string
		args        []string
	}{
		{"east-remove", "east.txt", []string{"-z+0230"}},
		{"west-preview", "west.txt", []string{"-n", "-z", "-05"}},
		{"default-remove", "default.txt", nil},
		{"modified-text", "edited.txt", []string{"-z+0230"}},
		{"invalid-zone", "east.txt", []string{"-zUnknownZone"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			exists := string(bytes.TrimSpace(ar.MustBytes(t, tc.name+".exists")))
			if exists != "yes" && exists != "no" {
				t.Fatalf("unexpected native working file state %q", exists)
			}
			check(t, ar.MustBytes(t, tc.input), tc.args, status, ar.OptionalBytes(tc.name+".stdout"), exists == "yes")
		})
	}
	t.Run("edited-date-value", func(t *testing.T) {
		original := ar.MustBytes(t, "east.txt")
		edited := bytes.Replace(original, []byte("Date: 2026-01-02 05:34:05"), []byte("Date: 2026-01-02 05:34:06"), 1)
		if bytes.Equal(edited, original) {
			t.Fatal("fixture does not contain the date value to edit")
		}
		check(t, edited, []string{"-z+0230"}, 0, nil, true)
	})
}
