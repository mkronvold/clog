package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/mkronvold/clog/internal/cli"
)

func main() {
	args := os.Args[1:]
	gui := len(args) == 0 || (len(args) == 1 && (args[0] == "gui" || args[0] == "--gui"))
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-v" || args[0] == "--check" || args[0] == "--update" || strings.HasPrefix(args[0], "--autoupdate")) {
		gui = false
	}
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
