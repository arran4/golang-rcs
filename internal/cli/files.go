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

type withModTime struct {
	mtime time.Time
}

func resolveRuntime(ops ...any) *Runtime {
	var rt *Runtime
	var fsys FileSystem
	for _, op := range ops {
		switch v := op.(type) {
		case *Runtime:
			if v != nil {
				rt = v
			}
		case fsOption:
			if v.fs != nil {
				fsys = v.fs
			}
		case FileSystem:
			if v != nil {
				fsys = v
			}
		}
	}
	if rt == nil {
		if fsys == nil {
			return nil
		}
		return &Runtime{FS: fsys}
	}
	if fsys != nil && rt.FS == nil {
		cp := *rt
		cp.FS = fsys
		return &cp
	}
	return rt
}

// writeOutput writes a new file exclusively or replaces it when force is true.
func writeOutput(path string, data []byte, force bool, ops ...any) error {
	rt := resolveRuntime(ops...)
	err := writeFileExclusive(path, data, 0644, rt)
	if os.IsExist(err) {
		if !force {
			return fmt.Errorf("output file %s already exists, use -f to force overwrite", path)
		}
		err = replaceArchive(path, data, rt)
	}
	if err != nil {
		return fmt.Errorf("error writing output to %s: %w", path, err)
	}
	_, _ = fmt.Fprintf(rt.stdout(), "Wrote: %s\n", path)
	return nil
}

// writeFileExclusive writes a new file and removes it if writing fails.
func writeFileExclusive(path string, data []byte, mode os.FileMode, ops ...any) error {
	rt := resolveRuntime(ops...)
	fsys := rt.fs()
	full := rt.path(path)
	file, err := fsys.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, removeStagedFile(full, fsys))
	}
	return nil
}

// replaceArchive preserves archive permissions and follows existing symlinks.
// Keep the original archive in place until its replacement is complete.
func replaceArchive(path string, data []byte, ops ...any) error {
	rt := resolveRuntime(ops...)
	fsys := rt.fs()
	target, info, err := archiveSnapshot(rt.path(path), fsys)
	if err != nil {
		return err
	}
	return replaceArchiveFromSnapshot(target, info, data, fsys)
}

func regularFileInfo(path string, ops ...any) (os.FileInfo, error) {
	fsys := resolveFS(ops...)
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return info, nil
}

func archiveSnapshot(path string, ops ...any) (string, os.FileInfo, error) {
	fsys := resolveFS(ops...)
	target, err := fsys.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	info, err := fsys.Stat(target)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s is not a regular file", path)
	}
	return target, info, nil
}

func replaceArchiveFromSnapshot(target string, info os.FileInfo, data []byte, ops ...any) error {
	fsys := resolveFS(ops...)
	return stageArchiveReplacement(target, info.Mode().Perm(), data, func() error {
		return checkUnchanged(target, info, fsys)
	}, fsys)
}

func stageArchiveReplacement(target string, mode os.FileMode, data []byte, recheck func() error, ops ...any) error {
	fsys := resolveFS(ops...)
	temp, err := stageFile(target, mode, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, fsys)
	if err != nil {
		return err
	}
	defer func() { _ = removeStagedFile(temp, fsys) }()
	if recheck != nil {
		if err := recheck(); err != nil {
			return err
		}
	}
	return replaceStagedFile(temp, target, fsys)
}

func checkUnchanged(path string, previous os.FileInfo, ops ...any) error {
	fsys := resolveFS(ops...)
	current, err := fsys.Lstat(path)
	if err != nil {
		return fmt.Errorf("recheck %s: %w", path, err)
	}
	if !sameFileSnapshot(current, previous, fsys) {
		return fmt.Errorf("%s changed while preparing the update", path)
	}
	return nil
}

func sameFileSnapshot(current, previous os.FileInfo, ops ...any) bool {
	fsys := resolveFS(ops...)
	_, isOS := fsys.(osFS)
	return (!isOS || os.SameFile(current, previous)) && current.Mode() == previous.Mode() &&
		current.Size() == previous.Size() && current.ModTime().Equal(previous.ModTime())
}

func stageFile(target string, mode os.FileMode, write func(io.Writer) error, ops ...any) (string, error) {
	fsys := resolveFS(ops...)
	var modTime *time.Time
	for _, op := range ops {
		if opt, ok := op.(withModTime); ok {
			t := opt.mtime
			modTime = &t
		}
	}
	file, err := fsys.CreateTemp(filepath.Dir(target), ".gorcs-*")
	if err != nil {
		return "", err
	}
	temp := file.Name()
	if err := finishFileWrite(fsys, file, mode, write, modTime); err != nil {
		return "", errors.Join(err, removeStagedFile(temp, fsys))
	}
	return temp, nil
}

func finishFileWrite(fsys FileSystem, file StagedWriteFile, mode os.FileMode, write func(io.Writer) error, modTime *time.Time) error {
	err := write(file)
	if err == nil && modTime == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil || modTime == nil {
		return err
	}
	// Apply the revision time after closing the writer and before making the file read-only.
	if err := fsys.Chtimes(file.Name(), time.Time{}, *modTime); err != nil {
		return err
	}
	return fsys.Chmod(file.Name(), mode)
}

func replaceStagedFile(temp, target string, ops ...any) error {
	fsys := resolveFS(ops...)
	err := fsys.Rename(temp, target)
	if err == nil || runtime.GOOS != "windows" || !errors.Is(err, os.ErrPermission) {
		return err
	}

	// Windows refuses replacement of a destination with the read-only
	// attribute set. Keep its original mode if the retry fails.
	info, statErr := fsys.Lstat(target)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0200 != 0 {
		return err
	}
	if writableErr := fsys.Chmod(target, info.Mode().Perm()|0200); writableErr != nil {
		return errors.Join(err, writableErr)
	}
	if err := fsys.Rename(temp, target); err != nil {
		return errors.Join(err, fsys.Chmod(target, info.Mode().Perm()))
	}
	return nil
}

func removeStagedFile(path string, ops ...any) error {
	fsys := resolveFS(ops...)
	err := fsys.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
		if chmodErr := fsys.Chmod(path, 0600); chmodErr != nil {
			return errors.Join(err, chmodErr)
		}
		return fsys.Remove(path)
	}
	return err
}

func editArchiveFile(path string, edit func([]byte) ([]byte, error), ops ...any) error {
	rt := resolveRuntime(ops...)
	fsys := rt.fs()
	target, err := fsys.EvalSymlinks(rt.path(path))
	if err != nil {
		return fmt.Errorf("resolve %s: %w", path, err)
	}
	info, err := fsys.Stat(target)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular archive", path)
	}
	original, err := fsys.ReadFile(target)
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
		return checkUnchangedContents(target, info, original, fsys)
	}, fsys); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
