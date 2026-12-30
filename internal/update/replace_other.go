//go:build !windows

package update

import "os"

func replaceExecutable(exe, tmp string) error {
	if err := os.Rename(tmp, exe); err != nil {
		return err
	}
	return os.Chmod(exe, 0o755)
}
