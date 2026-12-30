package cli

import (
	"fmt"
	"os"

	"github.com/mkronvold/clog/internal/find"
)

func runFind(opts options) int {
	installs := find.Search()
	if opts.json {
		return writeJSON(installs)
	}
	if len(installs) == 0 {
		fmt.Fprintln(os.Stderr, "no Star Citizen installs found")
		return ExitError
	}
	for _, inst := range installs {
		fmt.Printf("%s\t%s\n", inst.Channel, inst.RealPath)
	}
	return ExitOK
}
