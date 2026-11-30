package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	rcs "github.com/arran4/golang-rcs"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/normalize-revisions.txtar
var normalizationFixture []byte

func TestNormalizeRevisionsNativeHistories(t *testing.T) {
	fixture := loadNormalizationFixture(t)
	native, err := exec.LookPath("co")
	if os.Getenv("RCS_ORACLE_REQUIRED") == "1" && err != nil {
		t.Fatalf("native co: %v", err)
	}
	for _, pad := range []bool{false, true} {
		name := "align"
		if pad {
			name = "pad"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a := writeNormalizationInput(t, dir, "a", fixture["a.rcs"])
			b := writeNormalizationInput(t, dir, "b", fixture["b.rcs"])
			args := []string{"normalize-revisions"}
			if pad {
				args = append(args, "--pad-commits")
			}
			root, err := NewRoot("gorcs", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if err := root.Execute(append(args, a, b)); err != nil {
				t.Fatal(err)
			}

			gotA, gotB := readNormalizationResult(t, a), readNormalizationResult(t, b)
			wantA := map[string]string{
				"1.1": "a-2.1.txt", "1.3": "a-2.2.txt",
				"1.1.2.1": "a-2.1.2.1.txt", "1.1.2.1.4.1": "a-2.1.2.1.4.1.txt",
			}
			wantB := map[string]string{"1.0": "b-1.1.txt", "1.2": "b-1.2.txt", "1.4": "b-1.3.txt"}
			headA := "1.3"
			if pad {
				headA = "1.4"
				wantA["1.0"], wantA["1.2"], wantA["1.4"] = "a-2.1.txt", "a-2.1.txt", "a-2.2.txt"
				wantB["1.1"], wantB["1.3"] = "b-1.1.txt", "b-1.2.txt"
			}
			checkNormalizationContents(t, native, a, gotA, fixture, wantA)
			checkNormalizationContents(t, native, b, gotB, fixture, wantB)
			deltaLocations := map[string]string{"1.1.2.1": "2.1.2.1", "1.1.2.1.4.1": "2.1.2.1.4.1"}
			if pad {
				deltaLocations["1.2"] = "2.1"
			} else {
				deltaLocations["1.1"] = "2.1"
			}
			checkOriginalNormalizationDeltas(t, fixture["a.rcs"], gotA, deltaLocations)

			if gotA.Head != headA || gotA.Branch != "1.1.2" || gotB.Head != "1.4" {
				t.Errorf("head A = %s, branch = %s, head B = %s", gotA.Head, gotA.Branch, gotB.Head)
			}
			if diff := cmp.Diff([]*rcs.Lock{{User: "tester", Revision: "1.3"}}, gotA.Locks); diff != "" {
				t.Errorf("locks (-want +got):\n%s", diff)
			}
			wantSymbols := map[string]string{"BR": "1.1.2", "LIVE": "1.3", "NESTED": "1.1.2.1.4.1"}
			symbols := make(map[string]string)
			for _, symbol := range gotA.Symbols {
				symbols[symbol.Name] = symbol.Revision
			}
			if diff := cmp.Diff(wantSymbols, symbols); diff != "" {
				t.Errorf("symbols (-want +got):\n%s", diff)
			}
			wantBranches := map[string][]rcs.Num{"1.1": {"1.1.2.1"}, "1.1.2.1": {"1.1.2.1.4.1"}}
			for _, head := range gotA.RevisionHeads {
				if len(head.Branches) == 0 && len(wantBranches[head.Revision.String()]) == 0 {
					continue
				}
				if diff := cmp.Diff(wantBranches[head.Revision.String()], head.Branches); diff != "" {
					t.Errorf("branches at %s (-want +got):\n%s", head.Revision, diff)
				}
			}

			if native != "" {
				for ref, expected := range map[string]string{"LIVE": "a-2.2.txt", "BR": "a-2.1.2.1.txt", "NESTED": "a-2.1.2.1.4.1.txt", "": "a-2.1.2.1.txt"} {
					checkNativeNormalizationCheckout(t, native, a, ref, fixture[expected])
				}
			}
		})
	}
}

