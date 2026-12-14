package cli

import (
	"errors"
	"fmt"
	"os"
)

type forcedFileOutput struct {
	rt       *Runtime
	path     string
	target   string
	previous fileContentsSnapshot
}

func prepareForcedFileOutput(path string, ops ...any) (forcedFileOutput, error) {
	rt := resolveRuntime(ops...)
	fsys := rt.fs()
	full := rt.path(path)
	if _, err := fsys.Lstat(full); errors.Is(err, os.ErrNotExist) {
		return forcedFileOutput{rt: rt, path: path}, nil
	} else if err != nil {
		return forcedFileOutput{}, err
	}
	target, before, err := archiveSnapshot(full, fsys)
	if err != nil {
		return forcedFileOutput{}, err
	}
	previous, err := captureFileContents(target, before, fsys)
	if err != nil {
		return forcedFileOutput{}, err
	}
	return forcedFileOutput{rt: rt, path: path, target: target, previous: previous}, nil
}

func (output forcedFileOutput) write(data []byte) error {
	if output.previous.info == nil {
		err := writeFileExclusive(output.path, data, 0644, output.rt)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output appeared while preparing the update: %w", err)
		}
		return err
	}
	fsys := output.rt.fs()
	return stageArchiveReplacement(output.target, output.previous.info.Mode().Perm(), data, output.recheck, fsys)
}

func (output forcedFileOutput) recheck() error {
	fsys := output.rt.fs()
	target, err := fsys.EvalSymlinks(output.rt.path(output.path))
	if err != nil {
		return err
	}
	if target != output.target {
		return fmt.Errorf("output target changed while preparing the update")
	}
	return output.previous.recheck(target, fsys)
}

func prepareConversionOutput(path string, force bool, ops ...any) (func([]byte) error, error) {
	rt := resolveRuntime(ops...)
	if path == "-" {
		return func(data []byte) error {
			_, err := rt.stdout().Write(data)
			return err
		}, nil
	}
	if !force {
		return func(data []byte) error { return writeOutput(path, data, false, rt) }, nil
	}
	output, err := prepareForcedFileOutput(path, rt)
	if err != nil {
		return nil, fmt.Errorf("prepare output %s: %w", path, err)
	}
	return func(data []byte) error {
		if err := output.write(data); err != nil {
			return fmt.Errorf("error writing output to %s: %w", path, err)
		}
		_, _ = fmt.Fprintf(rt.stdout(), "Wrote: %s\n", path)
		return nil
	}, nil
}
