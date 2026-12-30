package clipboard

import "fmt"

// CopyPNG places a PNG image on the system clipboard.
func CopyPNG(png []byte) error {
	if len(png) == 0 {
		return fmt.Errorf("empty png")
	}
	return copyPNG(png)
}

// CopyText places UTF-8 text on the system clipboard.
func CopyText(text string) error {
	return copyText(text)
}
