package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/gofrs/flock"
)

var errWriterActive = errors.New("another Wiki server already owns this SQLite database")

// The generated factory has no error return. Unwind only our admission
// failures, preserving bootstrap's own panic handling and deferred cleanup.
type admissionFailure struct{ err error }

// Hold the descriptor across registration, serving, worker drain and database
// close. A process crash releases the kernel lock without a stale PID file.
func runAsWriter(start func(admit func(string, error))) (err error) {
	var held *flock.Flock
	defer func() {
		if held != nil {
			err = held.Close()
		}
		if fault := recover(); fault != nil {
			failed, ok := fault.(admissionFailure)
			if !ok {
				panic(fault)
			}
			err = errors.Join(failed.err, err)
		}
	}()
	start(func(path string, lookupErr error) {
		if lookupErr != nil {
			panic(admissionFailure{fmt.Errorf("locate SQLite main database: %w", lookupErr)})
		}
		if held != nil {
			panic(admissionFailure{errWriterActive})
		}
		var failure error
		held, failure = acquireWriter(path)
		if failure != nil {
			panic(admissionFailure{failure})
		}
	})
	return nil
}

func acquireWriter(filename string) (*flock.Flock, error) {
	// PRAGMA database_list returns an empty main filename for an in-memory
	// or anonymous temporary SQLite database, private to this process.
	if filename == "" {
		return nil, nil
	}
	path, original, err := writerDatabase(filename)
	if err != nil {
		return nil, err
	}
	if !original.Mode().IsRegular() {
		return nil, errors.New("expected a regular SQLite database file")
	}
	lock, err := writerLock(path, original)
	if err != nil {
		return nil, err
	}
	ok, err := lock.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errWriterActive
	}
	if err := verifyWriter(filename, original, lock); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

// Resolve the SQLite alias afresh for each check. The lock name itself
// must never be resolved through a replacement symlink.
func writerDatabase(filename string) (string, os.FileInfo, error) {
	path, err := filepath.EvalSymlinks(filename)
	if err != nil {
		return "", nil, err
	}
	info, err := writerFileInfo(path)
	return path, info, err
}

// Anchor the final name in its parent directory without opening a second
// database descriptor. Closing such a descriptor can drop SQLite record locks.
func writerFileInfo(path string) (os.FileInfo, error) {
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	info, err := parent.Lstat(filepath.Base(path))
	return info, errors.Join(err, parent.Close())
}

// Refuse path changes during admission. As with SQLite journals, the
// database and its companion files must stay in place for the whole run.
// Use local storage with reliable OS locks. Never unlink a lock on release.
func verifyWriter(filename string, original os.FileInfo, lock *flock.Flock) error {
	_, current, err := writerDatabase(filename)
	if err != nil {
		return err
	}
	opened, err := lock.Stat()
	if err != nil {
		return err
	}
	named, err := writerFileInfo(lock.Path())
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" && !os.SameFile(original, opened) {
		return errors.New("writer lock does not cover the SQLite database")
	}
	if !os.SameFile(original, current) || !opened.Mode().IsRegular() || !os.SameFile(opened, named) {
		return errors.New("SQLite database or writer lock changed during admission")
	}
	return nil
}
