package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestMarkdownArchiveHeaders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		strict     bool
		access     string
		users      []string
		omitStrict bool
	}{
		{name: "strict and empty access", strict: true, access: "access;"},
		{name: "nonstrict and named access", access: "access user;", users: []string{"user"}},
		{name: "legacy unspecified strictness", strict: true, access: "access;", omitStrict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bytes.Replace(truncatedDateTestFile, []byte("access;"), []byte(tc.access), 1)
			if !tc.strict {
				input = bytes.Replace(input, []byte("locks; strict;"), []byte("locks;"), 1)
			}
			var markdown, output bytes.Buffer
			if err := runToMarkdown(bytes.NewReader(input), &markdown, "-", false, "-"); err != nil {
				t.Fatal(err)
			}
			document := markdown.Bytes()
			if tc.omitStrict {
				document = bytes.Replace(document, []byte("Strict\n: true\n"), nil, 1)
			}
			if err := runFromMarkdown(bytes.NewReader(document), &output, "-", false, false, "-"); err != nil {
				t.Fatal(err)
			}
			restored, err := rcs.ParseFile(bytes.NewReader(output.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			if restored.Strict != tc.strict {
				t.Errorf("Strict = %t, want %t", restored.Strict, tc.strict)
			}
			if !restored.Access {
				t.Error("import omitted the required access header")
			}
			if diff := cmp.Diff(tc.users, restored.AccessUsers, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("access users changed (-want +got):\n%s", diff)
			}

			t.Run("GNU RCS", func(t *testing.T) {
				rlog, err := exec.LookPath("rlog")
				if err != nil {
					t.Skip("GNU RCS rlog unavailable")
				}
				path := filepath.Join(t.TempDir(), "restored,v")
				if err := os.WriteFile(path, output.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(rlog, path)
				cmd.Env = append(os.Environ(), "LC_ALL=C")
				log, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("GNU rlog rejected restored archive: %v\n%s", err, log)
				}
				if strict := bytes.Contains(log, []byte("locks: strict")); strict != tc.strict {
					t.Errorf("GNU rlog strict locking = %t, want %t\n%s", strict, tc.strict, log)
				}
			})
		})
	}
}
