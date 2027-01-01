package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mkronvold/clog/internal/app"
	"github.com/mkronvold/clog/internal/config"
	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/query"
	"github.com/mkronvold/clog/internal/split"
	"github.com/mkronvold/clog/internal/update"
	"github.com/mkronvold/clog/internal/version"
)

const (
	ExitOK              = 0
	ExitError           = 1
	ExitUsage           = 2
	ExitUpdateAvailable = 10
)

type options struct {
	json       bool
	gameDir    string
	since      string
	day        string
	status     string
	channel    string
	listen     string
	session    string
	by         string
	check      bool
	doUpdate   bool
	autoupdate string
	showVer    bool
	csv        bool
	all        bool
	sort       string
	desc       bool
	profit     string
	purchases  string
	sales      string
	unrecorded string
	op         string
	ways       string
	fee        bool
	trade      string
	group      string
	mission    string
	kind       string
	amount     string
}

func Run(args []string) int {
	opts, rest, err := parseGlobal(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		printUsage(os.Stderr)
		return ExitUsage
	}
	if opts.showVer {
		fmt.Println("clog " + version.Version)
		return ExitOK
	}
	if opts.check {
		return cmdCheck(opts)
	}
	if opts.doUpdate {
		return cmdUpdate()
	}
	if opts.autoupdate != "" {
		return cmdAutoUpdate(opts.autoupdate)
	}
	if len(rest) == 0 {
		printUsage(os.Stderr)
		return ExitUsage
	}
	cmd := rest[0]
	rest = rest[1:]
	opts, rest, err = parseCmd(opts, rest)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitUsage
	}

	switch cmd {
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return ExitOK
	case "version", "--version", "-v":
		fmt.Println("clog " + version.Version)
		return ExitOK
	}

	a, err := app.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	defer a.Close()
	if opts.gameDir != "" {
		a.Cfg.GameDir = opts.gameDir
	}
	if opts.channel != "" {
		a.Cfg.Channel = opts.channel
	}

	switch cmd {
	case "history":
		return cmdHistory(a, opts)
	case "sessions":
		return cmdSessions(a, opts)
	case "trades":
		return cmdTrades(a, opts, rest)
	case "split":
		return cmdSplit(a, opts)
	case "missions":
		return cmdMissions(a, opts, rest)
	case "servers":
		return cmdServers(a, opts)
	case "status":
		return cmdStatus(a, opts)
	case "watch":
		return cmdWatch(a, opts)
	case "import":
		path := ""
		if len(rest) > 0 {
			path = rest[0]
		}
		return cmdImport(a, path)
	case "serve":
		return cmdServe(a, opts)
	case "find":
		return cmdFind(opts)
	case "config":
		return cmdConfig(rest)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		printUsage(os.Stderr)
		return ExitUsage
	}
}

func parseGlobal(args []string) (options, []string, error) {
	var opts options
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			opts.json = true
		case a == "--game-dir" && i+1 < len(args):
			i++
			opts.gameDir = args[i]
		case strings.HasPrefix(a, "--game-dir="):
			opts.gameDir = strings.TrimPrefix(a, "--game-dir=")
		case a == "--help" || a == "-h":
			rest = append(rest, "help")
		case a == "--version" || a == "-v":
			opts.showVer = true
		case a == "--check":
			opts.check = true
		case a == "--update":
			opts.doUpdate = true
		case a == "--autoupdate" && i+1 < len(args):
			i++
			opts.autoupdate = args[i]
		case strings.HasPrefix(a, "--autoupdate="):
			opts.autoupdate = strings.TrimPrefix(a, "--autoupdate=")
		default:
			rest = append(rest, args[i:]...)
			return opts, rest, nil
		}
	}
	return opts, rest, nil
}

