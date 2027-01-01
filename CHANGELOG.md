# Changelog

## 0.3.2

- The GUI, `serve`, and `watch` check GitHub Releases shortly after startup and every 20 minutes, whether or not auto-update is on. Opening Settings checks again unless the last check was under a minute ago, and shows the result inline. The Check now button is gone.
- When an update is available and auto-update is off, an Update available pill sits next to the game status. Clicking it downloads, verifies, and installs the release. When auto-update is on, the update installs automatically. `clog status --json` includes `update_available` and `latest_version`.

## 0.3.1

- Missions hide the default API source label and keep hints for manual, log, ambiguous, and payout mismatch. Time ranges show the end as a time only, and the Missions table stays within the window without a horizontal scrollbar at normal widths. Session headers include later acceptances and the session end. The manual cost editor stays inside the Cost column. The Accepted column is left-aligned and sized to the current time format, with the extra width given to the mission name. The hide-dot column is only as wide as the dot, so the Accepted time sits next to it.

## 0.3.0

- History shows completed-contract times, and commodity buys and sells with time, item, quantity, and aUEC. Each line can be hidden with a dot; Show hidden reveals them dimmed. Hiding is view-only and does not change totals.
- Missions are grouped by session, with collapse, per-session cost/payout/net subtotals, and the same hide controls. The P&L +/− buttons sit inline after the amount.
- Servers sort by last joined, newest first, by default, and show sortable Build and Version columns. Shard ids are shown as friendly names such as `PU EU West 230`, with the raw id in the tooltip. Build and version prefer the game log, then the shard id.
- `clog history` lists the same events. Hidden rows are omitted unless `--all` is set. Hidden state is stored in clog's database.

## 0.2.9

- Click a missing, unknown, or ambiguous Missions cost, or a manual cost, to enter the amount by hand. Manual costs override a later wallet match, survive reparse and restart, and can be cleared back to the matched value. `clog missions set-cost` and `clog missions clear-cost` do the same.

## 0.2.8

- Record a telemetry `uec_balance` series while the game is live and match contract accepts and completions to wallet changes. Known costs and payouts show on Missions as Cost, Payout, and Net, with the source. Missing values stay "—" / "no api". An "Awarded N aUEC" notice still supplies the payout when present.
- Add a known contract cost or payout to that session's trade P&L with +. The entry is marked CONTRACT and can be removed with −. Selections stay in clog's database across reparse and restart. `clog trades add-contract` and `clog trades remove-contract` do the same.

## 0.2.7

- Server FPS comes only from the telemetry API. Game.log Population Manager `fps=` values are stored separately as `popmgr_fps` and are not shown as server FPS. Cached log-derived server FPS is dropped on load and reparse.

## 0.2.6

- Session and trade cards use one three-line header: the time range and profit, then location pills, then an uppercase summary. The session ID is no longer shown on the card.
- Settings adds Time format (24-hour or 12-hour) and Show seconds. Those choices apply wherever the app and human CLI output show a time, including Overview.
- Move Refresh next to the game status pill on the Overview header.

## 0.2.5

- Add a UI scale setting from 50% to 200%. Settings has a slider, a number field, and Reset to 100%. Ctrl+=, Ctrl+-, and Ctrl+0 change it, and the value is stored in clog's config. `clog config set ui_scale 125` does the same.

## 0.2.4

- Collapse session and trade cards to the header, times, location pills, and summary. Collapse all and Expand all sit beside the By session / By trade toggle.
- Sort a commodity table by clicking a column header. The default commodity sort keeps cryptokeys together after the other names. Copy CSV and Copy image follow the current sort.
- Group commodities on a session or trade card with an expression such as `Medical + Food`. Groups stay with that session, and `clog trades --group` prints the same subtotals.

## 0.2.3

- Split profits remembers unrecorded costs along with the other inputs, shows unrecorded costs in the breakdown, and labels the result as aUEC per share.
- Session and trade cards show visited locations as pills under the time range. Image copy includes those pills. CSV copy stays a commodity table.
- Size the copied card image from the measured location-pill layout so long or numerous pills keep the Total row visible.

## 0.2.2

- Click a profit amount on the Trades tab to split it: unrecorded costs, an operational share, equal ways, and an optional 0.5% transfer fee. **Copy per share** copies the whole-aUEC amount. `clog split` does the same math for bots.

## 0.2.1

- Show **Offline** on the Overview telemetry card when the game telemetry port refuses the connection. The full gRPC error stays in logs and in `clog status --json` as `telemetry.error`.
- Show the running Citizen Log version in Settings.
- Align the auto-update checkbox to the right of its label.
- Add **Update now** after a manual update check finds a newer release. The button installs even when auto-update is off. `clog --update` also works with auto-update off.

## 0.2.0

- Citizen Log fixes and features from the first public rounds: local time, profit views, server FPS, shard names, sortable servers, and in-app updates.
