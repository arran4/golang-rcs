package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
)

type fileContentsSnapshot struct {
	info   os.FileInfo
	digest *[sha256.Size]byte
}

func captureFileContents(path string, info os.FileInfo, ops ...any) (fileContentsSnapshot, error) {
	fsys := resolveFS(ops...)
	snapshot := fileContentsSnapshot{info: info}
	digest, err := readFileDigest(path, info, fsys)
	var openErr *os.PathError
	if errors.As(err, &openErr) && openErr.Op == "open" && errors.Is(err, os.ErrPermission) {
		// Directory permissions may allow replacement of a write-only file.
		return snapshot, nil
	}
	if err != nil {
		return fileContentsSnapshot{}, err
	}
	snapshot.digest = &digest
	return snapshot, nil
}

func (snapshot fileContentsSnapshot) recheck(path string, ops ...any) error {
	fsys := resolveFS(ops...)
	if snapshot.digest == nil {
		return checkUnchanged(path, snapshot.info, fsys)
	}
	current, err := readFileDigest(path, snapshot.info, fsys)
	if err != nil {
		return err
	}
	if current != *snapshot.digest {
		return fmt.Errorf("%s changed while preparing the update", path)
	}
	return nil
}

func readFileDigest(path string, before os.FileInfo, ops ...any) (digest [sha256.Size]byte, err error) {
	fsys := resolveFS(ops...)
	if err := checkUnchanged(path, before, fsys); err != nil {
		return digest, err
	}
	f, err := fsys.Open(path)
	if err != nil {
		return digest, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()

	info, err := f.Stat()
	if err != nil {
		return digest, fmt.Errorf("recheck %s: %w", path, err)
	}
	if _, isOS := fsys.(osFS); isOS && !os.SameFile(info, before) {
		return digest, fmt.Errorf("%s changed while preparing the update", path)
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return digest, fmt.Errorf("recheck %s: %w", path, err)
	}
	return [sha256.Size]byte(hash.Sum(nil)), checkUnchanged(path, before, fsys)
}
