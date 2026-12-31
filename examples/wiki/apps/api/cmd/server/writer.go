package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"example.com/wiki/internal/domain"
	"github.com/gofrs/flock"
)

var errWriterActive = errors.New("another Wiki server already owns this database")

// The generated factory has no error return. Unwind only our admission
// failures, preserving bootstrap's own panic handling and deferred cleanup.
type admissionFailure struct{ err error }

type writerAdmission func(release func() error, err error)

// Hold the database lease across registration, serving and worker drain.
func runAsWriter(start func(writerAdmission)) (err error) {
	var release func() error
	defer func() {
		if release != nil {
			err = release()
		}
		if fault := recover(); fault != nil {
			failed, ok := fault.(admissionFailure)
			if !ok {
				panic(fault)
			}
			err = errors.Join(failed.err, err)
		}
	}()
	start(func(closeWriter func() error, failure error) {
		if failure != nil {
			panic(admissionFailure{failure})
		}
		if release != nil {
			panic(admissionFailure{errors.Join(errWriterActive, closeWriter())})
		}
		release = closeWriter
	})
	return nil
}

func acquireDatabaseWriter(store domain.Statements) (func() error, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch store.Dialect() {
	case "sqlite":
		return acquireSQLiteWriter(store.Q(ctx).WriterTarget(ctx))
	case "postgres":
		return acquirePostgresWriter(ctx, store)
	default:
		return nil, fmt.Errorf("unsupported writer dialect %q", store.Dialect())
	}
}

func acquireSQLiteWriter(path string, lookupErr error) (func() error, error) {
	if lookupErr != nil {
		return nil, fmt.Errorf("locate SQLite main database: %w", lookupErr)
	}
	lock, err := acquireWriter(path)
	if err != nil {
		return nil, err
	}
	if lock == nil {
		return func() error { return nil }, nil
	}
	return lock.Close, nil
}

// PostgreSQL advisory locks belong to a session. Keep the connection pinned
// until shutdown and explicitly unlock it before returning it to the pool.
func acquirePostgresWriter(ctx context.Context, store domain.Statements) (func() error, error) {
	session, closeConn, err := store.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = session.WriterTarget(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = errWriterActive
		}
		return nil, errors.Join(err, closeConn())
	}
	return func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		released, err := session.WriterRelease(ctx)
		if err == nil && !released {
			err = errors.New("PostgreSQL writer lock no longer held")
		}
		return errors.Join(err, closeConn())
	}, nil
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
	// Windows resolves file IDs lazily by name. Force the lookup before
	// returning the snapshot so a later rename cannot change its identity.
	if err == nil && runtime.GOOS == "windows" && !os.SameFile(info, info) {
		err = errors.New("cannot determine SQLite writer file identity")
	}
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
