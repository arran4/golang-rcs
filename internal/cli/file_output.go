package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type forcedFileOutput struct {
	path     string
	target   string
	previous fileContentsSnapshot
}

func prepareForcedFileOutput(path string) (forcedFileOutput, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return forcedFileOutput{path: path}, nil
	} else if err != nil {
		return forcedFileOutput{}, err
	}
	target, before, err := archiveSnapshot(path)
	if err != nil {
		return forcedFileOutput{}, err
	}
	previous, err := captureFileContents(target, before)
	if err != nil {
		return forcedFileOutput{}, err
	}
	return forcedFileOutput{path: path, target: target, previous: previous}, nil
}

func (output forcedFileOutput) write(data []byte) error {
	if output.previous.info == nil {
		err := writeFileExclusive(output.path, data, 0644)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output appeared while preparing the update: %w", err)
		}
		return err
	}
	return stageArchiveReplacement(output.target, output.previous.info.Mode().Perm(), data, output.recheck)
}

func (output forcedFileOutput) recheck() error {
	target, err := filepath.EvalSymlinks(output.path)
	if err != nil {
		return err
	}
	if target != output.target {
		return fmt.Errorf("output target changed while preparing the update")
	}
	return output.previous.recheck(target)
}

func prepareConversionOutput(path string, stdout io.Writer, force bool) (func([]byte) error, error) {
	if path == "-" {
		return func(data []byte) error {
			_, err := stdout.Write(data)
			return err
		}, nil
	}
	if !force {
		return func(data []byte) error { return writeOutput(path, data, false) }, nil
	}
	output, err := prepareForcedFileOutput(path)
	if err != nil {
		return nil, fmt.Errorf("prepare output %s: %w", path, err)
	}
	return func(data []byte) error {
		if err := output.write(data); err != nil {
			return fmt.Errorf("error writing output to %s: %w", path, err)
		}
		fmt.Printf("Wrote: %s\n", path)
		return nil
	}, nil
}