func parseCmd(opts options, args []string) (options, []string, error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		need := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--json":
			opts.json = true
		case a == "--since":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.since = v
		case strings.HasPrefix(a, "--since="):
			opts.since = strings.TrimPrefix(a, "--since=")
		case a == "--day":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.day = v
		case strings.HasPrefix(a, "--day="):
			opts.day = strings.TrimPrefix(a, "--day=")
		case a == "--status":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.status = v
		case strings.HasPrefix(a, "--status="):
			opts.status = strings.TrimPrefix(a, "--status=")
		case a == "--channel":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.channel = v
		case strings.HasPrefix(a, "--channel="):
			opts.channel = strings.TrimPrefix(a, "--channel=")
		case a == "--listen":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.listen = v
		case strings.HasPrefix(a, "--listen="):
			opts.listen = strings.TrimPrefix(a, "--listen=")
		case a == "--session":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.session = v
		case strings.HasPrefix(a, "--session="):
			opts.session = strings.TrimPrefix(a, "--session=")
		case a == "--all":
			opts.all = true
		case a == "--csv":
			opts.csv = true
		case a == "--fee":
			opts.fee = true
		case a == "--profit" || a == "--purchases" || a == "--sales" || a == "--unrecorded" || a == "--op" || a == "--ways" || a == "--trade":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			switch a {
			case "--profit":
				opts.profit = v
			case "--purchases":
				opts.purchases = v
			case "--sales":
				opts.sales = v
			case "--unrecorded":
				opts.unrecorded = v
			case "--op":
				opts.op = v
			case "--ways":
				opts.ways = v
			case "--trade":
				opts.trade = v
			}
		case a == "--desc":
			opts.desc = true
		case a == "--sort":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.sort = v
		case strings.HasPrefix(a, "--sort="):
			opts.sort = strings.TrimPrefix(a, "--sort=")
		case a == "--amount":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.amount = v
		case strings.HasPrefix(a, "--amount="):
			opts.amount = strings.TrimPrefix(a, "--amount=")
		case a == "--mission":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.mission = v
		case strings.HasPrefix(a, "--mission="):
			opts.mission = strings.TrimPrefix(a, "--mission=")
		case a == "--kind":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.kind = v
		case strings.HasPrefix(a, "--kind="):
			opts.kind = strings.TrimPrefix(a, "--kind=")
		case a == "--group":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.group = v
		case strings.HasPrefix(a, "--group="):
			opts.group = strings.TrimPrefix(a, "--group=")
		case a == "--by":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.by = v
		case strings.HasPrefix(a, "--by="):
			opts.by = strings.TrimPrefix(a, "--by=")
		case a == "--game-dir":
			v, err := need()
			if err != nil {
				return opts, nil, err
			}
			opts.gameDir = v
		case strings.HasPrefix(a, "--"):
			return opts, nil, fmt.Errorf("unknown flag %s", a)
		default:
			rest = append(rest, a)
		}
	}
	return opts, rest, nil
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `clog — unofficial Star Citizen log parser and session tracker (read-only)

Usage:
  clog                         Open the native desktop window
  clog gui                     Open the native desktop window
  clog sessions [--since 7d] [--day YYYY-MM-DD] [--json]
  clog history [--day YYYY-MM-DD] [--session ID] [--json] [--all]
  clog trades [--day YYYY-MM-DD] [--session ID] [--by session|trade] [--group EXPR] [--json] [--csv]
  clog trades add-contract --mission ID --kind cost|payout
  clog trades remove-contract --mission ID --kind cost|payout
  clog split --profit N [--unrecorded N] [--op 10%|N] [--ways N] [--fee] [--json]
  clog split --session ID [--unrecorded N] [--op 10%|N] [--ways N] [--fee] [--json]
  clog split --trade N [--unrecorded N] [--op 10%|N] [--ways N] [--fee] [--json]
  clog missions [--status completed|abandoned|failed|accepted|deactivated|withdrawn] [--sort cost|payout|net] [--desc] [--json]
  clog missions set-cost --mission ID --amount N
  clog missions clear-cost --mission ID
  clog servers [--json] [--sort shard|name|region|joins|time|last|fps|frame|overruns|source|build|version] [--desc]
  clog status [--json]
  clog watch [--json]
  clog import [dir]
  clog serve [--listen 127.0.0.1:8787]
  clog find [--json]
  clog config [get ui_scale|set ui_scale N]
  clog version
  clog --version
  clog --check
  clog --update
  clog --autoupdate=true|false

Global flags:
  --game-dir PATH   Override the configured game channel folder
  --json            Machine-readable output
  --help            Show this help
  --version, -v     Print the build version
  --check           Report whether a newer GitHub Release exists
  --update          Download, verify SHA256, and replace this binary
  --autoupdate=BOOL Persist the auto-update setting (default false)

Exit codes: 0 success, 1 error, 2 usage, 10 update available (--check)
`)
}

