//go:build !nogui

package main

import "github.com/mkronvold/clog/internal/gui"

func runGUI() error {
	return gui.Run()
}
