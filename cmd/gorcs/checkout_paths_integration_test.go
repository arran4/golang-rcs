package main

import (
	"bytes"
	_ "embed"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/arran4/golang-rcs/internal/cli"
	"github.com/arran4/golang-rcs/internal/testing/txtarfixture"
)

//go:embed testdata/checkout-paths.txtar
var checkoutPathsFixture []byte

func TestCheckoutArchivePaths(t *testing.T) {
	ar, err := txtarfixture.Parse(checkoutPathsFixture)
	if err != nil {
		t.Fatal(err)
	}
	filesMap := map[string]string{
		"RCS/input.txt":             "suffixless.rcs",
		"RCS/input.txt,v":           "rcs-suffixed.rcs",
		"input.txt,v":               "sidecar.rcs",
		"project/RCS/input.txt":     "suffixless.rcs",
		"project/RCS/sub/input.txt": "suffixless.rcs",
		"project/input.txt":         "suffixless.rcs",
		"dest/input.txt":            "edited.txt",
	}
	for _, tc := range []struct {
		name, working string
		files, args   []string
	}{
		{"suffixless-fallback", "input.txt", []string{"RCS/input.txt"}, []string{"-p", "input.txt"}},
		{"sidecar-precedes-suffixless", "input.txt", []string{"RCS/input.txt", "input.txt,v"}, []string{"-p", "input.txt"}},
		{"rcs-suffixed-precedes-sidecar", "input.txt", []string{"RCS/input.txt", "input.txt,v", "RCS/input.txt,v"}, []string{"-p", "input.txt"}},
		{"explicit-suffixless", "input.txt", []string{"RCS/input.txt", "input.txt,v", "RCS/input.txt,v"}, []string{"-p", "RCS/input.txt"}},
		{"archive-alone", "input.txt", []string{"project/RCS/sub/input.txt"}, []string{"project/RCS/sub/input.txt"}},
		{"archive-first", "dest/input.txt", []string{"project/RCS/sub/input.txt"}, []string{"project/RCS/sub/input.txt", "dest/input.txt"}},
		{"working-first", "dest/input.txt", []string{"project/RCS/sub/input.txt"}, []string{"dest/input.txt", "project/RCS/sub/input.txt"}},
		{"nested-fallback", "project/input.txt", []string{"project/RCS/input.txt"}, []string{"project/input.txt"}},
		{"protected-destination", "dest/input.txt", []string{"project/RCS/sub/input.txt", "dest/input.txt"}, []string{"project/RCS/sub/input.txt", "dest/input.txt"}},
		{"missing-explicit", "input.txt", []string{"RCS/input.txt,v"}, []string{"-p", "RCS/input.txt"}},
		{"outside-rcs-dir", "project/input.txt", []string{"project/input.txt"}, []string{"-p", "project/input.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsFiles := fstest.MapFS{}
			wantFiles := map[string][]byte{}
			for _, path := range tc.files {
				data := ar.MustBytes(t, filesMap[path])
				fsFiles["work/"+path] = &fstest.MapFile{Data: data, Mode: 0o600}
				wantFiles[path] = data
			}
			if content, ok := ar.Bytes(tc.name + ".working"); ok {
				wantFiles[tc.working] = content
			}
			mem := cli.NewMemFS(fsFiles)
			args := []string{"co", "-q", "-wtester"}
			for _, arg := range tc.args {
				args = append(args, filepath.FromSlash(arg))
			}
			var stdout, stderr bytes.Buffer
			status := generatedRunWithRuntime(args, &cli.Runtime{FS: mem, Dir: "work", Stdout: &stdout, Stderr: &stderr})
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
			for name, entry := range mem.Files {
				if entry.Mode.IsDir() || !bytes.HasPrefix([]byte(name), []byte("work/")) {
					continue
				}
				rel := name[len("work/"):]
				want, ok := wantFiles[rel]
				if !ok || !bytes.Equal(entry.Data, want) {
					t.Errorf("file %s = %q, want %q", rel, entry.Data, want)
				}
				delete(wantFiles, rel)
			}
			for missing := range wantFiles {
				t.Errorf("missing file %s (%v)", missing, fs.ErrNotExist)
			}
		})
	}
}
