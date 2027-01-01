# Citizen Log

Unofficial, non-commercial Star Citizen log parser and session tracker. This tool is not affiliated with, endorsed by, or sponsored by Roberts Space Industries or Cloud Imperium Games. Star Citizen, Roberts Space Industries, and Cloud Imperium Games are trademarks of their respective owners.

The command and short name are **clog**. Citizen Log is **strictly read-only** with respect to the game: it never writes, locks, renames, or modifies the game folder, `user.cfg`, `attributes.xml`, or any other game file. Logs and profile files are opened read-only. Tool data (SQLite database and `config.json`) lives under the OS user config directory (`%AppData%\clog` on Windows, `$XDG_CONFIG_HOME/clog` or `~/.config/clog` on Linux).

If an older `sclog` config directory exists and no `clog` directory does, Citizen Log copies the old settings and database forward once. The old directory is left untouched.

## What it does

- Parses `Game.log` and `logbackups/` even when the game is not running
- Tracks one session per launch: start, end, duration, build/version/branch, normal vs crash
- Records shard joins (region, time on shard). The `again` tag means this join's shard equals the immediately previous shard join, including across session boundaries
- Records disconnects (for example `Disconnected from server, code 30076`)
- Records commodity buys/sells and profit by session and by trade run, each with totals and aUEC/h
- Records missions and normalizes status to `accepted`, `completed`, `abandoned`, `failed`, `deactivated`, or `withdrawn`
- While telemetry is live, stores `uec_balance` and matches contract accepts and completions to wallet changes. Missions show Cost, Payout, and Net. A known amount can be added to that session's trade P&L
- Shows overview stats: system header, server FPS, channel size, shader cache, disk free, screenshots, live process metrics
- History lists each session's shard joins, completed contracts, and commodity buys and sells. A dot hides a line without changing totals. `clog history` prints the same list and omits hidden rows unless `--all` is set
- Servers show a friendly shard name such as `PU EU West 230`, plus Build and Version. The log branch and changelist are preferred; the shard id is the fallback. The default sort is last joined, newest first
- Optional Star Citizen 5.0 telemetry via local gRPC (`TelemetryStream` only; never `TriggerGameAction`)

Times in the CLI, UI, and day rollups use the machine's local timezone. JSON timestamps are RFC3339 with the local offset, plus a local `day` field. Session-day P&L stays keyed by the session start's local date, so a sale just after midnight stays with the session that earned it.

## GUI vs CLI

One binary:

| Invocation | Behaviour |
|---|---|
| `clog` or `clog gui` | Native desktop window (Wails v2, frameless, custom title bar) |
| `clog sessions`, `trades`, `missions`, `servers`, `status`, `watch`, `import`, `serve`, `find` | Headless. No window and no webview init. Safe for bots, terminals, and SSH |
| `clog serve` | Optional localhost read-only JSON API plus the same web UI in a browser |

The desktop window title is **Citizen Log**. Title bar (right side, left to right): **Pin**, **Settings**, **Minimize**, **Maximize/Restore**, **Close**.

## Install / build

Version is injected at build time:

```bash
go build -ldflags "-X github.com/mkronvold/clog/internal/version.Version=0.3.2" ...
```

Untagged local builds report `dev`.

### Windows amd64

WebView2 is required at runtime. The Windows icon is embedded from `cmd/clog/rsrc_windows_amd64.syso` (generated from `build/windows/icon.ico`).

```bat
go build -tags desktop,production -ldflags "-H windowsgui -X github.com/mkronvold/clog/internal/version.Version=0.3.2" -o clog.exe ./cmd/clog
```

### Linux amd64 GUI

```bash
sudo apt-get install gcc libgtk-3-dev libwebkit2gtk-4.1-dev
CGO_ENABLED=1 go build -tags desktop,production,webkit2_41 -ldflags "-X github.com/mkronvold/clog/internal/version.Version=0.3.2" -o clog ./cmd/clog
```

