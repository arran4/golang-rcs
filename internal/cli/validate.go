package cli

import "os"

// Validate is a subcommand `gorcs validate` -- Validate an RCS archive
//
// Flags:
//
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func Validate(output string, force, useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files); err != nil {
		return err
	}
	// Validate is currently functionally identical to Format (parse and re-serialize).
	// If validation rules diverge in future, logic can be separated here.
	return runFormat(os.Stdin, os.Stdout, output, force, false, false, false, useMmap, files...)
}
