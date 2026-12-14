package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// Init is a subcommand `gorcs init` -- Initialize an RCS archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	description: -t description of the file
//	files: ... List of working files to process
func Init(rt *Runtime, description string, files ...string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	for _, file := range files {
		if err := initFileWithRuntime(rt, description, file); err != nil {
			return err
		}
	}
	return nil
}

func initFile(description, workingFile string) error {
	return initFileWithRuntime(nil, description, workingFile)
}

func initFileWithRuntime(rt *Runtime, description, workingFile string) error {
	rcsFile := workingFile
	if !strings.HasSuffix(rcsFile, ",v") {
		rcsFile += ",v"
	}

	f := rcs.NewFile()
	if description != "" {
		f.Description = description
	}

	mode := os.FileMode(0600)
	if envMode := rt.getenv("GORCS_INIT_MODE"); envMode != "" {
		if m, err := strconv.ParseUint(envMode, 8, 32); err == nil {
			mode = os.FileMode(m)
		}
	}

	if err := writeFileExclusive(rcsFile, []byte(f.String()), mode, rt); os.IsExist(err) {
		return fmt.Errorf("file %s already exists", rcsFile)
	} else if err != nil {
		return fmt.Errorf("write %s: %w", rcsFile, err)
	}

	return nil
}
