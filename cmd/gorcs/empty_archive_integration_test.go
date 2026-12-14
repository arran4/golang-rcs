package main

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/empty-archive.txtar
var emptyArchiveFixture []byte

func TestEmptyArchiveCommands(t *testing.T) {
	ar, err := txtarfixture.Parse(emptyArchiveFixture)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, input string
		flags       []string
	}{
		{"co-print", "", []string{"-p"}},
		{"co-create", "", nil},
		{"co-numeric", "", []string{"-r1.1"}},
		{"co-tag", "", []string{"-pUNKNOWN"}},
		{"co-working-selector", "", []string{"-p$"}},
		{"co-lock", "", []string{"-l"}},
		{"co-unlock", "", []string{"-u"}},
		{"co-value-lock", "", []string{"-kv", "-l"}},
		{"co-mtime", "", []string{"-M"}},
		{"co-guard", "edited.txt", nil},
		{"co-force", "edited.txt", []string{"-f"}},
		{"co-print-existing", "edited.txt", []string{"-p", "-l"}},
		{"co-date", "", []string{"-p", "-d2026-01-05T03:04:05Z"}},
		{"co-bad-date", "edited.txt", []string{"-f", "-dBAD_DATE"}},
		{"co-bad-mode", "edited.txt", []string{"-f", "-kINVALID"}},
		{"clean-preview", "empty", []string{"-n"}},
		{"clean-remove", "empty", []string{"-q"}},
		{"clean-unlock-empty", "empty", []string{"-q", "-u"}},
		{"clean-default-branch", "empty", []string{"-n"}},
		{"clean-edited", "edited.txt", []string{"-n"}},
		{"clean-explicit-revision", "empty", []string{"-n", "-r1.1"}},
		{"clean-explicit-tag", "empty", []string{"-n", "-rUNKNOWN"}},
		{"clean-missing-keyword", "empty", []string{"-n", "-r$"}},
		{"clean-keyword", "keyword.txt", []string{"-n", "-r$"}},
		{"clean-missing-file", "", []string{"-n", "-rUNKNOWN"}},
		{"clean-bad-mode", "empty", []string{"-n", "-kINVALID"}},
		{"diff-empty", "edited.txt", nil},
		{"diff-selector", "edited.txt", []string{"-r1.1", "-r2.1"}},
		{"merge-empty", "edited.txt", []string{"-p", "-r1.1"}},
		{"merge-working-selector", "empty", []string{"-p", "-r$"}},
		{"merge-in-place", "edited.txt", []string{"-r1.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seed := "plain.txt,v"
			if tc.name == "clean-default-branch" {
				seed = "branch.txt,v"
			}
			original := ar.MustBytes(t, seed)
			files := fstest.MapFS{
				"work/input.txt,v": &fstest.MapFile{Data: original, Mode: 0o600},
			}
			if tc.input != "" {
				var input []byte
				if tc.input != "empty" {
					input = ar.MustBytes(t, tc.input)
				}
				files["work/input.txt"] = &fstest.MapFile{Data: input, Mode: 0o600}
			}
			mem := cli.NewMemFS(files)
			command, _, _ := strings.Cut(tc.name, "-")
			args := []string{command}
			if command != "clean" {
				args = append(args, "-q")
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(append(append(args, tc.flags...), "input.txt"), &cli.Runtime{
				FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr,
				Getenv: func(k string) string {
					if k == "USER" {
						return "tester"
					}
					return ""
				},
			})
			wantStatus, err := ar.OptionalStatus(tc.name + ".status")
			if err != nil {
				t.Fatal(err)
			}
			if status != wantStatus {
				t.Errorf("exit = %d, want %d, stderr = %q", status, wantStatus, stderr.String())
			}
			if want := ar.OptionalBytes(tc.name + ".stdout"); !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.Bytes(), want)
			}
			if (command == "diff" || command == "merge") && !strings.Contains(stderr.String(), "no revisions present") {
				t.Errorf("stderr = %q, want a missing revisions diagnostic", stderr.String())
			}
			gotArchive, err := mem.ReadFile("work/input.txt,v")
			if err != nil || !bytes.Equal(gotArchive, original) {
				t.Errorf("archive = %q, %v, want %q", gotArchive, err, original)
			}
			mode := strings.TrimSpace(ar.MustString(t, tc.name+".mode"))
			if mode == "absent" {
				if _, err := mem.Stat("work/input.txt"); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("working file unexpectedly exists: %v", err)
				}
				return
			}
			gotWorking, err := mem.ReadFile("work/input.txt")
			if want := ar.OptionalBytes(tc.name + ".working"); err != nil || !bytes.Equal(gotWorking, want) {
				t.Errorf("working = %q, %v, want %q", gotWorking, err, want)
			}
			info, err := mem.Stat("work/input.txt")
			if err != nil {
				t.Fatal(err)
			}
			if writable := info.Mode().Perm()&0o200 != 0; writable != (mode == "writable") {
				t.Errorf("working mode = %o, want %s", info.Mode().Perm(), mode)
			}
		})
	}

	t.Run("malformed history protects working file", func(t *testing.T) {
		coAr, err := txtarfixture.Parse(checkoutOperationsFixture)
		if err != nil {
			t.Fatal(err)
		}
		malformed := bytes.Replace(coAr.MustBytes(t, "strict.rcs"), []byte("head\t1.1;"), []byte("head;"), 1)
		if !bytes.HasPrefix(malformed, []byte("head;")) {
			t.Fatal("could not remove the head from the nonempty archive fixture")
		}
		work := ar.MustBytes(t, "edited.txt")
		mem := cli.NewMemFS(fstest.MapFS{
			"work/input.txt,v": &fstest.MapFile{Data: malformed, Mode: 0o600},
			"work/input.txt":   &fstest.MapFile{Data: work, Mode: 0o600},
		})
		var stdout, stderr bytes.Buffer
		if status := generatedRunWithRuntime([]string{"co", "-q", "-f", "input.txt"}, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr}); status == 0 {
			t.Errorf("checkout accepted a missing head, stdout %q", stdout.String())
		}
		if got, err := mem.ReadFile("work/input.txt,v"); err != nil || !bytes.Equal(got, malformed) {
			t.Errorf("archive mutated: %q, %v", got, err)
		}
		if got, err := mem.ReadFile("work/input.txt"); err != nil || !bytes.Equal(got, work) {
			t.Errorf("working mutated: %q, %v", got, err)
		}
	})
}