The Linux window icon comes from `build/appicon.png`. A desktop entry is in `packaging/clog.desktop` with `packaging/clog.png`.

### Linux CLI-only

```bash
CGO_ENABLED=0 go build -tags nogui -o clog ./cmd/clog
```

### Make targets

```bash
make test
make linux-gui    # dist/clog-linux-amd64
make linux-cli    # dist/clog-cli-linux-amd64
make windows      # dist/clog-windows-amd64.exe
```

## Game folder

Example layout: `D:\Games\Roberts Space Industries\StarCitizen\LIVE`. clog resolves junctions/symlinks and reports the real path once.

**Find it** checks these first, then falls back to a bounded deeper scan only if nothing is found:

- `C:\Program Files\Roberts Space Industries`, `C:\Games\Roberts Space Industries`, and the same on other fixed drives
- WSL/Linux: `/mnt/c/Program Files/...`, `/mnt/c/Games/...`, `/mnt/d/Games/...`, and other `/mnt/<drive>` mounts
- Wine, Lutris, and Steam/Proton prefixes

## CLI

Human tables by default. `--json` for bots.

```bash
clog import testdata/logs
clog sessions --since 7d --json
clog trades --day 2026-12-29 --by trade --json
clog trades --day 2026-12-29 --by trade --csv
clog split --profit 1024243 --op 10% --ways 3 --fee --json
clog missions --status completed --json
clog servers --json
clog servers --sort fps --desc
clog status --json
clog watch --json
clog serve
clog --version
clog --check
clog --update
clog --autoupdate=false
```

`--by` accepts `session` or `trade`. `session-hour` and `trade-hour` are aliases for the same output, which always includes both totals and the per-hour rate. `--csv` writes the selected view as CSV.

Exit codes: `0` success, `1` error, `2` usage, `10` update available (`--check`).

Global flags: `--game-dir`, `--json`, `--version` / `-v`, `--check`, `--update`, `--autoupdate=true|false`.

### JSON schemas

Timestamps are RFC3339 with the machine's local offset. Trade and mission rows include a local `day`.

`trades --json` includes `trades`, `pnl_by_day`, `pnl_by_session`, `pnl_runs`, and `view` for the selected `--by` mode. Session and trade-run objects include both totals (`cost`, `sale`, `profit`, `margin`) and `auec_per_hour`.

`servers --json` includes per-shard and per-region `server_fps` (`avg`, `min`, `max`, `samples`, `source`, and when telemetry supplied them `worst_frame_ms`, `overruns`, `frame_samples`). `source` is `telemetry`, or `no api` when the telemetry API has no samples. Client FPS is never reported as server FPS. Each server row includes `shard_name` (string or null) and `shard_name_source` (`telemetry` or `no api`). Population Manager `fps=` values, when present, are stored separately as `popmgr_fps` and are not server FPS.

`status --json` returns quickly. Channel and shader-cache sizes are cached and refreshed in the background about hourly.

## Profit views

- **By session**: cost, sales, profit, margin, session duration, and aUEC/h over that session duration
- **By trade**: a run from the first buy to the last matching sell of those goods, with the same totals plus aUEC/h over the first-buy-to-last-sell span

Each session card and trade-run card uses the same three-line header: the local time range and profit, the locations visited as pills, and an uppercase summary. The session ID stays in CLI and JSON output and is not shown on the card. Settings can switch times between 24-hour and 12-hour and hide seconds. Overview Last played uses the same format. Refresh sits next to the game status pill. Click the header or chevron to collapse a card to that header. Collapse all and Expand all sit on the same row as By session / By trade. Click a column header to sort that table; the Total row stays last. The default commodity sort is alphabetical, with names containing Cryptokey grouped after the other commodities. Copy CSV exports the commodity table only, in the current sort. Copy image includes the location pills and the same sort.

