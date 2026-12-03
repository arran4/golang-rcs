package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func editArchiveFile(path string, edit func([]byte) ([]byte, error)) error {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", path, err)
	}
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular archive", path)
	}
	original, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	updated, err := edit(original)
	if err != nil {
		return fmt.Errorf("edit archive %s: %w", path, err)
	}
	if bytes.Equal(original, updated) {
		return nil
	}
	if err := stageArchiveReplacement(target, info.Mode().Perm(), updated, func() error {
		return checkUnchangedContents(target, info, original)
	}); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// writeFileExclusive writes a new file and removes it if writing fails.
func writeFileExclusive(path string, data []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, removeStagedFile(path))
	}
	return nil
}

// replaceArchive preserves archive permissions and follows existing symlinks.
// Keep the original archive in place until its replacement is complete.
func replaceArchive(path string, data []byte) error {
	target, info, err := archiveSnapshot(path)
	if err != nil {
		return err
	}
	return replaceArchiveFromSnapshot(target, info, data)
}

func archiveSnapshot(path string) (string, os.FileInfo, error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s is not a regular file", path)
	}
	return target, info, nil
}

func replaceArchiveFromSnapshot(target string, info os.FileInfo, data []byte) error {
	return stageArchiveReplacement(target, info.Mode().Perm(), data, func() error {
		return checkUnchanged(target, info)
	})
}

func stageArchiveReplacement(target string, mode os.FileMode, data []byte, recheck func() error) error {
	temp, err := stageFile(target, mode, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	defer func() { _ = removeStagedFile(temp) }()
	if err := recheck(); err != nil {
		return err
	}
	return replaceStagedFile(temp, target)
}

func checkUnchanged(path string, previous os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("recheck %s: %w", path, err)
	}
	if !sameFileSnapshot(current, previous) {
		return fmt.Errorf("%s changed while preparing the update", path)
	}
	return nil
}

func regularFileInfo(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return info, nil
}

func sameFileSnapshot(current, previous os.FileInfo) bool {
	return os.SameFile(current, previous) && current.Mode() == previous.Mode() &&
		current.Size() == previous.Size() && current.ModTime().Equal(previous.ModTime())
}

func stageFile(target string, mode os.FileMode, write func(io.Writer) error, modified ...time.Time) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(target), ".gorcs-*")
	if err != nil {
		return "", err
	}
	temp := file.Name()
	if err := finishFileWrite(file, mode, write, modified...); err != nil {
		return "", errors.Join(err, removeStagedFile(temp))
	}
	return temp, nil
}

func finishFileWrite(file *os.File, mode os.FileMode, write func(io.Writer) error, modified ...time.Time) error {
	err := write(file)
	if err == nil && len(modified) == 0 {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil || len(modified) == 0 {
		return err
	}

	// Apply the revision time after closing the writer and before making the file read-only.
	if err := os.Chtimes(file.Name(), time.Time{}, modified[0]); err != nil {
		return err
	}
	return os.Chmod(file.Name(), mode)
}

func replaceStagedFile(temp, target string) error {
	err := os.Rename(temp, target)
	if err == nil || runtime.GOOS != "windows" || !errors.Is(err, os.ErrPermission) {
		return err
	}

	// Windows refuses replacement of a destination with the read-only
	// attribute set. Keep its original mode if the retry fails.
	info, statErr := os.Lstat(target)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0200 != 0 {
		return err
	}
	if writableErr := os.Chmod(target, info.Mode().Perm()|0200); writableErr != nil {
		return errors.Join(err, writableErr)
	}
	if err := os.Rename(temp, target); err != nil {
		return errors.Join(err, os.Chmod(target, info.Mode().Perm()))
	}
	return nil
}

func removeStagedFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
		if chmodErr := os.Chmod(path, 0600); chmodErr != nil {
			return errors.Join(err, chmodErr)
		}
		return os.Remove(path)
	}
	return err
}
