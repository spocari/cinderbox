//go:build !js

package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Dir keeps files in a folder.
type Dir string

func (d Dir) Read(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(string(d), name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// Write replaces a file whole, so that a crash leaves the old or the new.
func (d Dir) Write(name string, b []byte) error {
	if err := os.MkdirAll(string(d), 0o755); err != nil {
		return err
	}
	p := filepath.Join(string(d), name)
	if err := os.WriteFile(p+".new", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}
