package cli

import (
	"errors"
	"fmt"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// CommentLeader is a subcommand `gorcs comment leader` -- Print archive comment leaders
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	files: ... RCS archives
func CommentLeader(rt *Runtime, files ...string) error {
	return visitCommentArchivePaths(files, func(path string) error {
		input, err := rt.fs().Open(rt.path(path))
		if err != nil {
			return fmt.Errorf("open %s: %w", path, err)
		}
		archive, err := rcs.ParseFile(input)
		if err := errors.Join(err, input.Close()); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		_, err = fmt.Fprintf(rt.stdout(), "%s: %s\n", path, archive.Comment)
		return err
	})
}

// CommentLeaderSet is a subcommand `gorcs comment leader set` -- Set or clear an archive comment leader
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	leader: (required) --leader -c Comment leader, or an empty string to remove it
//	files: ... RCS archives
func CommentLeaderSet(rt *Runtime, leader string, files ...string) error {
	return visitCommentArchivePaths(files, func(path string) error {
		return editArchiveFile(path, func(original []byte) ([]byte, error) {
			return rcs.EditCommentLeader(original, leader)
		}, rt)
	})
}

// CommentLeaderList is a subcommand `gorcs comment leader list` -- List common comment leaders
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
func CommentLeaderList(rt *Runtime) error {
	_, err := fmt.Fprintln(rt.stdout(), "#\n//\n *\n;\n%\n--\nREM\n'")
	return err
}

func visitCommentArchivePaths(files []string, visit func(string) error) error {
	if len(files) == 0 {
		return fmt.Errorf("no files provided")
	}
	for _, path := range files {
		if !strings.HasSuffix(path, ",v") {
			path += ",v"
		}
		if err := visit(path); err != nil {
			return err
		}
	}
	return nil
}
