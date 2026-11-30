package cli

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// BranchesDefaultSet is a subcommand `gorcs branches default set` -- Set the default branch
//
// Flags:
//
//	name: default branch name/revision to set
//	files: ... List of working files to process
func BranchesDefaultSet(name string, files ...string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("default branch name is required")
	}
	defaultBranch, err := normalizeDefaultBranch(name)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}

	for _, file := range files {
		rcsFile := file
		if !strings.HasSuffix(rcsFile, ",v") {
			rcsFile += ",v"
		}
		if err := editArchiveFile(rcsFile, func(original []byte) ([]byte, error) {
			return rcs.EditDefaultBranch(original, defaultBranch)
		}); err != nil {
			return err
		}
		fmt.Printf("set default branch for %s to %s\n", filepath.Base(file), defaultBranch)
	}
	return nil
}

func normalizeDefaultBranch(name string) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) < 3 {
		return "", fmt.Errorf("invalid default branch name: %q", name)
	}
	for _, p := range parts {
		if p == "" || p[0] == '+' || p[0] == '-' {
			return "", fmt.Errorf("invalid default branch name: %q", name)
		}
		if _, err := strconv.Atoi(p); err != nil {
			return "", fmt.Errorf("invalid default branch name: %q", name)
		}
	}
	if len(parts)%2 == 0 {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, "."), nil
}
