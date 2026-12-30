package main

import (
	"errors"
	"os"
	"syscall"

	"github.com/gofrs/flock"
)

func writerLock(path string, _ os.FileInfo) (*flock.Flock, error) {
	// LockFileEx would also block SQLite itself from reading byte zero.
	// Resolve all aliases to one companion file and reject hard links.
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return nil, err
	}
	if info.NumberOfLinks != 1 {
		return nil, errors.New("SQLite writer requires a single database link")
	}
	return flock.New(path + ".wiki.lock"), nil
}
