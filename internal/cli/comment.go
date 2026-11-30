package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	rcs "github.com/arran4/golang-rcs"
)

// CommentLeader is a subcommand `gorcs comment leader` -- Print archive comment leaders
//
// Flags:
//
//	files: ... RCS archives
func CommentLeader(files ...string) error {
	return visitCommentArchivePaths(files, func(path string) error {
		input, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("open %s: %w", path, err)
		}
		archive, err := rcs.ParseFile(input)
		if err := errors.Join(err, input.Close()); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		_, err = fmt.Fprintf(os.Stdout, "%s: %s\n", path, archive.Comment)
		return err
	})
}

// CommentLeaderSet is a subcommand `gorcs comment leader set` -- Set or clear an archive comment leader
//
// Flags:
//
//	leader: (required) --leader -c Comment leader, or an empty string to remove it
//	files: ... RCS archives
func CommentLeaderSet(leader string, files ...string) error {
	return visitCommentArchivePaths(files, func(path string) error {
		return editArchiveFile(path, func(original []byte) ([]byte, error) {
			return rcs.EditCommentLeader(original, leader)
		})
	})
}

// CommentLeaderList is a subcommand `gorcs comment leader list` -- List common comment leaders
func CommentLeaderList() error {
	_, err := fmt.Fprintln(os.Stdout, "#\n//\n *\n;\n%\n--\nREM\n'")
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
