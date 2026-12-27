// Package atomicfile replaces app-owned files without exposing partial writes.
package atomicfile

import (
	"os"
	"path/filepath"
)

// Write creates a private file next to path and renames it after a successful
// write and close. The caller creates the directory and decides how to handle
// errors (a missing cache entry is recoverable, lost settings are not).
func Write(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
