package main

import (
	"errors"
	"os"
)

// cliFS is the slice of filesystem operations used by `init` and
// `doctor --fix`. Keeping it narrow lets tests stub the user config directory
// instead of writing to the real one.
type cliFS interface {
	Exists(path string) (bool, error)
	MkdirAll(path string) error
	CreateExclusive(path string, data []byte) error
}

type osFS struct{}

func (osFS) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

func (osFS) MkdirAll(path string) error {
	return os.MkdirAll(path, 0o755)
}

func (osFS) CreateExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
