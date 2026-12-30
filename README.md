# sclog

Unofficial, non-commercial Star Citizen log parser and session tracker. This tool is not affiliated with, endorsed by, or sponsored by Roberts Space Industries or Cloud Imperium Games. Star Citizen, Roberts Space Industries, and Cloud Imperium Games are trademarks of their respective owners.

sclog is **strictly read-only** with respect to the game: it never writes, locks, renames, or modifies the game folder, `user.cfg`, or any other game file. Logs are opened read-only. Tool data (SQLite database and `config.json`) lives under the OS user config directory (`%AppData%\sclog` on Windows, `$XDG_CONFIG_HOME/sclog` or `~/.config/sclog` on Linux).

## What it does

- Parses `Game.log` and `logbackups/` even when the game is not running
- Tracks one session per launch: start, end, duration, build/version/branch, normal vs crash
- Records shard joins (region, time on shard) and flags reuse with an `again` tag plus reuse counts per shard and region
- Records disconnects (for example `Disconnected from server, code 30076`)
- Records commodity buys/sells and per-run / per-day P&L
- Records missions (accepted / abandoned / failed / completed) and strips HUD markup for display
- Shows overview stats: system header, FPS, channel size, shader cache, disk free, screenshots, live process metrics
- Optional Star Citizen 5.0 telemetry via local gRPC (`TelemetryStream` only; never `TriggerGameAction`)

## GUI vs CLI

One binary:

| Invocation | Behaviour |
|---|---|
| `sclog` or `sclog gui` | Native desktop window (Wails v2, frameless, custom title bar) |
| `sclog sessions`, `trades`, `missions`, `servers`, `status`, `watch`, `import`, `serve`, `find` | Headless. No window and no webview init. Safe for bots, terminals, and SSH |
| `sclog serve` | Optional localhost read-only JSON API plus the same web UI in a browser |

The desktop window title bar (right side, left to right): **Pin** (always-on-top, persisted), **Settings**, **Minimize**, **Maximize/Restore**, **Close**. The bar is draggable; double-click toggles maximize. Window size, position, maximised state, and pin state are remembered.

Settings include game folder **Browse** (native directory dialog in the GUI), **Find it** search, shader cache folder, and telemetry passphrase.

## Install / build

### Windows amd64

WebView2 is required at runtime (present on current Windows 10/11). The release binary is built with `-H windowsgui` so launching the GUI does not flash a console. CLI subcommands attach to the parent console and print there.

```bat
go build -tags desktop,production -ldflags "-H windowsgui" -o sclog.exe ./cmd/sclog
```

A Windows installer is not built in this repo; ship `sclog.exe` as a single file.

### Linux amd64 GUI

The GUI build needs **CGO** and **WebKitGTK 4.1** (`libwebkit2gtk-4.1-dev` to compile, `libwebkit2gtk-4.1-0` at runtime):

```bash
sudo apt-get install gcc libgtk-3-dev libwebkit2gtk-4.1-dev
CGO_ENABLED=1 go build -tags desktop,production,webkit2_41 -o sclog ./cmd/sclog
```

The GUI binary dynamically links `libwebkit2gtk-4.1.so.0`. If those libraries are missing, the process cannot start — including CLI subcommands on that same binary — because the dynamic linker loads them before `main`.

### Linux CLI-only (bots / SSH / no webkit)

```bash
CGO_ENABLED=0 go build -tags nogui -o sclog ./cmd/sclog
```

This build is static, needs no webkit, and runs every subcommand. `sclog` / `sclog gui` print that the build has no GUI; use `sclog serve` if you want the web UI.

### Make targets

```bash
make test
make linux-gui    # dist/sclog-linux-amd64
make linux-cli    # dist/sclog-cli-linux-amd64
make windows      # dist/sclog-windows-amd64.exe
```

Linux AppImage packaging is not built; use the tarball/`dist` binaries.

## Game folder

Example layout: `D:\Games\Roberts Space Industries\StarCitizen\LIVE`. A path such as `C:\Games` may be a junction to `D:\Games`. sclog resolves junctions/symlinks and reports the real path once.

Configure with:

- Settings → Browse / Find it
- `--game-dir PATH`
- `config.json` key `game_dir`

A valid folder contains `Game.log` and/or `logbackups`. Parent folders (`StarCitizen`, `Roberts Space Industries`) resolve to `LIVE` when present. LIVE / PTU / EPTU are separate channels.

**Find it** scans:

- Windows: `X:\Program Files\Roberts Space Industries`, `X:\Games\...`, and a bounded search of fixed drives
- Linux: Wine, Lutris, and Steam/Proton prefixes under `$HOME`, then `drive_c/Program Files/Roberts Space Industries`

Shader cache defaults to `%LOCALAPPDATA%\Star Citizen` (Wine equivalent on Linux) and is configurable.

## CLI

Human tables by default. `--json` for bots. Exit codes: `0` success, `1` error, `2` usage.

