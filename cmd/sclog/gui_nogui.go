//go:build nogui

package main

import "fmt"

func runGUI() error {
	return fmt.Errorf("this sclog build has no GUI (compiled with -tags nogui); use sclog serve or a GUI build")
}
