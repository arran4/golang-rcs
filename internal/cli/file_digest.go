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

func captureFileContents(path string, info os.FileInfo) (fileContentsSnapshot, error) {
	snapshot := fileContentsSnapshot{info: info}
	digest, err := readFileDigest(path, info)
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

func (snapshot fileContentsSnapshot) recheck(path string) error {
	if snapshot.digest == nil {
		return checkUnchanged(path, snapshot.info)
	}
	current, err := readFileDigest(path, snapshot.info)
	if err != nil {
		return err
	}
	if current != *snapshot.digest {
		return fmt.Errorf("%s changed while preparing the update", path)
	}
	return nil
}

func readFileDigest(path string, before os.FileInfo) (digest [sha256.Size]byte, err error) {
	if err := checkUnchanged(path, before); err != nil {
		return digest, err
	}
	f, err := os.Open(path)
	if err != nil {
		return digest, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()

	info, err := f.Stat()
	if err != nil {
		return digest, fmt.Errorf("recheck %s: %w", path, err)
	}
	if !os.SameFile(info, before) {
		return digest, fmt.Errorf("%s changed while preparing the update", path)
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return digest, fmt.Errorf("recheck %s: %w", path, err)
	}
	return [sha256.Size]byte(hash.Sum(nil)), checkUnchanged(path, before)
}
