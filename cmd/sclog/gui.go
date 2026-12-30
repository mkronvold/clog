//go:build !nogui

package main

import "sclog/internal/gui"

func runGUI() error {
	return gui.Run()
}
