//go:build linux

package clipboard

import (
	"bytes"
	"fmt"
	"os/exec"
)

func copyPNG(png []byte) error {
	return pipeCopy(png, "image/png")
}

func copyText(text string) error {
	return pipeCopy([]byte(text), "text/plain;charset=utf-8")
}

func pipeCopy(data []byte, mime string) error {
	if path := look("wl-copy"); path != "" {
		cmd := exec.Command(path, "--type", mime)
		cmd.Stdin = bytes.NewReader(data)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	if path := look("xclip"); path != "" {
		cmd := exec.Command(path, "-selection", "clipboard", "-t", mime)
		cmd.Stdin = bytes.NewReader(data)
		if err := cmd.Run(); err == nil {
			return nil
		} else {
			return err
		}
	}
	return fmt.Errorf("no clipboard helper (wl-copy or xclip)")
}

func look(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}
