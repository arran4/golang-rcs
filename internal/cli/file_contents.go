package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// checkUnchangedContents also catches in-place writes that restore the file's
// size and timestamp. Compare in chunks to avoid keeping a second file copy.
func checkUnchangedContents(path string, previous os.FileInfo, expected []byte, ops ...any) (err error) {
	fsys := resolveFS(ops...)
	if err := checkUnchanged(path, previous, fsys); err != nil {
		return err
	}
	file, err := fsys.Open(path)
	if err != nil {
		return fmt.Errorf("recheck %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("recheck %s: %w", path, err)
	}
	if !sameFileSnapshot(info, previous, fsys) || info.Size() != int64(len(expected)) {
		return fmt.Errorf("%s changed while preparing the update", path)
	}
	var buffer [32 * 1024]byte
	for len(expected) != 0 {
		chunk := buffer[:min(len(expected), len(buffer))]
		if _, err := io.ReadFull(file, chunk); err != nil {
			return fmt.Errorf("recheck %s: %w", path, err)
		}
		if !bytes.Equal(chunk, expected[:len(chunk)]) {
			return fmt.Errorf("%s changed while preparing the update", path)
		}
		expected = expected[len(chunk):]
	}
	return checkUnchanged(path, previous, fsys)
}
