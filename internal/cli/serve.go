package cli

import (
	"fmt"
	"os"

	"github.com/mkronvold/clog/internal/api"
	"github.com/mkronvold/clog/internal/app"
)

func cmdServe(a *app.App, opts options) int {
	listen := a.Cfg.Listen
	if opts.listen != "" {
		listen = opts.listen
	}
	if listen == "" {
		listen = "127.0.0.1:8787"
	}
	a.StartLive()
	a.StartUpdateWatch(api.RequestRestart)
	fmt.Fprintf(os.Stderr, "clog serve listening on http://%s (read-only JSON API + web UI)\n", listen)
	if err := api.ListenAndServe(listen, a); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	return ExitOK
}
