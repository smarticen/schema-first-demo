//go:build !unix && !windows

package main

import (
	"errors"
	"os"

	"github.com/gofrs/flock"
)

func writerLock(string, os.FileInfo) (*flock.Flock, error) {
	return nil, errors.ErrUnsupported
}