func cmdCheck(opts options) int {
	res, err := update.Check()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	if opts.json {
		_ = json.NewEncoder(os.Stdout).Encode(res)
	} else if res.NoRelease {
		fmt.Printf("no releases published yet (current: %s)\n", res.Current)
	} else if res.Available {
		fmt.Printf("update available: %s -> %s\n", res.Current, res.Latest)
	} else {
		fmt.Printf("up to date: %s\n", res.Current)
	}
	if res.Available {
		return ExitUpdateAvailable
	}
	return ExitOK
}

func cmdUpdate() int {
	if err := update.Apply(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	fmt.Println("updated")
	if err := update.Restart(restartArgs(os.Args[1:])); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	return ExitOK
}

func restartArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--update" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func cmdAutoUpdate(v string) int {
	on := v == "true" || v == "1" || v == "yes"
	if v != "true" && v != "false" && v != "1" && v != "0" && v != "yes" && v != "no" {
		fmt.Fprintln(os.Stderr, "--autoupdate requires true or false")
		return ExitUsage
	}
	_, err := config.Update(func(cfg *config.Config) {
		cfg.AutoUpdate = on
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	fmt.Printf("autoupdate=%v\n", on)
	return ExitOK
}

func cmdSessions(a *app.App, opts options) int {
	list, err := a.Sessions(opts.since, opts.day, opts.channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	if opts.json {
		return writeJSON(list)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "START\tDURATION\tVERSION\tENDED\tSHARDS\tTRADES\tMISSIONS\tID")
	for _, s := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%d\t%d\t%s\n",
			parser.FormatDisplay(s.StartedAt, a.Cfg.Hour12(), a.Cfg.SecondsVisible()), parser.FormatDuration(s.DurationSec), parser.DisplayVersion(&s), s.Ended,
			len(s.Shards), len(s.Trades), len(s.Missions), s.ID)
	}
	w.Flush()
	return ExitOK
}

func cmdTrades(a *app.App, opts options, rest []string) int {
	if len(rest) > 0 && (rest[0] == "add-contract" || rest[0] == "remove-contract") {
		if opts.mission == "" || (opts.kind != "cost" && opts.kind != "payout") {
			fmt.Fprintln(os.Stderr, "usage: clog trades add-contract|remove-contract --mission ID --kind cost|payout")
			return ExitUsage
		}
		var err error
		if rest[0] == "add-contract" {
			err = a.Store.AddContractPnL(opts.mission, opts.kind)
		} else {
			err = a.Store.RemoveContractPnL(opts.mission, opts.kind)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitError
		}
		return ExitOK
	}
	list, err := a.Sessions(opts.since, opts.day, opts.channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	if opts.session != "" {
		filtered := list[:0]
		for _, s := range list {
			if s.ID == opts.session {
				filtered = append(filtered, s)
			}
		}
		list = filtered
	}
	by := query.NormalizeBy(opts.by)
	rows := query.Trades(list)
	pnlDay := query.PnLByDay(list)
	pnlSess := query.PnLBySession(list)
	runs := query.TradeRuns(list)
	if opts.group != "" {
		if _, err := query.ParseGroupExpr(opts.group); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitUsage
		}
		views, err := query.SessionGroupViews(pnlSess, opts.group)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitUsage
		}
		if opts.csv {
			text, err := query.GroupCSV(views)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return ExitError
			}
			fmt.Print(text)
			return ExitOK
		}
		if opts.json {
			return writeJSON(map[string]any{
				"group":    opts.group,
				"sessions": views,
			})
		}
		for _, view := range views {
			g := view.Group
			fmt.Printf("%s  %s  matches %d  cost %d  sale %d  profit %d  margin %.1f%%  %.0f aUEC/h\n",
				view.Day, view.SessionID, g.MatchCount, g.Cost, g.Sale, g.Profit, g.Margin*100, g.AUECPerHour)
		}
		return ExitOK
	}
	if opts.csv {
		text, err := query.TradesCSV(list, by)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitError
		}
		fmt.Print(text)
		return ExitOK
	}
	if opts.json {
		return writeJSON(map[string]any{
			"by":             by,
			"trades":         rows,
			"pnl_by_day":     pnlDay,
			"pnl_by_session": pnlSess,
			"pnl_runs":       runs,
			"view":           query.PnLView(list, by),
		})
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "TIME\tSIDE\tCOMMODITY\tSCU\tAUEC\tLOCATION\tDAY")
	for _, t := range rows {
		name := t.Commodity
		if t.Virtual {
			name = "CONTRACT " + t.Location
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%.2f\t%d\t%s\t%s\n",
			parser.FormatDisplay(t.At, a.Cfg.Hour12(), a.Cfg.SecondsVisible()), t.Side, name, t.SCU, t.AUEC, t.Location, t.Day)
	}
	w.Flush()
	fmt.Println()
	if by == "trade" {
		fmt.Println("P&L by trade run")
		for _, r := range runs {
			fmt.Printf("  %s → %s  %s  cost %d  sale %d  profit %d  margin %.1f%%  %.0f aUEC/h\n",
				cliStamp(a, r.StartedAt), cliStamp(a, r.EndedAt), parser.FormatDuration(r.DurationSec), r.Cost, r.Sale, r.Profit, r.Margin*100, r.AUECPerHour)
			for _, c := range r.Commodities {
				fmt.Printf("    %s  buy %.0f SCU / %d  sell %.0f SCU / %d  profit %d  %.0f /SCU  %.0f aUEC/h\n",
					c.Commodity, c.BuySCU, c.Cost, c.SellSCU, c.Sale, c.Profit, c.ProfitPerSCU, c.AUECPerHour)
			}
		}
		return ExitOK
	}
	fmt.Println("P&L by session")
	for _, g := range pnlSess {
		fmt.Printf("  %s  %s  cost %d  sale %d  profit %d  margin %.1f%%  %.0f aUEC/h\n",
			g.Day, parser.FormatDuration(g.DurationSec), g.Cost, g.Sale, g.Profit, g.Margin*100, g.AUECPerHour)
	}
	fmt.Println()
	fmt.Println("P&L by day")
	for _, g := range pnlDay {
		fmt.Printf("  %s  cost %d  sale %d  profit %d  %.0f aUEC/h\n", g.Day, g.Cost, g.Sale, g.Profit, g.AUECPerHour)
	}
	return ExitOK
}

