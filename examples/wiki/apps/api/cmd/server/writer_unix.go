//go:build unix

package main

import (
	"errors"
	"os"
	"runtime"
	"syscall"

	"github.com/gofrs/flock"
)

func writerLock(path string, info os.FileInfo) (*flock.Flock, error) {
	if runtime.GOOS == "linux" {
		// Local Linux flock is independent of SQLite's POSIX record locks.
		// Lock the existing inode itself, including aliases and hard links.
		return flock.New(path, flock.SetFlag(os.O_RDONLY)), nil
	}
	// On systems where flock can interact with fcntl, keep the lock off
	// the database. Distinct hard-link names cannot share this side file.
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return nil, errors.New("SQLite writer requires a single database link")
	}
	return flock.New(path + ".wiki.lock"), nil
}
