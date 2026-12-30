//go:build nogui

package main

import "fmt"

func runGUI() error {
	return fmt.Errorf("this clog build has no GUI (compiled with -tags nogui); use clog serve or a GUI build")
}
