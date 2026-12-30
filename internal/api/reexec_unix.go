//go:build !windows

package api

import "github.com/mkronvold/clog/internal/update"

func reexec() error {
	return update.Restart(osArgs())
}
