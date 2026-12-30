//go:build windows

package update

import (
	"os"
	"os/exec"
	"syscall"
)

// Restart starts the replaced binary with args and exits this process.
func Restart(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
