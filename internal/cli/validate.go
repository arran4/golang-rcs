package cli

import "os"

// ValidateCommand is a subcommand `gorcs validate` -- Validate an RCS archive
//
// Flags:
//
//	output: -o --output Output file path
//	force: -f --force Force overwrite output
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process, or - for stdin
func ValidateCommand(output string, force, useMmap, globalMmap bool, files ...string) error {
	return Validate(output, force, useMmap || globalMmap, files...)
}

func Validate(output string, force, useMmap bool, files ...string) error {
	var err error
	if files, err = ensureFiles(files); err != nil {
		return err
	}
	// Validate is currently functionally identical to Format (parse and re-serialize).
	// If validation rules diverge in future, logic can be separated here.
	return runFormat(os.Stdin, os.Stdout, output, force, false, false, false, useMmap, files...)
}
