package cli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// FileSystem abstracts filesystem operations needed by internal/cli so tests can
// inject a MapFS-backed mock with failure hooks while production defaults to OS.
type FileSystem interface {
	Open(name string) (fs.File, error)
	OpenFile(name string, flag int, perm os.FileMode) (io.WriteCloser, error)
	ReadFile(name string) ([]byte, error)
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
	EvalSymlinks(path string) (string, error)
	CreateTemp(dir, pattern string) (StagedWriteFile, error)
	Rename(oldpath, newpath string) error
	Remove(name string) error
	Chmod(name string, mode os.FileMode) error
	Chtimes(name string, atime, mtime time.Time) error
	MkdirAll(path string, perm os.FileMode) error
	Link(oldname, newname string) error
	ReadDir(name string) ([]fs.DirEntry, error)
}

// StagedWriteFile represents an opened temporary file for staged writes.
type StagedWriteFile interface {
	io.WriteCloser
	Name() string
	Chmod(mode os.FileMode) error
	Sync() error
}

// osFS is the default production FileSystem backed by package os.
type osFS struct{}

func (osFS) Open(name string) (fs.File, error) {
	return os.Open(name)
}

func (osFS) OpenFile(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(name, flag, perm)
}

func (osFS) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name)
}

func (osFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

func (osFS) Lstat(name string) (fs.FileInfo, error) {
	return os.Lstat(name)
}

func (osFS) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

func (osFS) CreateTemp(dir, pattern string) (StagedWriteFile, error) {
	return os.CreateTemp(dir, pattern)
}

func (osFS) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

func (osFS) Remove(name string) error {
	return os.Remove(name)
}

func (osFS) Chmod(name string, mode os.FileMode) error {
	return os.Chmod(name, mode)
}

func (osFS) Chtimes(name string, atime, mtime time.Time) error {
	return os.Chtimes(name, atime, mtime)
}

func (osFS) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (osFS) Link(oldname, newname string) error {
	return os.Link(oldname, newname)
}

func (osFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return os.ReadDir(name)
}

// WithFS returns an option injecting a custom FileSystem into file operations.
func WithFS(fsys FileSystem) any {
	return fsOption{fs: fsys}
}

type fsOption struct {
	fs FileSystem
}

func resolveFS(ops ...any) FileSystem {
	for _, op := range ops {
		switch v := op.(type) {
		case fsOption:
			if v.fs != nil {
				return v.fs
			}
		case *Runtime:
			if v != nil && v.FS != nil {
				return v.FS
			}
		case FileSystem:
			if v != nil {
				return v
			}
		}
	}
	return osFS{}
}
