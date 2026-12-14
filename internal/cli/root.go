package cli

import gorcscmd "github.com/arran4/golang-rcs/cmd"

// Root is a subcommand `gorcs` -- Work with RCS archives
//
// Flags:
//
//	rt: (root context) Injectable runtime dependencies for streams and filesystem
//	globalMmap: -m --mmap Use memory-mapped input for commands that support it
func Root(rt *Runtime, globalMmap bool) error {
	return gorcscmd.ErrPrintHelp
}
