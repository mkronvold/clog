//go:build !windows && !linux

package clipboard

import "fmt"

func copyPNG(png []byte) error {
	return fmt.Errorf("clipboard image copy is not supported on this OS")
}

func copyText(text string) error {
	return fmt.Errorf("clipboard text copy is not supported on this OS")
}
