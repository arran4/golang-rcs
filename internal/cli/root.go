package cli

import gorcscmd "github.com/arran4/golang-rcs/cmd"

// Root is a subcommand `gorcs` -- Work with RCS archives
//
// Flags:
//
//	globalMmap: -m --mmap Use memory-mapped input for commands that support it
func Root(globalMmap bool) error {
	return gorcscmd.ErrPrintHelp
}