func cmdSplit(a *app.App, opts options) int {
	purchases, sales, err := splitInputs(a, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	unrecorded, err := parseAmount(opts.unrecorded)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitUsage
	}
	ways := 1
	if opts.ways != "" {
		n, err := strconv.Atoi(opts.ways)
		if err != nil || n < 1 {
			fmt.Fprintln(os.Stderr, "--ways must be an integer >= 1")
			return ExitUsage
		}
		ways = n
	}
	res, err := split.Compute(split.Input{
		Purchases: purchases, Sales: sales, Unrecorded: unrecorded,
		Op: opts.op, Ways: ways, Fee: opts.fee,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitUsage
	}
	if opts.json {
		return writeJSON(res)
	}
	fmt.Printf("purchases: %d\n", res.AdjustedCost)
	fmt.Printf("profit: %d\n", res.Profit)
	fmt.Printf("operational: %d\n", res.OpAmount)
	fmt.Printf("net: %d\n", res.Net)
	if res.FeeEnabled {
		fmt.Printf("fee_per_transfer: %d\n", res.FeePerXfer)
		fmt.Printf("total_fee: %d\n", res.TotalFee)
	}
	fmt.Printf("per_share: %d\n", res.PerShare)
	if res.Note != "" {
		fmt.Println(res.Note)
	}
	return ExitOK
}

func splitInputs(a *app.App, opts options) (int64, int64, error) {
	if opts.session != "" || opts.trade != "" {
		list, err := a.Sessions(opts.since, opts.day, opts.channel)
		if err != nil {
			return 0, 0, err
		}
		if opts.session != "" {
			for _, g := range query.PnLBySession(list) {
				if g.SessionID == opts.session {
					return g.Cost, g.Sale, nil
				}
			}
			return 0, 0, fmt.Errorf("session %s not found", opts.session)
		}
		n, err := strconv.Atoi(opts.trade)
		runs := query.TradeRuns(list)
		if err != nil || n < 1 || n > len(runs) {
			return 0, 0, fmt.Errorf("--trade must be a 1-based trade run index")
		}
		return runs[n-1].Cost, runs[n-1].Sale, nil
	}
	if opts.purchases != "" || opts.sales != "" {
		p, err := parseAmount(opts.purchases)
		if err != nil {
			return 0, 0, err
		}
		s, err := parseAmount(opts.sales)
		if err != nil {
			return 0, 0, err
		}
		return p, s, nil
	}
	if opts.profit == "" {
		return 0, 0, fmt.Errorf("split needs --profit, --purchases and --sales, --session, or --trade")
	}
	profit, err := parseAmount(opts.profit)
	if err != nil {
		return 0, 0, err
	}
	return 0, profit, nil
}

func parseAmount(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return split.ParseAmount(raw)
}

func cmdMissions(a *app.App, opts options, rest []string) int {
	if len(rest) > 0 && (rest[0] == "set-cost" || rest[0] == "clear-cost") {
		if opts.mission == "" {
			fmt.Fprintln(os.Stderr, "usage: clog missions set-cost --mission ID --amount N")
			return ExitUsage
		}
		if rest[0] == "clear-cost" {
			if err := a.Store.ClearManualCost(opts.mission); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return ExitError
			}
			return ExitOK
		}
		if opts.amount == "" {
			fmt.Fprintln(os.Stderr, "usage: clog missions set-cost --mission ID --amount N")
			return ExitUsage
		}
		amount, err := parseAmount(opts.amount)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitUsage
		}
		if err := a.Store.SetManualCost(opts.mission, amount); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitError
		}
		return ExitOK
	}
	list, err := a.Sessions(opts.since, opts.day, opts.channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	rows := query.Missions(list, opts.status)
	if hidden, err := a.Store.HiddenIDs(); err == nil {
		query.MarkMissionHidden(rows, hidden)
	}
	if !opts.all {
		kept := rows[:0]
		for _, row := range rows {
			if !row.Hidden {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if opts.sort != "" {
		query.SortMissions(rows, opts.sort, opts.desc)
	}
	if opts.json {
		return writeJSON(rows)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ACCEPTED\tSTATUS\tCOST\tPAYOUT\tNET\tTITLE")
	for _, m := range rows {
		stamp := parser.FormatDisplay(m.AcceptedAt, a.Cfg.Hour12(), a.Cfg.SecondsVisible())
		if stamp == "" {
			stamp = m.LocalAt
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", stamp, m.Status, fmtMissionAmt(m.ContractCostAUEC, m.CostSource), fmtMissionAmt(m.PayoutAUEC, m.PayoutSource), fmtMissionAmt(m.NetAUEC, ""), m.Title)
	}
	w.Flush()
	return ExitOK
}

func cmdHistory(a *app.App, opts options) int {
	list, err := a.Sessions(opts.since, opts.day, opts.channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	if opts.session != "" {
		filtered := list[:0]
		for _, s := range list {
			if s.ID == opts.session {
				filtered = append(filtered, s)
			}
		}
		list = filtered
	}
	hidden, err := a.Store.HiddenIDs()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	rows := query.History(list, hidden, opts.all)
	if opts.json {
		return writeJSON(rows)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "TIME\tKIND\tDETAIL\tQTY\tAUEC")
	for _, ev := range rows {
		stamp := ev.At
		if t, err := time.Parse(time.RFC3339Nano, ev.At); err == nil {
			stamp = parser.FormatDisplay(t, a.Cfg.Hour12(), a.Cfg.SecondsVisible())
		} else if t, err := time.Parse(time.RFC3339, ev.At); err == nil {
			stamp = parser.FormatDisplay(t, a.Cfg.Hour12(), a.Cfg.SecondsVisible())
		}
		qty := ""
		if ev.Kind == "trade" {
			qty = fmt.Sprintf("%.2f", ev.Qty)
		}
		auec := ""
		if ev.Kind == "trade" {
			auec = fmt.Sprintf("%d", ev.AUEC)
		}
		detail := ev.Text
		if ev.Side != "" {
			detail = ev.Side + " " + ev.Text
		}
		if ev.Hidden {
			detail += " (hidden)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", stamp, ev.Kind, detail, qty, auec)
	}
	w.Flush()
	return ExitOK
}

func cmdServers(a *app.App, opts options) int {
	list, err := a.Sessions(opts.since, opts.day, opts.channel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	servers := query.Servers(list)
	regions := query.Regions(list)
	col, desc := a.Cfg.ServersSort, a.Cfg.ServersSortDesc
	if opts.sort != "" {
		col = opts.sort
		desc = opts.desc
	} else if opts.desc {
		desc = true
	}
	if col == "" {
		col = "last"
		desc = true
	}
	query.SortServers(servers, col, desc)
	if opts.json {
		return writeJSON(map[string]any{"servers": servers, "regions": regions})
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "SHARD\tBUILD\tVERSION\tNAME\tREGION\tJOINS\tTIME\tSERVER FPS\tSOURCE")
	for _, s := range servers {
		name := "no api"
		if s.ShardName != nil && *s.ShardName != "" {
			name = *s.ShardName
		}
		ver := s.Version
		if ver == "" {
			ver = "—"
		}
		build := s.Build
		if build == "" {
			build = "—"
		}
		label := s.ShardDisplay
		if label == "" {
			label = s.Shard
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n", label, build, ver, name, s.RegionShort, s.Joins, parser.FormatDuration(s.TotalSec), fmtFPS(s.ServerFPS), fpsSource(s.ServerFPS))
	}
	w.Flush()
	fmt.Println()
	fmt.Println("Regions")
	for _, r := range regions {
		fmt.Printf("  %s  joins %d  %s  server fps %s (%s)\n", r.RegionShort, r.Joins, parser.FormatDuration(r.TotalSec), fmtFPS(r.ServerFPS), fpsSource(r.ServerFPS))
	}
	return ExitOK
}

func fpsSource(s parser.FPSStats) string {
	if s.Samples == 0 || s.Source != "telemetry" {
		return "no api"
	}
	return s.Source
}

func fmtMissionAmt(n *int64, source string) string {
	if n == nil {
		if source == "ambiguous" {
			return "ambiguous"
		}
		return "—"
	}
	if source != "" && source != "api" && source != "log" {
		return fmt.Sprintf("%d (%s)", *n, source)
	}
	if source != "" {
		return fmt.Sprintf("%d (%s)", *n, source)
	}
	return fmt.Sprintf("%d", *n)
}

func fmtFPS(s parser.FPSStats) string {
	if s.Samples == 0 || s.Source != "telemetry" {
		return "—"
	}
	out := fmt.Sprintf("%.1f avg / %.1f min (%d)", s.Avg, s.Min, s.Samples)
	if s.FrameSamples > 0 {
		out += fmt.Sprintf(", worst %.0f ms, %d overruns", s.WorstFrameMS, s.Overruns)
	}
	return out
}

func cmdStatus(a *app.App, opts options) int {
	a.StartLive()
	a.WaitTelemetry(1500 * time.Millisecond)
	st := a.Status()
	if opts.json {
		up := a.CheckUpdatesDebounced()
		st.UpdateAvailable = up.Available
		st.LatestVersion = up.Latest
		return writeJSON(st)
	}
	fmt.Printf("game_running: %v\n", st.GameRunning)
	fmt.Printf("channel: %s\n", st.Channel)
	fmt.Printf("game_dir: %s\n", st.GameDir)
	fmt.Printf("session: %s\n", st.SessionID)
	name := "no api"
	if st.ShardName != nil && *st.ShardName != "" {
		name = *st.ShardName
	}
	shard := st.CurrentShardDisplay
	if shard == "" {
		shard = st.CurrentShard
	}
	fmt.Printf("shard: %s\n", shard)
	fmt.Printf("shard_name: %s\n", name)
	fmt.Printf("last_played: %s\n", st.LastPlayedLocal)
	fmt.Printf("session_pnl: profit %d  cost %d  sale %d\n", st.SessionPnL.Profit, st.SessionPnL.Cost, st.SessionPnL.Sale)
	fmt.Printf("server_fps: %s (%s)\n", fmtFPS(st.ServerFPS), fpsSource(st.ServerFPS))
	fmt.Printf("telemetry: %s\n", st.Telemetry.Status)
	return ExitOK
}

func cmdWatch(a *app.App, opts options) int {
	a.StartLive()
	a.StartUpdateWatch(func() {
		if err := update.Restart(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	enc := json.NewEncoder(os.Stdout)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	emit := func(ev parser.Event) {
		if opts.json {
			_ = enc.Encode(ev)
			return
		}
		fmt.Printf("%s %s %s\n", parser.FormatDisplay(ev.At, a.Cfg.Hour12(), a.Cfg.SecondsVisible()), ev.Type, ev.SessionID)
	}
	emit(parser.Event{Type: "status", At: time.Now(), Payload: a.Status()})
	for {
		select {
		case ev := <-a.Events:
			emit(ev)
		case <-tick.C:
			emit(parser.Event{Type: "status", At: time.Now(), Payload: a.Status()})
		}
	}
}

func cmdImport(a *app.App, path string) int {
	n, err := a.Import(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	fmt.Printf("imported %d log file(s)\n", n)
	return ExitOK
}

func cliStamp(a *app.App, raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return raw
	}
	return parser.FormatDisplay(t, a.Cfg.Hour12(), a.Cfg.SecondsVisible())
}

func cmdFind(opts options) int {
	return runFind(opts)
}

func cmdConfig(args []string) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	if len(args) == 0 {
		fmt.Printf("ui_scale %d\n", cfg.UIScale)
		return ExitOK
	}
	if len(args) == 2 && args[0] == "get" && args[1] == "ui_scale" {
		fmt.Println(cfg.UIScale)
		return ExitOK
	}
	if len(args) == 3 && args[0] == "set" && args[1] == "ui_scale" {
		n, err := strconv.Atoi(args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "ui_scale must be a number")
			return ExitUsage
		}
		saved, err := config.Update(func(cfg *config.Config) {
			cfg.UIScale = config.ClampUIScale(n)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return ExitError
		}
		fmt.Println(saved.UIScale)
		return ExitOK
	}
	fmt.Fprintln(os.Stderr, "usage: clog config [get ui_scale|set ui_scale N]")
	return ExitUsage
}

func writeJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitError
	}
	return ExitOK
}
