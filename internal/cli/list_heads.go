package cli

import (
	"fmt"
	"time"

	rcs "github.com/arran4/golang-rcs"
)

// ListHeads is a subcommand `gorcs list-heads` -- List revision headers
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process
func ListHeads(rt *Runtime, useMmap, globalMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files, rt); err != nil {
		return err
	}
	effectiveMmap := useMmap || globalMmap
	for _, f := range files {
		if err := listHeadsFile(rt, f, effectiveMmap); err != nil {
			return err
		}
	}
	return nil
}

func listHeadsFile(rt *Runtime, fn string, useMmap bool) error {
	f, err := OpenFile(fn, useMmap, rt)
	if err != nil {
		return fmt.Errorf("error with file: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()
	_, _ = fmt.Fprintln(rt.stdout(), "Parsing: ", fn)
	r, err := rcs.ParseFile(f)
	if err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}
	for _, rh := range r.RevisionHeads {
		dt, _ := rh.Date.DateTime()
		_, _ = fmt.Fprintf(rt.stdout(), "%s on %s by %s\n", rh.Revision, dt.In(time.Local), rh.Author)
	}
	return nil
}
