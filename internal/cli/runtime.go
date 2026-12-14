package cli

import (
	"io"
	"os"
	"path/filepath"
	"time"
)

// Runtime carries injectable streams, filesystem access, working directory,
// environment variables, and clock for CLI execution. A nil or zero Runtime
// defaults cleanly to process-standard OS implementations.
type Runtime struct {
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	FS          FileSystem
	Dir         string
	Getenv      func(string) string
	Now         func() time.Time
	StdinIsPipe *bool
}

func (r *Runtime) stdin() io.Reader {
	if r != nil && r.Stdin != nil {
		return r.Stdin
	}
	return os.Stdin
}

func (r *Runtime) stdout() io.Writer {
	if r != nil && r.Stdout != nil {
		return r.Stdout
	}
	return os.Stdout
}

func (r *Runtime) stderr() io.Writer {
	if r != nil && r.Stderr != nil {
		return r.Stderr
	}
	return os.Stderr
}

func (r *Runtime) fs() FileSystem {
	if r != nil && r.FS != nil {
		return r.FS
	}
	return osFS{}
}

func (r *Runtime) getenv(key string) string {
	if r != nil && r.Getenv != nil {
		return r.Getenv(key)
	}
	return os.Getenv(key)
}

func (r *Runtime) now() time.Time {
	if r != nil && r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runtime) path(p string) string {
	if r == nil || r.Dir == "" || p == "" || p == "-" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.Dir, p)
}
