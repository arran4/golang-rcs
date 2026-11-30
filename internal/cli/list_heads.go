package cli

import (
	"fmt"
	rcs "github.com/arran4/golang-rcs"
	"time"
)

// ListHeadsCommand is a subcommand `gorcs list-heads` -- List revision headers
//
// Flags:
//
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process
func ListHeadsCommand(useMmap, globalMmap bool, files ...string) error {
	return ListHeads(useMmap || globalMmap, files...)
}

func ListHeads(useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files); err != nil {
		return err
	}
	for _, f := range files {
		if err := listHeadsFile(f, useMmap); err != nil {
			return err
		}
	}
	return nil
}

func listHeadsFile(fn string, useMmap bool) error {
	f, err := OpenFile(fn, useMmap)
	if err != nil {
		return fmt.Errorf("error with file: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()
	fmt.Println("Parsing: ", fn)
	r, err := rcs.ParseFile(f)
	if err != nil {
		return fmt.Errorf("error parsing %s: %w", fn, err)
	}
	for _, rh := range r.RevisionHeads {
		dt, _ := rh.Date.DateTime()
		fmt.Printf("%s on %s by %s\n", rh.Revision, dt.In(time.Local), rh.Author)
	}
	return nil
}
