package diff

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	rcstesting "github.com/arran4/golang-rcs/internal/testing"
	"golang.org/x/tools/txtar"
)

//go:embed testdata/native/eddiff-streams.txtar
var nativeStreamFixture []byte

func TestParseNativeEdDiffPayload(t *testing.T) {
	t.Parallel()
	files := make(map[string][]byte)
	for _, file := range txtar.Parse(nativeStreamFixture).Files {
		if !strings.HasSuffix(file.Name, ".base64") {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(string(file.Data))
		if err != nil {
			t.Fatal(err)
		}
		files[file.Name] = decoded
	}
	script := files["edit.base64"]
	parsed, err := ParseEdDiff(bytes.NewReader(script))
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.String(); got != string(script) {
		t.Errorf("serialized script = %q, want %q", got, script)
	}
	source := rcstesting.NewStringLineReader(string(files["before.base64"]))
	result := &rcstesting.StringLineWriter{}
	if err := parsed.Apply(source, result); err != nil {
		t.Fatal(err)
	}
	if want := string(files["after.base64"]); result.String() != want {
		t.Errorf("applied script = %q, want %q", result.String(), want)
	}
}

func TestParseEdDiffLongLine(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("data", 32*1024)
	parsed, err := ParseEdDiff(strings.NewReader("a0 1\r\n" + line + "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.String(); got != "a0 1\n"+line+"\r\n" {
		t.Fatal("long addition or its carriage return changed")
	}
}

func TestParseEdDiffAdditionErrors(t *testing.T) {
	t.Parallel()
	readFailure := errors.New("edit script input failed")
	for _, tc := range []struct {
		name  string
		input io.Reader
		want  error
	}{
		{"truncated addition", strings.NewReader("a0 1\n"), io.ErrUnexpectedEOF},
		{"read failure", io.MultiReader(strings.NewReader("a0 2\npart"), iotest.ErrReader(readFailure)), readFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseEdDiff(tc.input)
			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("ParseEdDiff returned script = %v, error = %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestParseEdDiffRejectsMalformedHeaders(t *testing.T) {
	t.Parallel()
	for _, header := range []string{
		"a0 0",
		"a0 -1",
		"d1 0",
		"d1 -1",
		"d0 1",
		"d-1 1",
		"d1 1suffix",
		"d1 1 extra",
		"d1 0x10",
		"d1 1\x00",
	} {
		t.Run(header, func(t *testing.T) {
			if script, err := ParseEdDiff(strings.NewReader(header)); err == nil || script != nil {
				t.Errorf("ParseEdDiff(%q) = %v, %v, want a header error", header, script, err)
			}
		})
	}
}

func TestParseEdDiffPreservesHeaderSpacingSupport(t *testing.T) {
	t.Parallel()
	want := Delete{1, 2}
	for _, header := range []string{"d1 2", "d 01 02", "d1\t2  ", "d+1 +2\r\n"} {
		t.Run(header, func(t *testing.T) {
			script, err := ParseEdDiff(strings.NewReader(header))
			if err != nil || len(script) != 1 || script[0] != want {
				t.Errorf("ParseEdDiff(%q) = %v, %v, want %v", header, script, err, want)
			}
		})
	}
}
