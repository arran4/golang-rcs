package cli

import (
	"fmt"

	rcs "github.com/arran4/golang-rcs"
)

// SymbolsSet is a subcommand `gorcs symbols set` -- Assign a name to an archive revision or branch
//
// Flags:
//
//	name: (required) --name Symbolic name
//	revision: --revision -r Revision, branch, or symbolic target (defaults to the latest revision on the default branch)
//	replace: --replace Allow an existing name to move to a different target
//	archives: ... RCS archive paths
func SymbolsSet(name, revision string, replace bool, archives ...string) error {
	symbol := rcs.Symbol{Name: name, Revision: revision}
	if replace {
		return editArchiveSymbols(archives, rcs.ReplaceSymbol(symbol))
	}
	return editArchiveSymbols(archives, rcs.AddSymbol(symbol))
}

// SymbolsRemove is a subcommand `gorcs symbols remove` -- Remove a symbolic name from an archive
//
// Flags:
//
//	name: (required) --name Symbolic name
//	archives: ... RCS archive paths
func SymbolsRemove(name string, archives ...string) error {
	return editArchiveSymbols(archives, rcs.RemoveSymbol(name))
}

func editArchiveSymbols(archives []string, edit any) error {
	if len(archives) == 0 {
		return fmt.Errorf("no archives provided")
	}
	for _, path := range archives {
		if err := editArchiveFile(path, func(original []byte) ([]byte, error) {
			return rcs.EditSymbols(original, edit)
		}); err != nil {
			return err
		}
	}
	return nil
}