**G** (Group commodities) opens an expression such as `Medical + Food`. Terms are separated by `+` and match commodity names as case-insensitive substrings. A quoted term matches the whole name. Matching rows move into a nested group card. A row belongs to the first group that matches. The session header keeps the full-session totals, and the main table total becomes Ungrouped total while groups exist. Groups are stored in the browser or app local data, keyed by session id. `clog trades --group 'Medical + Food'` prints the group subtotals per session.

Click the profit amount to open **Split profits**. Unrecorded costs are added to purchases first. The operational share is a percent (`10%`) or a flat amount (`50000`, `50,000`, `50k`) taken off the profit, and the net never goes below 0. With **Account for transfer fee (0.5%)**, one holder keeps a share and sends the other `ways - 1` transfers, paying 0.5% on top of each, so each share is `net / (1 + 1.005 * (ways - 1))`. The per-share amount is floored to a whole aUEC and shown as `aUEC per share`. The dialog remembers unrecorded costs, operational share, ways, and the fee checkbox. **Copy per share** copies only the digits. `clog split` uses the same calculation.

The 29 Dec fixture run is 23:08 to 00:22 local (about 74 min) with profit 1,024,243 aUEC, about 830k aUEC/h.

## Server FPS

The Telemetry API exposes `game.debug.server` (`ServerPerformance`: mean server FPS, shortest/longest server frame time, and hitch/overrun count). While telemetry is connected, clog samples that object about every 8 seconds and keeps per session and per shard visit: average FPS, minimum FPS, worst (longest) frame time, and total overrun frames. Overruns are attributed from the hitch counter delta after the first sample.

Game.log `<Population Manager Stats> ... fps=50.0/20 ...` is not server FPS. Those values commonly sit near 48 to 60 even though server FPS is capped at 30. clog keeps them only as `popmgr_fps` and does not show them as server FPS. When the telemetry API has no server samples, the UI and CLI show `—` and source `no api`.

Friendly shard names come from telemetry `shard_name` (for example `majestic_galaxy`), matched to a join by `shard_id`. Game.log does not contain the friendly name. JSON uses `shard_name: null` and `shard_name_source: "no api"` when telemetry never supplied a name. The UI and CLI show the literal `no api` in that case. When a name arrives, `shard_name_source` is `telemetry`.

The Servers shards table is sortable by clicking a column header. The chosen column and direction are stored in `config.json` (`servers_sort`, `servers_sort_desc`). `clog servers --sort <column> [--desc]` uses the same columns: `shard`, `name`, `region`, `joins`, `time`, `last`, `fps`, `frame`, `overruns`, `source`.

## Updates

GitHub Releases on `mkronvold/clog` are the update source. `--check` reports whether a newer release exists. If the repository has no releases yet, `--check` prints that and exits 0; the Settings panel shows **No releases published yet**. `--update` downloads the matching asset, verifies SHA256 against `checksums.txt`, and replaces the running binary. On Windows the running exe is renamed aside first. `--update` does not depend on the auto-update setting.

The GUI, `clog serve`, and `clog watch` check GitHub Releases about 20 seconds after startup and every 20 minutes, whether or not auto-update is on. Failed checks are logged and retried later. Opening Settings runs a check unless the last one was under 60 seconds ago, and shows **Checking…**, **Up to date (v0.3.2)**, **Update available: vX**, or **Check failed**.

When Settings finds a newer release, it shows **Update now** with the new version. That button downloads, verifies the checksum, replaces the binary, and restarts, whether or not auto-update is on. If auto-update is off, the same action is available from the **Update available** pill beside the game status.

Auto-update is off by default. When enabled, a detected update is downloaded, verified, and installed automatically.

`clog status --json` includes `update_available` and `latest_version` from that check. `--check` and `--update` are unchanged.

The GUI shows **Offline** when the telemetry port refuses the connection. `clog status --json` keeps the full dial error in `telemetry.error`.

