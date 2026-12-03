package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
)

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