func checkOriginalNormalizationDeltas(t *testing.T, input []byte, output *rcs.File, locations map[string]string) {
	t.Helper()
	original, err := rcs.ParseFile(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	text := make(map[string]string)
	for _, content := range original.RevisionContents {
		text[content.Revision] = content.Text
	}
	for _, content := range output.RevisionContents {
		before, ok := locations[content.Revision]
		if ok && content.Text != text[before] {
			t.Errorf("deltatext changed for %s mapped to %s", before, content.Revision)
		}
	}
}

func TestNormalizeRevisionsMapsCVSReferences(t *testing.T) {
	fixture := loadNormalizationFixture(t)
	input := bytes.Replace(fixture["a.rcs"], []byte("BR:2.1.2"), []byte("BR:2.1.0.2"), 1)
	input = bytes.Replace(input, []byte("next\t2.1;"), []byte("next\t2.1;\nmergepoint\t@2.1.2.1@;"), 1)
	dir := t.TempDir()
	a := writeNormalizationInput(t, dir, "a", input)
	b := writeNormalizationInput(t, dir, "b", fixture["b.rcs"])
	root, err := NewRoot("gorcs", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Execute([]string{"normalize-revisions", a, b}); err != nil {
		t.Fatal(err)
	}
	output := readNormalizationResult(t, a)
	symbols := make(map[string]string)
	for _, symbol := range output.Symbols {
		symbols[symbol.Name] = symbol.Revision
	}
	if got := symbols["BR"]; got != "1.1.0.2" {
		t.Errorf("CVS branch symbol = %q, want 1.1.0.2", got)
	}
	if diff := cmp.Diff(rcs.PhraseValues{rcs.QuotedString("1.1.2.1")}, output.RevisionHeads[0].Mergepoint); diff != "" {
		t.Errorf("mergepoint (-want +got):\n%s", diff)
	}
}

func TestNormalizeRevisionsRefusesAmbiguousBatch(t *testing.T) {
	fixture := loadNormalizationFixture(t)
	bad := bytes.Replace(fixture["a.rcs"], []byte("2020.01.04.00.00.00"), []byte("2020.01.02.00.00.00"), 1)
	if bytes.Equal(bad, fixture["a.rcs"]) {
		t.Fatal("fixture date was not replaced")
	}
	dir := t.TempDir()
	b := writeNormalizationInput(t, dir, "b", fixture["b.rcs"])
	a := writeNormalizationInput(t, dir, "a", bad)
	root, err := NewRoot("gorcs", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Execute([]string{"normalize-revisions", "--pad-commits", b, a}); err == nil || !strings.Contains(err.Error(), "duplicate or out-of-order trunk timestamp") {
		t.Fatalf("normalize-revisions error = %v", err)
	}
	for path, original := range map[string][]byte{a: bad, b: fixture["b.rcs"]} {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(original, got) {
			t.Errorf("%s changed after refused normalization: %v", path, err)
		}
	}
}

func loadNormalizationFixture(t *testing.T) map[string][]byte {
	t.Helper()
	fixture := make(map[string][]byte)
	for _, entry := range txtar.Parse(normalizationFixture).Files {
		name, ok := strings.CutSuffix(entry.Name, ".base64")
		if !ok {
			continue
		}
		content, err := base64.StdEncoding.DecodeString(string(entry.Data))
		if err != nil {
			t.Fatalf("decode %s: %v", entry.Name, err)
		}
		fixture[name] = content
	}
	return fixture
}

func writeNormalizationInput(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(dir, name+".txt,v")
	if err := os.WriteFile(path, content, 0400); err != nil {
		t.Fatal(err)
	}
	return path
}

func readNormalizationResult(t *testing.T, path string) *rcs.File {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0200 != 0 {
		t.Errorf("%s lost read-only mode", path)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := rcs.ParseFile(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return archive
}

func checkNormalizationContents(t *testing.T, native, path string, archive *rcs.File, fixture map[string][]byte, revisions map[string]string) {
	t.Helper()
	if got, want := len(archive.RevisionHeads), len(revisions); got != want {
		t.Errorf("%s has %d revisions, want %d", path, got, want)
	}
	for _, header := range archive.RevisionHeads {
		id := header.Revision.String()
		fixtureName := revisions[id]
		want, ok := fixture[fixtureName]
		if !ok {
			t.Errorf("unexpected revision %s in %s", id, path)
			continue
		}
		if strings.Count(id, ".") == 1 {
			got, err := archive.Checkout("", rcs.WithRevision(id))
			if err != nil || got.Content != string(want) {
				t.Errorf("Go checkout of %s:%s = %+v, %v, want %q", path, id, got, err, want)
			}
		}
		if native != "" {
			checkNativeNormalizationCheckout(t, native, path, id, want)
		}
	}
}

func checkNativeNormalizationCheckout(t *testing.T, native, path, revision string, want []byte) {
	t.Helper()
	cmd := exec.Command(native, "-q", "-p"+revision, "-ko", path)
	cmd.Env = append(os.Environ(), "RCSINIT=", "TZ=UTC", "LC_ALL=C")
	got, err := cmd.Output()
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("GNU checkout %s:%s = %q, %v, want %q", path, revision, got, err, want)
	}
}
