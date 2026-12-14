package cli

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing/fstest"
	"time"
)

// MemFS is an in-memory writable FileSystem backed by fstest.MapFS with
// optional deterministic failure hooks for staging and replacement tests.
type MemFS struct {
	mu    sync.Mutex
	Files fstest.MapFS

	nextTemp     int
	FailCreate   error
	FailOpenFile error
	FailWrite    error
	FailSync     error
	FailClose    error
	FailRename   error
	FailRemove   error
	FailChmod    error
	BeforeRename func(oldpath, newpath string) error
}

// NewMemFS initializes a MemFS optionally seeded from an existing fstest.MapFS.
func NewMemFS(seed fstest.MapFS) *MemFS {
	files := fstest.MapFS{}
	for k, v := range seed {
		cp := *v
		cp.Data = append([]byte(nil), v.Data...)
		if cp.Mode == 0 {
			cp.Mode = 0o644
		}
		files[k] = &cp
	}
	return &MemFS{Files: files}
}

func normMemPath(p string) string {
	p = filepath.ToSlash(p)
	p = path.Clean(strings.TrimPrefix(p, "/"))
	if p == "." {
		return ""
	}
	return p
}

func (m *MemFS) Open(name string) (fs.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(name)
	if _, ok := m.Files[key]; !ok {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrNotExist}
	}
	return m.Files.Open(key)
}

func (m *MemFS) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(name)
	f, ok := m.Files[key]
	if !ok {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrNotExist}
	}
	if f.Mode.IsDir() {
		return nil, &os.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	return append([]byte(nil), f.Data...), nil
}

func (m *MemFS) OpenFile(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailOpenFile != nil {
		return nil, m.FailOpenFile
	}
	key := normMemPath(name)
	existing, exists := m.Files[key]
	if flag&os.O_CREATE != 0 && flag&os.O_EXCL != 0 && exists {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrExist}
	}
	if flag&os.O_CREATE == 0 && !exists {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrNotExist}
	}
	mode := perm.Perm()
	if exists {
		mode = existing.Mode.Perm()
	} else if mode == 0 {
		mode = 0o644
	}
	if !exists || flag&os.O_TRUNC != 0 {
		m.Files[key] = &fstest.MapFile{Mode: mode, ModTime: time.Now()}
	}
	var initBuf []byte
	if flag&os.O_APPEND != 0 && exists {
		initBuf = append([]byte(nil), existing.Data...)
	}
	return &memWriteFile{
		fs:   m,
		name: key,
		mode: mode,
		buf:  bytes.NewBuffer(initBuf),
	}, nil
}

func (m *MemFS) Stat(name string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(name)
	if key == "" {
		return m.Files.Stat(".")
	}
	info, err := m.Files.Stat(key)
	if err != nil {
		return nil, &os.PathError{Op: "stat", Path: name, Err: os.ErrNotExist}
	}
	return info, nil
}

func (m *MemFS) Lstat(name string) (fs.FileInfo, error) {
	return m.Stat(name)
}

func (m *MemFS) EvalSymlinks(p string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(p)
	if _, err := m.Files.Stat(key); err != nil {
		return "", &os.PathError{Op: "lstat", Path: p, Err: os.ErrNotExist}
	}
	return filepath.Clean(p), nil
}

func (m *MemFS) CreateTemp(dir, pattern string) (StagedWriteFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailCreate != nil {
		return nil, m.FailCreate
	}
	m.nextTemp++
	prefix, suffix, _ := strings.Cut(pattern, "*")
	tmpName := fmt.Sprintf("%s%d%s", prefix, m.nextTemp, suffix)
	full := tmpName
	if dir != "" && dir != "." {
		full = filepath.Join(dir, tmpName)
	}
	key := normMemPath(full)
	m.Files[key] = &fstest.MapFile{Mode: 0o600, ModTime: time.Now()}
	return &memWriteFile{
		fs:     m,
		name:   key,
		raw:    full,
		mode:   0o600,
		buf:    &bytes.Buffer{},
		staged: true,
	}, nil
}

