package main

import (
	"fmt"
	"os"

	"sclog/internal/cli"
)

func main() {
	args := os.Args[1:]
	gui := len(args) == 0 || (len(args) == 1 && (args[0] == "gui" || args[0] == "--gui"))
	if gui {
		prepareConsole(false)
		if err := runGUI(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	prepareConsole(true)
	os.Exit(cli.Run(args))
}