```bash
sclog import testdata/logs
sclog sessions --since 7d --json
sclog trades --day 2026-12-29 --json
sclog missions --status completed --json
sclog servers --json
sclog status --json
sclog watch --json          # NDJSON
sclog serve                 # http://127.0.0.1:8787
```

Global flags: `--game-dir`, `--json`.

### JSON schemas

`sessions --json` — array of session objects:

```json
{
  "id": "uuid",
  "started_at": "RFC3339 UTC",
  "ended_at": "RFC3339 UTC",
  "duration_sec": 7278,
  "local_offset_sec": -21600,
  "build": "13486822",
  "version": "5.0.205.51942",
  "branch": "sc-alpha-5.0.0",
  "channel": "LIVE",
  "ended": "normal|crash|unknown|running",
  "shards": [{"shard": "pub_euw1b_13459838_270", "region": "euw1b", "region_name": "EU West", "again": false, "reuse_count": 1, "duration_sec": 7200}],
  "disconnects": [{"code": 30076, "message": "Disconnected from server, code 30076"}],
  "trades": [{"side": "buy|sell", "commodity": "Medical Supplies", "scu": 357, "auec": 1927554}],
  "missions": [{"id": "...", "title": "...", "title_raw": "...", "status": "completed", "reward_auec": 219500}]
}
```

`trades --json`:

```json
{
  "trades": [{"at": "...", "side": "buy", "commodity": "...", "scu": 0, "auec": 0, "session_id": "...", "day": "YYYY-MM-DD"}],
  "pnl_by_day": [{"day": "YYYY-MM-DD", "cost": 0, "sale": 0, "profit": 0, "buy_scu": 0, "auec_per_hour": 0, "commodities": [{"commodity": "...", "cost": 0, "sale": 0, "profit": 0, "margin": 0, "profit_per_scu": 0}]}],
  "pnl_by_session": []
}
```

`missions --json` — array of missions with `session_id`, `day`, `status`, `title`, `reward_auec`.

`servers --json` — `{"servers":[{"shard","region","region_name","joins","reuse_count","total_sec","last_joined"}], "regions":[...]}`.

`status --json` — `game_running`, `current_shard`, `session_id`, `session_pnl`, `metrics`, `telemetry`.

`watch --json` — NDJSON events: `{"type":"status|session_start|session_update","at":"...","session_id":"...","payload":{...}}`.

`serve` binds localhost only. Documented bot endpoints are GET `/api/sessions`, `/api/trades`, `/api/missions`, `/api/servers`, `/api/status`, `/api/overview`. The web UI also uses local helper routes for settings.

## Telemetry (optional)

1. In game: **Options → Comms, FOIP, VR & Head Tracking → Game Telemetry = Yes**. Copy **Game Telemetry Passphrase**.
2. Paste the passphrase in sclog Settings.
3. Default address `127.0.0.1:2942`.

sclog connects only while a passphrase is configured, downsamples the ~20 Hz stream to 1 Hz for display, and may call `ListTriggerableActions` for status. It never calls `TriggerGameAction`.

Vendored protos: `proto/sc/game/telemetry/v1/`. The Star Citizen SDK files under `third_party/starcitizen-sdk/` and the generated telemetry protobuf files are under RSI's Star Citizen Developer Terms; the license is included at `third_party/starcitizen-sdk/LICENSE`.

## Log formats handled

- Backup names: `Game Build(13486822) 26 Dec 26 (14 08 31).log` and `backup_build13486822_2026-12-26_140831_2f41.log`
- Header: build, `@session` UUID, branch, `Local time is HH:MM:SS MM/DD/YY`, CPU/GPU/RAM/OS/resolution
- Shard: `<Join PU> ... shard[pub_use1b_13459838_160]` and `<Update Shard Id>`
- Disconnect: `<Channel Disconnected> cause=30076 reason="DisconnectLight"` (display string is synthesised)
- Trades: `SendCommodityBuyRequest` (quantity in cSCU) and `SendCommoditySellRequest` (quantity in SCU); commodity names from resource GUID
- Missions: `Contract Accepted`, `EndMission`, `MissionEnded`, `Awarded N aUEC`

## Read-only guarantee

- Game logs opened with `os.Open` (read-only)
- No writes under the game directory
- Config and SQLite only under the user config dir
- `serve` is localhost-only

## Tests

```bash
go test ./...
```

Golden checks cover the anonymized fixture excerpts in `testdata/logs/`, including the 29 Dec 2026 evening trades: 513 SCU bought for 2,987,354 aUEC, sales 4,011,597 aUEC, profit 1,024,243 aUEC.

## Support & privacy

Support is via GitHub issues: https://github.com/mkronvold/sclog/issues

sclog stores data only locally (config and SQLite under the user config directory). It sends nothing anywhere. Optional telemetry stays on the device: sclog talks only to the game's local telemetry service on localhost.

## License

sclog's own code is MIT licensed; see `LICENSE`. That license does not cover `third_party/starcitizen-sdk/` or the generated files in `internal/telemetry/pb/`, which remain under the Star Citizen Developer Terms.
