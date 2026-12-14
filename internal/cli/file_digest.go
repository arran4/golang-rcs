package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
)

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
