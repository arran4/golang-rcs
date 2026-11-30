package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
)

type stagedNormalization struct {
	archive     *normalizationArchive
	replacement string
	backup      string
	after       os.FileInfo
	keepBackup  bool
}

func writeNormalizedArchives(archives []*normalizationArchive) error {
	staged := make([]stagedNormalization, 0, len(archives))
	defer func() {
		for _, entry := range staged {
			_ = removeStagedFile(entry.replacement)
			if !entry.keepBackup {
				_ = removeStagedFile(entry.backup)
			}
		}
	}()
	for _, archive := range archives {
		staged = append(staged, stagedNormalization{archive: archive})
		if err := staged[len(staged)-1].prepare(); err != nil {
			return fmt.Errorf("stage %s: %w", archive.path, err)
		}
	}
	if err := commitNormalizedArchives(staged); err != nil {
		return err
	}
	for _, archive := range archives {
		fmt.Printf("Wrote: %s\n", archive.path)
	}
	return nil
}

func (entry *stagedNormalization) prepare() error {
	archive := entry.archive
	mode := archive.before.Mode().Perm()
	replacement, err := stageFile(archive.path, mode, func(w io.Writer) error {
		_, err := io.WriteString(w, archive.file.String())
		return err
	})
	if err != nil {
		return err
	}
	entry.replacement = replacement
	// A handle-based Stat retains the file identity on Windows after rename.
	f, err := os.Open(replacement)
	if err != nil {
		return err
	}
	entry.after, err = f.Stat()
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}

	backup, err := stageFile(archive.path, 0600, func(w io.Writer) error {
		f, err := os.Open(archive.path)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		return fmt.Errorf("stage original: %w", err)
	}
	entry.backup = backup
	modified := archive.before.ModTime()
	if err := os.Chtimes(backup, modified, modified); err != nil {
		return err
	}
	return os.Chmod(backup, mode)
}

func commitNormalizedArchives(staged []stagedNormalization) error {
	// Validate the entire input batch before publishing any of its results.
	for _, entry := range staged {
		if err := checkNormalizationSnapshot(entry.archive.path, entry.archive.before); err != nil {
			return err
		}
	}
	for i, entry := range staged {
		target := entry.archive.path
		err := checkNormalizationSnapshot(target, entry.archive.before)
		if err == nil {
			err = replaceStagedFile(entry.replacement, target)
		}
		if err != nil {
			return errors.Join(fmt.Errorf("replace %s: %w", target, err), restoreNormalizedArchives(staged[:i]))
		}
	}
	return nil
}

func restoreNormalizedArchives(staged []stagedNormalization) error {
	var failed []error
	for i := len(staged) - 1; i >= 0; i-- {
		entry := &staged[i]
		target := entry.archive.path
		err := checkNormalizationSnapshot(target, entry.after)
		if err == nil {
			err = replaceStagedFile(entry.backup, target)
		}
		if err != nil {
			entry.keepBackup = true
			failed = append(failed, fmt.Errorf("could not restore %s from %s: %w", target, entry.backup, err))
		}
	}
	return errors.Join(failed...)
}

func checkNormalizationSnapshot(path string, before os.FileInfo) error {
	now, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("recheck %s: %w", path, err)
	}
	if !os.SameFile(before, now) || before.Mode() != now.Mode() || before.Size() != now.Size() ||
		!before.ModTime().Equal(now.ModTime()) {
		return fmt.Errorf("%s changed while preparing normalization", path)
	}
	return nil
}