func (m *MemFS) Rename(oldpath, newpath string) error {
	m.mu.Lock()
	if hook := m.BeforeRename; hook != nil {
		m.mu.Unlock()
		if err := hook(oldpath, newpath); err != nil {
			return err
		}
		m.mu.Lock()
	}
	defer m.mu.Unlock()
	if m.FailRename != nil {
		return m.FailRename
	}
	oldKey := normMemPath(oldpath)
	newKey := normMemPath(newpath)
	src, ok := m.Files[oldKey]
	if !ok {
		return &os.PathError{Op: "rename", Path: oldpath, Err: os.ErrNotExist}
	}
	cp := *src
	cp.Data = append([]byte(nil), src.Data...)
	m.Files[newKey] = &cp
	delete(m.Files, oldKey)
	return nil
}

func (m *MemFS) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailRemove != nil {
		return m.FailRemove
	}
	key := normMemPath(name)
	if _, ok := m.Files[key]; !ok {
		return &os.PathError{Op: "remove", Path: name, Err: os.ErrNotExist}
	}
	delete(m.Files, key)
	return nil
}

func (m *MemFS) Chmod(name string, mode os.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailChmod != nil {
		return m.FailChmod
	}
	key := normMemPath(name)
	f, ok := m.Files[key]
	if !ok {
		return &os.PathError{Op: "chmod", Path: name, Err: os.ErrNotExist}
	}
	f.Mode = (f.Mode &^ fs.ModePerm) | mode.Perm()
	return nil
}

func (m *MemFS) Chtimes(name string, _, mtime time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(name)
	f, ok := m.Files[key]
	if !ok {
		return &os.PathError{Op: "chtimes", Path: name, Err: os.ErrNotExist}
	}
	f.ModTime = mtime
	return nil
}

func (m *MemFS) MkdirAll(p string, perm os.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(p)
	if key == "" {
		return nil
	}
	m.Files[key] = &fstest.MapFile{Mode: fs.ModeDir | perm.Perm(), ModTime: time.Now()}
	return nil
}

func (m *MemFS) Link(oldname, newname string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	oldKey := normMemPath(oldname)
	newKey := normMemPath(newname)
	src, ok := m.Files[oldKey]
	if !ok {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: os.ErrNotExist}
	}
	if _, exists := m.Files[newKey]; exists {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: os.ErrExist}
	}
	cp := *src
	cp.Data = append([]byte(nil), src.Data...)
	m.Files[newKey] = &cp
	return nil
}

func (m *MemFS) ReadDir(name string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := normMemPath(name)
	if key == "" {
		key = "."
	}
	return m.Files.ReadDir(key)
}

type memWriteFile struct {
	fs     *MemFS
	name   string
	raw    string
	mode   os.FileMode
	buf    *bytes.Buffer
	closed bool
	staged bool
}

func (f *memWriteFile) Name() string {
	if f.raw != "" {
		return f.raw
	}
	return f.name
}

func (f *memWriteFile) Write(p []byte) (int, error) {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.closed {
		return 0, fs.ErrClosed
	}
	if f.fs.FailWrite != nil {
		return 0, f.fs.FailWrite
	}
	return f.buf.Write(p)
}

func (f *memWriteFile) Chmod(mode os.FileMode) error {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.fs.FailChmod != nil {
		return f.fs.FailChmod
	}
	f.mode = mode.Perm()
	if entry, ok := f.fs.Files[f.name]; ok {
		entry.Mode = f.mode
	}
	return nil
}

func (f *memWriteFile) Sync() error {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.fs.FailSync != nil {
		return f.fs.FailSync
	}
	if entry, ok := f.fs.Files[f.name]; ok {
		entry.Data = append([]byte(nil), f.buf.Bytes()...)
	}
	return nil
}

func (f *memWriteFile) Close() error {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.closed {
		return nil
	}
	f.closed = true
	if f.fs.FailClose != nil {
		return f.fs.FailClose
	}
	f.fs.Files[f.name] = &fstest.MapFile{
		Data:    append([]byte(nil), f.buf.Bytes()...),
		Mode:    f.mode,
		ModTime: time.Now(),
	}
	return nil
}
