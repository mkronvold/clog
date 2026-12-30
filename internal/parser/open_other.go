//go:build !windows

package parser

import "os"

// OpenReadOnly opens a log read-only. On Unix this never takes a write lock.
func OpenReadOnly(path string) (*os.File, error) {
	return os.Open(path)
}
