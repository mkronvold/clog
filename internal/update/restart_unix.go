//go:build !windows

package update

import (
	"os"
	"syscall"
)

// Restart replaces this process with the updated binary.
func Restart(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	argv := append([]string{exe}, args...)
	return syscall.Exec(exe, argv, os.Environ())
}
