package cli

import (
	"bytes"
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// SymbolsSet is a subcommand `gorcs symbols set` -- Assign a name to an archive revision or branch
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	name: (required) --name Symbolic name
//	revision: --revision -r Revision, branch, symbolic target, or $ for the working file revision (defaults to the latest revision on the default branch)
//	replace: --replace Allow an existing name to move to a different target
//	archives: ... RCS archive paths
func SymbolsSet(rt *Runtime, name, revision string, replace bool, archives ...string) error {
	return editArchiveSymbols(rt, archives, func(path string, original []byte) ([]byte, error) {
		target := revision
		if strings.TrimLeft(target, " \t") == "$" {
			if !validKeywordIdentifier(name, rcs.ScanTokenSym) {
				return nil, fmt.Errorf("invalid symbol name %q", name)
			}
			var err error
			target, err = readWorkingSymbolRevision(rt, path)
			if err != nil {
				return nil, err
			}
			if target == "" {
				_, err := rcs.ParseFile(bytes.NewReader(original))
				return original, err
			}
		}
		symbol := rcs.Symbol{Name: name, Revision: target}
		if replace {
			return rcs.EditSymbols(original, rcs.ReplaceSymbol(symbol))
		}
		return rcs.EditSymbols(original, rcs.AddSymbol(symbol))
	})
}

// SymbolsRemove is a subcommand `gorcs symbols remove` -- Remove a symbolic name from an archive
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	name: (required) --name Symbolic name
//	archives: ... RCS archive paths
func SymbolsRemove(rt *Runtime, name string, archives ...string) error {
	return editArchiveSymbols(rt, archives, func(_ string, original []byte) ([]byte, error) {
		return rcs.EditSymbols(original, rcs.RemoveSymbol(name))
	})
}

func editArchiveSymbols(rt *Runtime, archives []string, edit func(string, []byte) ([]byte, error)) error {
	if len(archives) == 0 {
		return fmt.Errorf("no archives provided")
	}
	for _, path := range archives {
		if err := editArchiveFile(path, func(original []byte) ([]byte, error) {
			return edit(path, original)
		}, rt); err != nil {
			return err
		}
	}
	return nil
}