Settings includes **UI scale**, from 50% to 200% in 5% steps, default 100%. The slider, number field, and **Reset to 100%** apply immediately to the desktop window and the browser UI. Ctrl+= or Ctrl++ zooms in, Ctrl+- zooms out, and Ctrl+0 resets. The value is stored as `ui_scale` in clog's `config.json`. `clog config set ui_scale 125` and `clog config get ui_scale` read and write the same setting. Card image copy stays at a fixed size.

To cut a release, push a tag such as `v0.3.2`. The GitHub Actions workflow builds the Windows GUI exe, Linux GUI, and Linux CLI, then uploads those binaries plus `checksums.txt`.

## Telemetry passphrase

The official docs say that if `server.game.telemetry.passphrase` is empty, the game creates a passphrase and saves it in the player profile. Other tools read `GameTelemetryPassphrase` from `<channel>/USER/Client/0/Profiles/default/attributes.xml`. clog does the same, read-only, and also checks `user.cfg` for an explicit passphrase. Settings shows `found in <file>` when that succeeds. Manual entry remains available as an override, including for another machine.

Game.log itself only shows that telemetry is enabled and listening on `127.0.0.1:2942`; it does not contain the passphrase.

## Regions

Shard codes map as follows: `use` US East, `euw` EU West, `ape` Asia Pacific East, `apse` Australia. Tables and history show the short labels `AP East` and `AU` (US East and EU West stay as-is). JSON includes both `region` (short label) and `region_name` (long name). Shard objects also include `region_code` with the raw shard token. Unknown codes fall back to the raw code.

## Mission status

| Log value | Stored status |
|---|---|
| accepted / Contract Accepted | `accepted` |
| Complete / MISSION_STATE_COMPLETED | `completed` |
| Abandon / MISSION_STATE_ABANDONED | `abandoned` |
| Fail / MISSION_STATE_FAILED | `failed` |
| Deactivate / MISSION_STATE_DEACTIVATED | `deactivated` |
| MISSION_STATE_WITHDRAWN | `withdrawn` |

Contract cost is the wallet drop within about 10 seconds after accept. Payout prefers an `Awarded N aUEC` notice and otherwise uses the wallet rise after completion. A shop purchase, another contract, or an insurance claim in that window marks the amount ambiguous unless the other transaction's amount is known and can be subtracted. Without telemetry, cost stays empty. `clog missions --sort cost|payout|net` sorts those columns; missing values stay last.

On the Missions tab, **+** adds a known cost or payout to the session trade P&L as a CONTRACT entry. **−** removes it. The same selection is stored in clog's database. `clog trades add-contract --mission ID --kind cost|payout` and `clog trades remove-contract --mission ID --kind cost|payout` change only clog's data.

If the cost cell shows "—", unknown, or ambiguous, click it and enter the aUEC amount. Commas are accepted. Enter or the check mark saves it as `cost_source: manual`. Click a manual cost to edit it, or Reset to restore the matched or unknown value. A manual cost can be added to session P&L. Editing it updates that CONTRACT entry, and clearing it removes the entry when no matched cost remains. `clog missions set-cost --mission ID --amount N` and `clog missions clear-cost --mission ID` write only clog's database.

## Import

Re-imports skip unchanged files using path + size + mtime fingerprints. Game.log is reparsed when its size or mtime changes. The first import of a large backup folder is a one-time cost; later imports only parse new or changed files.

## Read-only guarantee

- Game logs and profile files opened read-only with shared access
- No writes under the game directory
- Config and SQLite only under the user config dir
- `serve` is localhost-only

## Tests

```bash
go test ./...
```

## Support & privacy

Support: https://github.com/mkronvold/clog/issues

Citizen Log stores data only locally. Optional telemetry stays on the device.

## License

Citizen Log's own code is MIT licensed; see `LICENSE`. That license does not cover `third_party/starcitizen-sdk/` or the generated files in `internal/telemetry/pb/`, which remain under the Star Citizen Developer Terms.
