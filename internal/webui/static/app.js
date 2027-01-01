const native = !!(window.go && window.go.gui && window.go.gui.Desktop);
if (!native) document.body.classList.add("browser");

const api = {
  async overview() { return native ? Desktop().Overview() : get("/api/overview"); },
  async sessions() { return native ? Desktop().GetSessions("", "", "") : get("/api/sessions"); },
  async trades() { return native ? Desktop().GetTrades("") : get("/api/trades"); },
  async missions() { return native ? Desktop().GetMissions("") : get("/api/missions"); },
  async history() { return native ? Desktop().GetHistory() : get("/api/history?all=1"); },
  async setHidden(key, hidden) {
    if (native) return Desktop().SetHidden(key, hidden);
    return send("/api/hidden", { key, hidden });
  },
  async setContract(mission, kind, add) {
    if (native) return Desktop().SetContractPnL(mission, kind, add);
    return send("/api/contracts", { mission_id: mission, kind, add });
  },
  async setManualCost(mission, amount) {
    if (native) return Desktop().SetManualCost(mission, amount);
    return send("/api/missions/cost", { mission_id: mission, amount });
  },
  async clearManualCost(mission) {
    if (native) return Desktop().ClearManualCost(mission);
    return send("/api/missions/cost", { mission_id: mission, clear: true });
  },
  async servers() { return native ? Desktop().GetServers() : get("/api/servers"); },
  async saveServersSort(sort, desc) {
    if (native) return Desktop().SaveServersSort(sort, desc);
    return send("/api/servers/sort", { sort, desc });
  },
  async config() { return native ? Desktop().GetConfig() : get("/api/config"); },
  async saveConfig(cfg) {
    if (native) return Desktop().SaveConfig(cfg);
    return send("/api/config", cfg);
  },
  async saveUIScale(scale) {
    if (native) return Desktop().SaveUIScale(scale);
    return send("/api/ui-scale", { ui_scale: scale });
  },
  async find() { return native ? Desktop().FindInstalls() : get("/api/find"); },
  async browse(path) { return get("/api/browse?path=" + encodeURIComponent(path || "")); },
  async browseGame() { return native ? Desktop().BrowseGameDir() : null; },
  async browseShader() { return native ? Desktop().BrowseShaderDir() : null; },
  async importLogs() {
    if (native) return Desktop().Import("");
    return send("/api/import?background=1", {});
  },
  async checkUpdate() { return native ? Desktop().CheckUpdate() : get("/api/update/check"); },
  async updateStatus() { return native ? Desktop().UpdateState() : get("/api/update/status"); },
  async applyUpdate() {
    if (native) return Desktop().ApplyUpdate();
    return send("/api/update/apply", {});
  },
  async version() { return native ? Desktop().AppVersion() : get("/api/version"); },
  async passphrase() { return native ? Desktop().PassphraseStatus() : get("/api/passphrase"); },
  async refreshSizes() { if (native) return Desktop().RefreshSizes(); },
};

function Desktop() { return window.go.gui.Desktop; }

async function get(url) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}
async function send(url, body) {
  const r = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

const $ = (id) => document.getElementById(id);
let uiScale = 100;

function clampUIScale(n) {
  n = Math.round(Number(n));
  if (!Number.isFinite(n) || n === 0) n = 100;
  if (n < 50) n = 50;
  if (n > 200) n = 200;
  n = Math.round(n / 5) * 5;
  if (n < 50) n = 50;
  if (n > 200) n = 200;
  return n;
}

function applyUIScale(n, persist) {
  uiScale = clampUIScale(n);
  const zoom = String(uiScale / 100);
  document.documentElement.style.setProperty("--ui-zoom", zoom);
  document.documentElement.style.zoom = zoom;
  const boot = document.getElementById("ui-scale-boot");
  if (boot) boot.textContent = "html{--ui-zoom:" + zoom + ";zoom:" + zoom + "}";
  const slider = $("cfg-scale");
  const num = $("cfg-scale-num");
  const readout = $("cfg-scale-readout");
  if (slider) slider.value = String(uiScale);
  if (num) num.value = String(uiScale);
  if (readout) readout.textContent = uiScale + "%";
  if (persist) queueUIScaleSave(uiScale);
}

let scaleSaveTimer = 0;
let scaleSaveInFlight = false;
let latestScaleSave = null;

function queueUIScaleSave(scale) {
  latestScaleSave = scale;
  clearTimeout(scaleSaveTimer);
  scaleSaveTimer = setTimeout(flushUIScaleSave, 200);
}

async function flushUIScaleSave() {
  if (scaleSaveInFlight || latestScaleSave == null) return;
  const value = latestScaleSave;
  latestScaleSave = null;
  scaleSaveInFlight = true;
  try {
    await api.saveUIScale(value);
  } catch (err) {
    toast(err.message || String(err));
  } finally {
    scaleSaveInFlight = false;
    if (latestScaleSave != null) flushUIScaleSave();
  }
}
let view = "overview";
let profitView = localStorage.getItem("clog.profitView") || "session";
if (profitView === "session-hour") profitView = "session";
if (profitView === "trade-hour") profitView = "trade";
let tradeCards = [];
let tradeSort = loadTradeSort();
let groupDraft = null;

function loadTradeSort() {
  try {
    const saved = JSON.parse(localStorage.getItem("clog.tradeSort") || "null");
    if (saved && saved.key) return { key: saved.key, desc: !!saved.desc };
  } catch (err) {}
  return { key: "commodity", desc: false };
}

function saveTradeSort() {
  localStorage.setItem("clog.tradeSort", JSON.stringify(tradeSort));
}

function collapsedCards() {
  try { return JSON.parse(sessionStorage.getItem("clog.collapsedCards") || "{}") || {}; }
  catch (err) { return {}; }
}

function setCollapsed(key, collapsed) {
  const all = collapsedCards();
  if (collapsed) all[key] = true;
  else delete all[key];
  sessionStorage.setItem("clog.collapsedCards", JSON.stringify(all));
}

function savedGroups() {
  try { return JSON.parse(localStorage.getItem("clog.tradeGroups") || "{}") || {}; }
  catch (err) { return {}; }
}

function setSavedGroups(key, exprs) {
  const all = savedGroups();
  if (exprs && exprs.length) all[key] = exprs;
  else delete all[key];
  localStorage.setItem("clog.tradeGroups", JSON.stringify(all));
}

function isCryptokey(name) {
  return String(name || "").toLowerCase().includes("cryptokey");
}

function parseGroupExpr(expr) {
  const text = String(expr || "").trim();
  if (!text) throw new Error("group expression is empty");
  const terms = [];
  let buf = "";
  let inQuote = false;
  let quoted = false;
  const flush = () => {
    const term = buf.trim();
    buf = "";
    const exact = quoted;
    quoted = false;
    if (!term) throw new Error("group expression has an empty term");
    terms.push({ text: term, exact });
  };
  for (const ch of text) {
    if (ch === '"') {
      inQuote = !inQuote;
      if (inQuote) quoted = true;
    } else if (ch === "+" && !inQuote) {
      flush();
    } else {
      buf += ch;
    }
  }
  if (inQuote) throw new Error("group expression has an unclosed quote");
  flush();
  return terms;
}

function matchCommodity(name, terms) {
  const lower = String(name || "").toLowerCase();
  return (terms || []).some((term) => {
    const want = String(term.text || "").toLowerCase();
    return term.exact ? lower === want : lower.includes(want);
  });
}

function compareCommodity(a, b, key) {
  const num = (x, y) => (x || 0) - (y || 0);
  switch (key) {
    case "buy_scu": return num(a.buy_scu, b.buy_scu);
    case "cost": return num(a.cost, b.cost);
    case "sell_scu": return num(a.sell_scu, b.sell_scu);
    case "sale": return num(a.sale, b.sale);
    case "profit": return num(a.profit, b.profit);
    case "margin": return num(a.margin, b.margin);
    case "profit_per_scu": return num(a.profit_per_scu, b.profit_per_scu);
    case "auec_per_hour": return num(a.auec_per_hour, b.auec_per_hour);
    default: return String(a.commodity || "").localeCompare(String(b.commodity || ""), undefined, { sensitivity: "base" });
  }
}

function sortCommodities(rows, spec) {
  const key = (spec && spec.key) || "commodity";
  const desc = !!(spec && spec.desc);
  return (rows || []).slice().sort((a, b) => {
    if (key === "commodity") {
      const ca = isCryptokey(a.commodity), cb = isCryptokey(b.commodity);
      if (ca !== cb) return ca ? 1 : -1;
    }
    let cmp = compareCommodity(a, b, key);
    if (!cmp) cmp = String(a.commodity || "").localeCompare(String(b.commodity || ""), undefined, { sensitivity: "base" });
    return desc ? -cmp : cmp;
  });
}

function commodityTotals(rows, durationSec) {
  const out = { buy_scu: 0, sell_scu: 0, cost: 0, sale: 0, profit: 0, margin: 0, auec_per_hour: 0, commodities: rows || [] };
  for (const row of rows || []) {
    out.buy_scu += row.buy_scu || 0;
    out.sell_scu += row.sell_scu || 0;
    out.cost += row.cost || 0;
    out.sale += row.sale || 0;
  }
  out.profit = out.sale - out.cost;
  if (out.cost > 0) out.margin = out.profit / out.cost;
  if (durationSec > 0) out.auec_per_hour = out.profit / (durationSec / 3600);
  return out;
}

function assignGroups(rows, exprs, durationSec) {
  const parsed = (exprs || []).map((expr) => ({ expr, terms: parseGroupExpr(expr) }));
  const buckets = parsed.map(() => []);
  const rest = [];
  for (const row of rows || []) {
    let placed = false;
    for (let i = 0; i < parsed.length; i++) {
      if (matchCommodity(row.commodity, parsed[i].terms)) {
        buckets[i].push(row);
        placed = true;
        break;
      }
    }
    if (!placed) rest.push(row);
  }
  return {
    ungrouped: commodityTotals(sortCommodities(rest, tradeSort), durationSec),
    groups: parsed.map((item, i) => {
      const totals = commodityTotals(sortCommodities(buckets[i], tradeSort), durationSec);
      totals.expr = item.expr;
      totals.match_count = buckets[i].length;
      return totals;
    }),
  };
}

function previewMatchCount(rows, expr, existing) {
  const terms = parseGroupExpr(expr);
  const taken = [];
  for (const prev of existing || []) {
    const prevTerms = parseGroupExpr(prev);
    for (const row of rows || []) {
      if (!taken.includes(row) && matchCommodity(row.commodity, prevTerms)) taken.push(row);
    }
  }
  return (rows || []).filter((row) => !taken.includes(row) && matchCommodity(row.commodity, terms)).length;
}

document.querySelectorAll(".nav").forEach((btn) => {
  btn.addEventListener("click", () => {
    view = btn.dataset.view;
    document.querySelectorAll(".nav").forEach((b) => b.classList.toggle("active", b === btn));
    document.querySelectorAll(".view").forEach((v) => v.classList.add("hidden"));
    $("view-" + view).classList.remove("hidden");
    refresh();
    refreshUpdatePill();
  });
});

$("btn-settings").onclick = openSettings;
$("settings-close").onclick = () => $("settings").classList.add("hidden");
$("cfg-save").onclick = saveSettings;
$("btn-refresh").onclick = async () => {
  await api.refreshSizes();
  await refresh();
  await refreshUpdatePill();
};
$("cfg-scale").oninput = () => applyUIScale($("cfg-scale").value, true);
$("cfg-scale-num").onchange = () => applyUIScale($("cfg-scale-num").value, true);
$("cfg-scale-reset").onclick = () => applyUIScale(100, true);
window.addEventListener("keydown", (e) => {
  if (!e.ctrlKey || e.altKey || e.metaKey) return;
  if (e.key === "=" || e.key === "+" || e.code === "NumpadAdd") {
    e.preventDefault();
    applyUIScale(uiScale + 5, true);
  } else if (e.key === "-" || e.key === "_" || e.code === "NumpadSubtract") {
    e.preventDefault();
    applyUIScale(uiScale - 5, true);
  } else if (e.key === "0" || e.code === "Numpad0") {
    e.preventDefault();
    applyUIScale(100, true);
  }
});
$("cfg-find").onclick = findInstalls;
$("cfg-import").onclick = importLogs;
$("cfg-browse").onclick = browseGame;
$("cfg-browse-shader").onclick = browseShader;
$("split-close").onclick = closeSplit;
$("split").addEventListener("click", (e) => { if (e.target === $("split")) closeSplit(); });
$("split").addEventListener("close", () => {
  splitCard = null;
  if (splitReturnFocus && typeof splitReturnFocus.focus === "function") splitReturnFocus.focus();
  splitReturnFocus = null;
});
$("split").addEventListener("cancel", (e) => {
  e.preventDefault();
  closeSplit();
});
["split-unrecorded", "split-op", "split-ways", "split-fee"].forEach((id) => {
  $(id).addEventListener("input", () => { saveSplitPrefs(); renderSplit(); });
  $(id).addEventListener("change", () => { saveSplitPrefs(); renderSplit(); });
});
$("split-copy").onclick = copyPerShare;
$("cfg-update-now").onclick = installUpdate;
$("btn-update").onclick = installUpdate;

if (native) {
  $("btn-pin").onclick = async () => {
    const pinned = await Desktop().TogglePin();
    $("btn-pin").classList.toggle("pinned", pinned);
  };
  $("btn-min").onclick = () => Desktop().Minimise();
  $("btn-max").onclick = async () => {
    const max = await Desktop().ToggleMaximise();
    $("btn-max").textContent = max ? "❐" : "☐";
    document.body.classList.toggle("maximised", max);
  };
  $("btn-close").onclick = () => Desktop().CloseWindow();
  $("titlebar").addEventListener("dblclick", async (e) => {
    if (e.target.closest(".win-controls")) return;
    const max = await Desktop().ToggleMaximise();
    $("btn-max").textContent = max ? "❐" : "☐";
    document.body.classList.toggle("maximised", max);
  });
  Desktop().IsPinned().then((p) => $("btn-pin").classList.toggle("pinned", p));
  Desktop().IsMaximised().then((m) => {
    $("btn-max").textContent = m ? "❐" : "☐";
    document.body.classList.toggle("maximised", m);
  });
  enableWindowResize();
}

function enableWindowResize() {
  if (window.wails && window.wails.flags) {
    window.wails.flags.borderThickness = 8;
  }
  document.querySelectorAll(".win-resize").forEach((el) => {
    el.addEventListener("mousedown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      e.stopPropagation();
      const edge = el.dataset.edge;
      if (edge && typeof window.WailsInvoke === "function") {
        window.WailsInvoke("resize:" + edge);
      }
    });
  });
  const syncMax = async () => {
    if (!native) return;
    const max = await Desktop().IsMaximised();
    document.body.classList.toggle("maximised", max);
    $("btn-max").textContent = max ? "❐" : "☐";
  };
  window.addEventListener("resize", () => { syncMax(); });
}

function fmtDur(sec) {
  sec = Math.max(0, sec | 0);
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return h > 0 ? `${h} h ${String(m).padStart(2, "0")} min` : `${m} min`;
}
function localDate(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}
let timePrefs = { hour12: false, seconds: true };

function applyTimePrefs(cfg) {
  timePrefs.hour12 = !!(cfg && cfg.time_format === "12h");
  timePrefs.seconds = !cfg || cfg.show_seconds !== false;
}
function missionWhenSample() {
  let clock = timePrefs.hour12 ? "12:00" : "00:00";
  if (timePrefs.seconds) clock += ":00";
  if (timePrefs.hour12) clock += " PM";
  return `2026-12-29 ${clock}–${clock}`;
}
function missionWhenMinWidth() {
  return missionWhenSample().length + 2;
}
function visibleWhenCell(root) {
  if (!root) return null;
  for (const cell of root.querySelectorAll(".when-cell")) {
    if (cell.offsetParent !== null && cell.getClientRects().length) return cell;
  }
  return null;
}
function sizeMissionWhenColumn(root) {
  if (!root) return;
  const sample = missionWhenSample();
  const minCh = missionWhenMinWidth();
  const cell = visibleWhenCell(root);
  let widthPx = 0;
  const probe = document.createElement("span");
  probe.textContent = sample;
  probe.style.cssText = "position:absolute;left:-9999px;top:0;visibility:hidden;white-space:nowrap;font-variant-numeric:tabular-nums";
  if (cell) {
    const style = getComputedStyle(cell);
    probe.style.font = style.font;
  } else {
    probe.style.font = '13px "Segoe UI", "Noto Sans", sans-serif';
  }
  root.appendChild(probe);
  const zoom = Number(getComputedStyle(document.documentElement).zoom) || 1;
  widthPx = Math.ceil(probe.getBoundingClientRect().width / zoom) + 14;
  probe.remove();
  const width = widthPx >= 80 ? `${widthPx}px` : `${minCh}ch`;
  root.querySelectorAll(".mission-table").forEach((table) => {
    table.style.setProperty("--mission-when-width", width);
  });
}

function formatStamp(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso).replace("T", " ").slice(0, 19);
  const pad = (n) => String(n).padStart(2, "0");
  const date = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  let hour = d.getHours();
  let suffix = "";
  if (timePrefs.hour12) {
    suffix = hour >= 12 ? " PM" : " AM";
    hour = hour % 12;
    if (hour === 0) hour = 12;
  } else {
    hour = pad(hour);
  }
  let clock = `${hour}:${pad(d.getMinutes())}`;
  if (timePrefs.seconds) clock += `:${pad(d.getSeconds())}`;
  return `${date} ${clock}${suffix}`;
}
function localTime(iso) {
  const stamp = formatStamp(iso);
  return stamp.length > 11 ? stamp.slice(11) : stamp;
}
function localStamp(iso) {
  return formatStamp(iso);
}
// formatRange shows the start in full and only the end time. A range that
// crosses midnight is left for the reader to infer.
function formatRange(start, end) {
  const from = formatStamp(start);
  const to = localTime(end);
  if (!from) return to;
  if (!to) return from;
  return `${from}–${to}`;
}
function stampKnown(at) {
  return !!at && !String(at).startsWith("0001-");
}
// missionSessionRange covers every accept and completion in the session,
// plus the session end when that timestamp is known.
function missionSessionRange(rows, sessionEnd) {
  const stamps = [];
  for (const m of rows || []) {
    if (stampKnown(m.accepted_at)) stamps.push(m.accepted_at);
    if (stampKnown(m.ended_at)) stamps.push(m.ended_at);
  }
  if (stampKnown(sessionEnd)) stamps.push(sessionEnd);
  if (!stamps.length) return "";
  stamps.sort((a, b) => Date.parse(a) - Date.parse(b));
  return formatRange(stamps[0], stamps[stamps.length - 1]);
}
function auec(n) { return (n || 0).toLocaleString() + " aUEC"; }
function gb(n) { return (n || 0).toFixed(2) + " GB"; }
function regionLabel(row) {
  return (row && (row.region_short || row.region || row.region_name)) || "";
}
function telemetryLabel(t) {
  const status = String((t && t.status) || "idle");
  const err = String((t && t.error) || "");
  if (status === "Offline" || /unavailable|connection refused|actively refused/i.test(status + " " + err)) return "Offline";
  if (status.length > 80) return status.slice(0, 77) + "...";
  return status;
}
function fpsLabel(s) {
  if (!s || !s.samples || s.source !== "telemetry") return "—";
  let out = `FPS ${Number(s.avg || 0).toFixed(1)} avg / ${Number(s.min || 0).toFixed(1)} min`;
  if (s.frame_samples) {
    out += `, worst ${Math.round(s.worst_frame_ms || 0)} ms, ${s.overruns || 0} overruns`;
  }
  return out;
}
function shardNameLabel(row) {
  if (row && row.shard_name) return row.shard_name;
  return "no api";
}
function shardDisplay(shard, row) {
  if (row && row.shard_display) return row.shard_display;
  return shard || "";
}

async function refresh() {
  try {
    if (view === "overview") await renderOverview();
    if (view === "history") await renderHistory();
    if (view === "trades") await renderTrades();
    if (view === "missions") await renderMissions();
    if (view === "servers") await renderServers();
    wrapTables($("view-" + view));
  } catch (err) {
    $("view-" + view).innerHTML = `<p class="hint">${err.message || err}</p>`;
  }
}

function wrapTables(root) {
  if (!root) return;
  root.querySelectorAll("table").forEach((table) => {
    if (table.parentElement && table.parentElement.classList.contains("table-wrap")) return;
    const wrap = document.createElement("div");
    wrap.className = "table-wrap";
    table.parentNode.insertBefore(wrap, table);
    wrap.appendChild(table);
  });
}

async function renderOverview() {
  const o = await api.overview();
  const pill = $("live-pill");
  pill.textContent = o.game_running ? "game running" : "game idle";
  pill.classList.toggle("on", !!o.game_running);
  const sys = o.system || {};
  const perf = o.perf || {};
  const m = o.metrics || {};
  const t = o.telemetry || {};
  const sf = o.server_fps || {};
  $("view-overview").innerHTML = `
    <div class="grid">
      <div class="card"><h3>Build</h3><div class="big">${o.version || "—"}</div><div class="muted">${o.branch || ""} · ${o.build || ""} · ${o.channel || ""}</div></div>
      <div class="card"><h3>Last played</h3><div class="big">${localStamp(o.last_played) || "—"}</div><div class="muted" title="${escapeAttr(o.current_shard || "")}">${escapeHTML(o.current_shard_display || o.current_shard || "no shard")}</div></div>
      <div class="card"><h3>Session P&amp;L</h3><div class="big ${((o.session_pnl||{}).profit||0) >= 0 ? "profit" : "loss"}">${auec((o.session_pnl||{}).profit)}</div></div>
      <div class="card"><h3>Mission net</h3><div class="big ${((o.mission_net||0) >= 0) ? "profit" : "loss"}">${o.mission_net == null ? "—" : auec(o.mission_net)}</div><div class="muted">cost ${o.mission_cost || 0} · payout ${o.mission_payout || 0}</div></div>
      <div class="card"><h3>Channel size</h3><div class="big">${gb(o.channel_size_gb)}</div><div class="muted">${o.game_dir || "no game folder"}</div></div>
      <div class="card"><h3>Shader cache</h3><div class="big">${gb(o.shader_cache_gb)}</div><div class="muted">${o.shader_cache_dir || ""}</div></div>
      <div class="card"><h3>Disk free</h3><div class="big">${gb(o.disk_free_gb)}</div></div>
      <div class="card"><h3>Screenshots</h3><div class="big">${o.screenshots || 0}</div></div>
      <div class="card"><h3>Live process</h3><div class="big">${m.game_running ? (m.process_cpu_percent||0).toFixed(0) + "% CPU" : "—"}</div><div class="muted">${m.game_running ? (m.process_ram_mb||0).toFixed(0) + " MB RAM" : "not running"}</div></div>
      <div class="card"><h3>GPU</h3><div class="big">${m.gpu_percent ? m.gpu_percent.toFixed(0) + "%" : (sys.gpu || "—")}</div><div class="muted">${sys.vram_mb ? sys.vram_mb + " MB VRAM" : ""}</div></div>
      <div class="card"><h3>Server FPS</h3><div class="big">${sf.samples && sf.source === "telemetry" ? Number(sf.avg).toFixed(1) : "—"}</div><div class="muted">${fpsLabel(sf)}${t.fps ? " · client " + t.fps.toFixed(0) : ""}</div></div>
      <div class="card"><h3>Telemetry</h3><div class="big telemetry-status">${escapeHTML(telemetryLabel(t))}</div><div class="muted" title="${escapeAttr(t.shard || "")}">${escapeHTML(t.location || shardDisplay(t.shard) || "")}</div></div>
    </div>
    <div class="card" style="margin-top:12px">
      <h3>System</h3>
      <div>${sys.cpu || "—"} · ${sys.cpu_logical || "?"} threads · ${sys.ram_mb || "?"} MB RAM</div>
      <div class="muted">${sys.os || ""} · ${sys.resolution || ""} · GPU ${sys.gpu || "—"}</div>
      <div class="muted">level load ${fmtNum(perf.level_load_sec)}s · PSO ${fmtNum(perf.pso_cache_sec)}s</div>
    </div>`;
}

function fmtNum(n) { return n ? Number(n).toFixed(1) : "—"; }

function showHiddenMap() {
  try { return JSON.parse(sessionStorage.getItem("clog.showHidden") || "{}") || {}; } catch (_) { return {}; }
}
function setShowHidden(key, on) {
  const all = showHiddenMap();
  all[key] = !!on;
  sessionStorage.setItem("clog.showHidden", JSON.stringify(all));
}

function hideDot(key, hidden) {
  return `<button type="button" class="hide-dot${hidden ? " off" : ""}" data-hide="${escapeAttr(key)}" title="Hide or show this line. Hiding is view-only and does not change totals." aria-label="${hidden ? "Show line" : "Hide line"}"></button>`;
}

function historyLine(ev, shardTitle) {
  let text = escapeHTML(ev.text || "");
  if (ev.kind === "trade") {
    text = `${escapeHTML(ev.side || "")} ${ev.qty || 0} · ${escapeHTML(ev.item || ev.text || "")} · ${auec(ev.auec)}`;
  } else if (ev.kind === "shard") {
    text = `<span title="${escapeAttr(shardTitle || "")}">${escapeHTML(ev.text || "")}</span>`;
  }
  return `<div class="nested hist-line${ev.hidden ? " dim" : ""}">${hideDot(ev.key, ev.hidden)}<span>${localStamp(ev.at)} · ${text}</span></div>`;
}

async function renderHistory() {
  const sessions = await api.sessions() || [];
  const events = await api.history() || [];
  const bySession = {};
  for (const ev of events) (bySession[ev.session_id] ||= []).push(ev);
  const days = {};
  for (const s of sessions) {
    const day = localDate(s.started_at);
    (days[day] ||= []).push(s);
  }
  const keys = Object.keys(days).sort().reverse();
  $("view-history").innerHTML = keys.map((day) => {
    const list = days[day];
    let cost = 0, payout = 0, net = 0, known = false;
    for (const s of list) {
      for (const m of s.missions || []) {
        if (m.contract_cost_auec != null) cost += m.contract_cost_auec;
        if (m.payout_auec != null) payout += m.payout_auec;
        if (m.net_auec != null) { net += m.net_auec; known = true; }
      }
    }
    const missionRoll = known ? ` · missions cost ${cost} · payout ${payout} · net ${net}` : "";
    return `<div class="day">
      <div class="day-head" onclick="this.parentNode.classList.toggle('collapsed')"><strong>${day}</strong><span class="muted">${list.length} session(s)${missionRoll}</span></div>
      ${list.map((s) => sessionHTML(s, bySession[s.id] || [])).join("")}
    </div>`;
  }).join("") || `<p class="hint">No sessions yet. Open Settings and set the game folder, or run clog import.</p>`;
  bindHideControls($("view-history"), renderHistory);
}

function sessionHTML(s, events) {
  const ended = s.ended === "crash" ? `<span class="tag crash">crash</span>` : `<span class="tag ok">${s.ended || ""}</span>`;
  const hiddenN = events.filter((ev) => ev.hidden).length;
  const show = !!showHiddenMap()["hist:" + s.id];
  const lines = events.filter((ev) => show || !ev.hidden).map((ev) => historyLine(ev, ev.raw || "")).join("");
  const toggle = hiddenN ? `<button type="button" class="show-hidden" data-show-hidden="hist:${escapeAttr(s.id)}">Show hidden (${hiddenN})</button>` : "";
  return `<div class="session">
    <div class="session-head" onclick="this.nextElementSibling.classList.toggle('hidden')">
      <strong>${formatRange(s.started_at, s.ended_at)}</strong>
      <span>${fmtDur(s.duration_sec)}</span>
      <span class="muted">${s.version || ""} ${s.build || ""}</span>
      ${ended}
      ${toggle}
    </div>
    <div class="session-body">
      ${lines || `<div class="muted">no history lines</div>`}
    </div>
  </div>`;
}

function parserShardKey(sessionID, sh) {
  return `hist:${sessionID}:shard:${sh.joined_at}:${sh.shard}`;
}

function bindHideControls(root, rerender) {
  root.querySelectorAll("[data-hide]").forEach((btn) => {
    btn.onclick = async (e) => {
      e.stopPropagation();
      const hidden = !btn.classList.contains("off");
      await api.setHidden(btn.dataset.hide, hidden);
      rerender();
    };
  });
  root.querySelectorAll("[data-show-hidden]").forEach((btn) => {
    btn.onclick = (e) => {
      e.stopPropagation();
      const key = btn.dataset.showHidden;
      setShowHidden(key, !showHiddenMap()[key]);
      rerender();
    };
  });
}

function profitToggle() {
  const opts = [
    ["session", "By session"],
    ["trade", "By trade"],
  ];
  return `<div class="trades-toolbar">
    <div class="seg">${opts.map(([id, label]) => `<button data-by="${id}" class="${profitView === id ? "active" : ""}">${label}</button>`).join("")}</div>
    <div class="trades-bulk">
      <button type="button" id="collapse-all">Collapse all</button>
      <button type="button" id="expand-all">Expand all</button>
    </div>
  </div>`;
}

const iconCSV = `<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="3" y="2" width="10" height="12" rx="1.5" fill="none" stroke="currentColor"/><path d="M5 6h6M5 8.5h6M5 11h4" stroke="currentColor" fill="none"/></svg>`;
const iconIMG = `<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="3" width="12" height="10" rx="1.5" fill="none" stroke="currentColor"/><circle cx="6" cy="7" r="1.2" fill="currentColor"/><path d="M3.5 11.5 7 8.5l2 1.7 2.2-2.4 1.3 1.5" fill="none" stroke="currentColor"/></svg>`;

function cardActions(idx, withGroup) {
  const groupBtn = withGroup ? `<button class="icon-btn" data-group="${idx}" title="Group commodities" aria-label="Group commodities">G</button>` : "";
  return `<div class="card-actions">
    ${groupBtn}
    <button class="icon-btn" data-copy="csv" data-idx="${idx}" title="Copy CSV" aria-label="Copy CSV">${iconCSV}</button>
    <button class="icon-btn" data-copy="image" data-idx="${idx}" title="Copy image" aria-label="Copy image">${iconIMG}</button>
  </div>`;
}

function locLabel(list) {
  const locs = uniqueLocs(list);
  return locs.length ? locs.join(" · ") : "";
}

function uniqueLocs(list) {
  const seen = new Set();
  const out = [];
  for (const loc of list || []) {
    const name = String(loc || "").trim();
    if (!name || seen.has(name)) continue;
    seen.add(name);
    out.push(name);
  }
  return out;
}

const CARD_PILL_FONT = "12px Segoe UI, sans-serif";
const CARD_PILL_GAP = 6;
const CARD_PILL_ROW = 24;
const CARD_PILL_AFTER = 22;
const CARD_PILL_PAD_X = 8;

function cardExportModel(card) {
  const groups = card.kind === "group" ? [] : (card.groups || []);
  const headerProfit = card.kind === "group" ? (card.profit || 0) : (card.headerProfit ?? card.full?.profit ?? card.profit ?? 0);
  const sections = [{
    title: card.kind === "group" ? (card.title || "") : "",
    commodities: card.commodities || [],
    totals: card,
    totalLabel: card.totalLabel || "Total",
  }];
  for (const group of groups) {
    sections.push({
      title: group.expr || "",
      commodities: group.commodities || [],
      totals: group,
      totalLabel: "Total",
    });
  }
  const sum = (key) => sections.reduce((n, section) => n + (section.totals[key] || 0), 0);
  return {
    headerProfit,
    headerCost: card.kind === "group" ? (card.cost || 0) : (card.full?.cost ?? card.cost ?? 0),
    headerSale: card.kind === "group" ? (card.sale || 0) : (card.full?.sale ?? card.sale ?? 0),
    sections,
    summedCost: sum("cost"),
    summedSale: sum("sale"),
    summedProfit: sum("profit"),
  };
}

function cardPNGMetrics(card) {
  const pad = 20;
  const width = 920;
  const rowH = 26;
  const model = cardExportModel(card);
  const commodities = model.sections[0].commodities;
  const measure = document.createElement("canvas").getContext("2d");
  measure.font = CARD_PILL_FONT;
  const pillStartY = pad + 8 + 22;
  const pillLayout = layoutLocationPills(
    card.locations,
    (loc) => measure.measureText(loc).width,
    pad,
    width,
    pillStartY,
  );
  const sectionRows = model.sections.reduce((n, section) => n + section.commodities.length + 1, 0);
  const groupBlocks = Math.max(0, model.sections.length - 1);
  const height = pad + 28 + 22 + pillLayout.extra + 22 + 28 + sectionRows * rowH + groupBlocks * (22 + 28) + 36 + pad;
  const last = pillLayout.pills[pillLayout.pills.length - 1];
  const lastPillBottom = last ? last.y - 14 + 20 : pillStartY;
  const tableTop = (pillLayout.pills.length ? pillLayout.endY : pillStartY) + 22 + 8 + 18;
  const tableHeight = 8 + 18 + (commodities.length + 1) * rowH;
  const totalY = tableTop + commodities.length * rowH;
  return {
    pad, width, rowH, commodities, pillLayout, height, model,
    lastPillBottom, tableTop, tableHeight, totalY,
  };
}

function layoutLocationPills(locations, measureTextWidth, pad, width, startY) {
  const locs = uniqueLocs(locations);
  const pills = [];
  let y = startY || 0;
  if (!locs.length) return { pills, rows: 0, endY: y, extra: 0 };
  let x = pad;
  let rows = 1;
  for (const loc of locs) {
    const w = Math.ceil(measureTextWidth(loc)) + CARD_PILL_PAD_X * 2;
    if (x + w > width - pad) {
      x = pad;
      y += CARD_PILL_ROW;
      rows += 1;
    }
    pills.push({ text: loc, x, y, w });
    x += w + CARD_PILL_GAP;
  }
  return {
    pills,
    rows,
    endY: y + CARD_PILL_AFTER,
    extra: (rows - 1) * CARD_PILL_ROW + CARD_PILL_AFTER,
  };
}

function locationPills(list) {
  const locs = uniqueLocs(list);
  if (!locs.length) return "";
  return `<div class="loc-pills">${locs.map((loc) => `<span class="loc-pill">${escapeHTML(loc)}</span>`).join("")}</div>`;
}

function rateLabel(n) {
  return Math.round(n || 0).toLocaleString() + " aUEC/h";
}

function tradeCardHeader(opts) {
  const profitClass = opts.profit >= 0 ? "profit" : "loss";
  return `<div class="card-head card-toggle">
      <button type="button" class="chevron" data-collapse="${escapeAttr(opts.key)}" aria-label="${opts.collapsed ? "Expand" : "Collapse"}">${opts.collapsed ? "▸" : "▾"}</button>
      <div class="card-line">
        <span class="card-range">${escapeHTML(opts.range)}</span>
        <span class="card-profit"><span class="profit-label">Profit</span> <button type="button" class="profit-open ${profitClass}" data-split="${opts.splitIdx}" data-full-split="1">${auec(opts.profit)}</button></span>
      </div>
      ${opts.actions}
    </div>
    ${locationPills(opts.locations)}
    <div class="card-line card-summary">${escapeHTML(opts.summary)}</div>`;
}

function cardKey(kind, g) {
  if (kind === "session") return "session:" + (g.session_id || g.day || "");
  return "trade:" + (g.session_id || "") + ":" + (g.started_at || "");
}

function pushTradeCard(card) {
  const idx = tradeCards.length;
  tradeCards.push(card);
  return idx;
}

function groupFormHTML(key, commodities, exprs) {
  if (!groupDraft || groupDraft.key !== key) return "";
  let preview = "";
  try {
    if (groupDraft.text.trim()) preview = previewMatchCount(commodities, groupDraft.text, exprs) + " matches";
  } catch (err) {
    preview = err.message || String(err);
  }
  return `<div class="group-form">
    <input id="group-expr" type="text" value="${escapeAttr(groupDraft.text)}" placeholder="Medical + Food" />
    <span class="muted" id="group-preview">${escapeHTML(preview)}</span>
    <button type="button" id="group-confirm">Group</button>
    <button type="button" id="group-cancel">Cancel</button>
  </div>`;
}

function renderGroupCards(parent, groups) {
  return groups.map((group, gi) => {
    const idx = pushTradeCard({
      kind: "group",
      title: group.expr,
      range: parent.range,
      started_at: parent.started_at,
      ended_at: parent.ended_at,
      locations: parent.locations,
      duration_sec: parent.duration_sec,
      cost: group.cost, sale: group.sale, profit: group.profit, margin: group.margin,
      buy_scu: group.buy_scu, sell_scu: group.sell_scu,
      auec_per_hour: group.auec_per_hour,
      commodities: group.commodities || [],
      summary: `cost ${group.cost} · sale ${group.sale} · profit ${group.profit} · margin ${((group.margin||0)*100).toFixed(1)}% · ${rateLabel(group.auec_per_hour)}`,
      totalLabel: "Total",
    });
    return `<div class="card group-card">
      <div class="card-head">
        <h3>${escapeHTML(group.expr)} · profit <button type="button" class="profit-open ${group.profit>=0?"profit":"loss"}" data-split="${idx}">${auec(group.profit)}</button></h3>
        <div class="card-actions">
          <button class="icon-btn" data-copy="csv" data-idx="${idx}" title="Copy CSV" aria-label="Copy CSV">${iconCSV}</button>
          <button class="icon-btn" data-copy="image" data-idx="${idx}" title="Copy image" aria-label="Copy image">${iconIMG}</button>
          <button class="icon-btn" data-ungroup="${escapeAttr(parent.key)}" data-group-index="${gi}" title="Ungroup" aria-label="Ungroup">✕</button>
        </div>
      </div>
      <div class="muted summary-line">cost ${group.cost} · sale ${group.sale} · profit ${group.profit} · margin ${((group.margin||0)*100).toFixed(1)}% · ${rateLabel(group.auec_per_hour)}</div>
      ${commodityTable(group.commodities, group, "Total")}
    </div>`;
  }).join("");
}

function renderTradeCard(kind, g) {
  const key = cardKey(kind, g);
  const exprs = savedGroups()[key] || [];
  let assigned;
  try {
    assigned = assignGroups(g.commodities || [], exprs, g.duration_sec);
  } catch (err) {
    assigned = assignGroups(g.commodities || [], [], g.duration_sec);
  }
  const mainRows = exprs.length ? assigned.ungrouped.commodities : sortCommodities(g.commodities || [], tradeSort);
  const mainTotals = exprs.length ? assigned.ungrouped : g;
  const idx = pushTradeCard({
    kind,
    key,
    title: kind === "session" ? `${g.day} · ${g.session_id || "session"}` : "Trade run",
    range: `${localStamp(g.started_at)} → ${localStamp(g.ended_at)}`,
    started_at: g.started_at || "",
    ended_at: g.ended_at || "",
    locations: g.locations || [],
    duration_sec: g.duration_sec,
    cost: mainTotals.cost, sale: mainTotals.sale, profit: mainTotals.profit, margin: mainTotals.margin,
    buy_scu: mainTotals.buy_scu, sell_scu: mainTotals.sell_scu,
    auec_per_hour: mainTotals.auec_per_hour,
    commodities: mainRows,
    totalLabel: exprs.length ? "Ungrouped total" : "Total",
    groups: exprs.length ? assigned.groups : [],
  });
  const collapsed = !!collapsedCards()[key];
  const range = `${localStamp(g.started_at)} → ${localStamp(g.ended_at)}`;
  const summary = `${kind === "trade" ? "span" : "duration"} ${fmtDur(g.duration_sec)} · cost ${g.cost} · sale ${g.sale} · margin ${((g.margin||0)*100).toFixed(1)}% · ${rateLabel(g.auec_per_hour)}`;
  tradeCards[idx].title = range;
  tradeCards[idx].range = range;
  tradeCards[idx].summary = summary;
  tradeCards[idx].headerProfit = g.profit;
  tradeCards[idx].full = { cost: g.cost, sale: g.sale, profit: g.profit, title: range };
  return `<div class="card trade-card${collapsed ? " collapsed" : ""}" data-card-key="${escapeAttr(key)}" style="margin-bottom:12px">
    ${tradeCardHeader({ key, collapsed, range, profit: g.profit, splitIdx: idx, locations: g.locations, summary, actions: cardActions(idx, true) })}
    ${groupFormHTML(key, g.commodities || [], exprs)}
    <div class="card-detail">
      ${kind === "session" ? sessionContractRows(g.session_id, (tradeSource && tradeSource.trades) || []) : ""}
      ${commodityTable(mainRows, mainTotals, exprs.length ? "Ungrouped total" : "Total")}
      ${renderGroupCards({ key, range: `${localStamp(g.started_at)} → ${localStamp(g.ended_at)}`, started_at: g.started_at || "", ended_at: g.ended_at || "", locations: g.locations || [], duration_sec: g.duration_sec }, assigned.groups)}
    </div>
  </div>`;
}

async function renderTrades() {
  const data = await api.trades();
  const rows = data.trades || [];
  const sessions = data.pnl_by_session || [];
  const runs = data.pnl_runs || [];
  tradeSource = { sessions, runs, trades: rows };
  tradeCards = [];
  const body = profitView !== "trade"
    ? sessions.map((g) => renderTradeCard("session", g)).join("")
    : runs.map((g) => renderTradeCard("trade", g)).join("");
  $("view-trades").innerHTML = `
    ${profitToggle()}
    ${body || `<p class="hint">No trades yet.</p>`}
    <div class="card"><h3>All trades</h3>
      <table><thead><tr><th>Time</th><th>Side</th><th>Commodity</th><th class="num">SCU</th><th class="num">aUEC</th><th>Location</th></tr></thead>
      <tbody>${rows.map((t) => tradeRowHTML(t)).join("")}</tbody></table>
    </div>`;
  $("view-trades").querySelectorAll(".seg button").forEach((b) => {
    b.onclick = () => {
      profitView = b.dataset.by;
      localStorage.setItem("clog.profitView", profitView);
      renderTrades();
    };
  });
  $("collapse-all").onclick = () => {
    document.querySelectorAll("#view-trades .trade-card[data-card-key]").forEach((el) => setCollapsed(el.dataset.cardKey, true));
    renderTrades();
  };
  $("expand-all").onclick = () => {
    sessionStorage.setItem("clog.collapsedCards", "{}");
    renderTrades();
  };
  $("view-trades").querySelectorAll("[data-contract]").forEach((btn) => {
    btn.onclick = async (e) => {
      e.stopPropagation();
      await api.setContract(btn.dataset.contract, btn.dataset.kind, false);
      renderTrades();
    };
  });
  $("view-trades").querySelectorAll("[data-copy]").forEach((b) => {
    b.onclick = (e) => { e.stopPropagation(); copyCard(Number(b.dataset.idx), b.dataset.copy); };
  });
  $("view-trades").querySelectorAll("[data-split]").forEach((b) => {
    b.onclick = (e) => { e.stopPropagation(); openSplit(Number(b.dataset.split), b); };
  });
  $("view-trades").querySelectorAll("[data-collapse]").forEach((b) => {
    b.onclick = (e) => {
      e.stopPropagation();
      const key = b.dataset.collapse;
      setCollapsed(key, !collapsedCards()[key]);
      renderTrades();
    };
  });
  $("view-trades").querySelectorAll(".card-toggle").forEach((head) => {
    head.onclick = (e) => {
      if (e.target.closest("button")) return;
      const card = head.closest("[data-card-key]");
      if (!card) return;
      setCollapsed(card.dataset.cardKey, !collapsedCards()[card.dataset.cardKey]);
      renderTrades();
    };
  });
  $("view-trades").querySelectorAll("button[data-sort]").forEach((btn) => {
    btn.onclick = () => {
      const key = btn.dataset.sort;
      if (tradeSort.key === key) tradeSort = { key, desc: !tradeSort.desc };
      else tradeSort = { key, desc: false };
      saveTradeSort();
      renderTrades();
    };
  });
  $("view-trades").querySelectorAll("[data-group]").forEach((b) => {
    b.onclick = async (e) => {
      e.stopPropagation();
      const card = tradeCards[Number(b.dataset.group)];
      groupDraft = { key: card.key, text: "" };
      setCollapsed(card.key, false);
      await renderTrades();
      const input = $("group-expr");
      if (input) input.focus();
    };
  });
  const expr = $("group-expr");
  if (expr) {
    expr.oninput = () => {
      groupDraft.text = expr.value;
      const card = document.querySelector(`[data-card-key="${CSS.escape(groupDraft.key)}"]`);
      const preview = $("group-preview");
      if (!preview) return;
      try {
        preview.textContent = expr.value.trim() ? previewMatchCount(currentCardCommodities(groupDraft.key), expr.value, savedGroups()[groupDraft.key] || []) + " matches" : "";
      } catch (err) {
        preview.textContent = err.message || String(err);
      }
    };
    $("group-confirm").onclick = () => confirmGroup();
    $("group-cancel").onclick = () => { groupDraft = null; renderTrades(); };
    expr.onkeydown = (e) => {
      if (e.key === "Enter") confirmGroup();
      if (e.key === "Escape") { groupDraft = null; renderTrades(); }
    };
  }
  $("view-trades").querySelectorAll("[data-ungroup]").forEach((b) => {
    b.onclick = () => {
      const key = b.dataset.ungroup;
      const exprs = (savedGroups()[key] || []).slice();
      exprs.splice(Number(b.dataset.groupIndex), 1);
      setSavedGroups(key, exprs);
      renderTrades();
    };
  });
  wrapTables($("view-trades"));
}

let tradeSource = { sessions: [], runs: [] };

function currentCardCommodities(key) {
  const session = (tradeSource.sessions || []).find((g) => cardKey("session", g) === key);
  if (session) return session.commodities || [];
  const run = (tradeSource.runs || []).find((g) => cardKey("trade", g) === key);
  return run ? (run.commodities || []) : [];
}

function confirmGroup() {
  if (!groupDraft) return;
  const text = (groupDraft.text || "").trim();
  try {
    parseGroupExpr(text);
  } catch (err) {
    toast(err.message || String(err));
    return;
  }
  const exprs = (savedGroups()[groupDraft.key] || []).slice();
  exprs.push(text);
  setSavedGroups(groupDraft.key, exprs);
  groupDraft = null;
  renderTrades();
}

function rat(n, d = 1n) {
  n = BigInt(n); d = BigInt(d);
  if (d < 0n) { n = -n; d = -d; }
  const g = gcd(n < 0n ? -n : n, d);
  return { n: n / g, d: d / g };
}
function gcd(a, b) { while (b) { const t = a % b; a = b; b = t; } return a || 1n; }
function ratAdd(a, b) { return rat(a.n * b.d + b.n * a.d, a.d * b.d); }
function ratSub(a, b) { return rat(a.n * b.d - b.n * a.d, a.d * b.d); }
function ratMul(a, b) { return rat(a.n * b.n, a.d * b.d); }
function ratDiv(a, b) { return rat(a.n * b.d, a.d * b.n); }
function ratFloor(a) {
  if (a.n <= 0n) return 0;
  return Number(a.n / a.d);
}
function parseDecimalRat(raw) {
  const s = String(raw || "").trim();
  if (!/^[-+]?\d+(\.\d+)?$/.test(s)) throw new Error("Invalid number");
  const neg = s.startsWith("-");
  const body = s.replace(/^[-+]/, "");
  const [whole, frac = ""] = body.split(".");
  const n = BigInt(whole + frac) * (neg ? -1n : 1n);
  const d = 10n ** BigInt(frac.length);
  return rat(n, d);
}

function parseOpJS(raw) {
  let s = String(raw || "").trim().replace(/,/g, "").replace(/ /g, "");
  if (!s) return { percent: false, value: rat(0) };
  if (s.endsWith("%")) {
    const n = parseDecimalRat(s.slice(0, -1));
    if (n.n < 0n) throw new Error("Invalid operational share");
    return { percent: true, value: n };
  }
  let mult = 1n;
  if (/k$/i.test(s)) { mult = 1000n; s = s.slice(0, -1); }
  const n = parseDecimalRat(s);
  if (n.n < 0n) throw new Error("Invalid operational share");
  return { percent: false, value: ratMul(n, rat(mult)) };
}

function parseUnrecorded(raw) {
  const s = String(raw ?? "").trim();
  if (!s) return 0;
  if (s.includes("%")) throw new Error("Unrecorded costs must be an aUEC amount, not a percent");
  try {
    const parsed = parseOpJS(s);
    return ratFloor(parsed.value);
  } catch (_) {
    throw new Error("Invalid unrecorded costs");
  }
}

function computeSplit(input) {
  const waysNum = Number(input.ways);
  if (!Number.isInteger(waysNum) || waysNum < 1) throw new Error("Split ways must be an integer of at least 1");
  const ways = waysNum;
  const unrecorded = parseUnrecorded(input.unrecorded);
  const purchases = Number(input.purchases) || 0;
  const sales = Number(input.sales) || 0;
  const adjusted = purchases + unrecorded;
  const profit = sales - adjusted;
  const op = parseOpJS(input.op);
  let opAmount = op.percent ? ratDiv(ratMul(rat(profit), op.value), rat(100)) : op.value;
  if (opAmount.n < 0n) opAmount = rat(0);
  let net = ratSub(rat(profit), opAmount);
  if (net.n < 0n) net = rat(0);
  const out = {
    adjusted, profit, opAmount: ratFloor(opAmount), net: ratFloor(net), ways,
    fee: !!input.fee, perShare: 0, feePer: 0, totalFee: 0, note: "",
  };
  if (profit <= 0 || net.n <= 0n) {
    out.note = "No profit to split.";
    return out;
  }
  let share = ratDiv(net, rat(ways));
  if (input.fee && ways > 1) {
    const denom = 200 + 201 * (ways - 1);
    share = ratDiv(ratMul(net, rat(200)), rat(denom));
    const fee = ratDiv(share, rat(200));
    out.feePer = ratFloor(fee);
    out.totalFee = ratFloor(ratMul(fee, rat(ways - 1)));
  }
  out.perShare = ratFloor(share);
  return out;
}

function splitPrefs() {
  return {
    ways: localStorage.getItem("clog.split.ways") || "1",
    op: localStorage.getItem("clog.split.op") || "",
    fee: localStorage.getItem("clog.split.fee") === "1",
    unrecorded: localStorage.getItem("clog.split.unrecorded") || "0",
  };
}

function saveSplitPrefs() {
  localStorage.setItem("clog.split.ways", $("split-ways").value || "1");
  localStorage.setItem("clog.split.op", $("split-op").value || "");
  localStorage.setItem("clog.split.fee", $("split-fee").checked ? "1" : "0");
  localStorage.setItem("clog.split.unrecorded", $("split-unrecorded").value || "0");
}

let splitCard = null;
let splitReturnFocus = null;

function openSplit(idx, opener) {
  const card = tradeCards[idx];
  if (!card) return;
  splitCard = card.full ? { ...card, ...card.full } : card;
  splitReturnFocus = opener || document.activeElement;
  const prefs = splitPrefs();
  $("split-source").textContent = `${splitCard.title} · purchases ${splitCard.cost} · sales ${splitCard.sale} · profit ${splitCard.profit}`;
  $("split-unrecorded").value = prefs.unrecorded;
  $("split-op").value = prefs.op;
  $("split-ways").value = prefs.ways;
  $("split-fee").checked = prefs.fee;
  const dialog = $("split");
  if (!dialog.open) dialog.showModal();
  renderSplit();
  $("split-unrecorded").focus();
}

function closeSplit() {
  const dialog = $("split");
  if (dialog.open) dialog.close();
  splitCard = null;
  if (splitReturnFocus && typeof splitReturnFocus.focus === "function") splitReturnFocus.focus();
  splitReturnFocus = null;
}

function renderSplit() {
  if (!splitCard) return;
  let res;
  try {
    res = computeSplit({
      purchases: splitCard.cost,
      sales: splitCard.sale,
      unrecorded: $("split-unrecorded").value,
      op: $("split-op").value,
      ways: $("split-ways").value,
      fee: $("split-fee").checked,
    });
  } catch (err) {
    $("split-breakdown").innerHTML = "";
    $("split-share").textContent = "—";
    $("split-note").textContent = err.message || String(err);
    $("split-note").classList.add("error");
    $("split-copy").dataset.amount = "";
    $("split-copy").disabled = true;
    return;
  }
  $("split-note").classList.remove("error");
  $("split-copy").disabled = false;
  const unrecorded = parseUnrecorded($("split-unrecorded").value);
  const rows = [
    ["Purchases", splitCard.cost],
    ["Unrecorded costs", unrecorded ? -unrecorded : 0],
    ["Adjusted purchases", res.adjusted],
    ["Profit", res.profit],
    ["Operational share", res.opAmount],
    ["Net", res.net],
  ];
  if (res.fee && res.ways > 1) {
    rows.push(["Fee per transfer", res.feePer], ["Total fee", res.totalFee]);
  }
  $("split-breakdown").innerHTML = rows.map(([k, v]) => {
    const n = Number(v);
    const shown = n < 0 ? "-" + Math.abs(n).toLocaleString() : n.toLocaleString();
    return `<div><dt>${k}</dt><dd>${shown} aUEC</dd></div>`;
  }).join("");
  $("split-share").textContent = res.perShare.toLocaleString() + " aUEC per share";
  $("split-note").textContent = res.note || "";
  $("split-copy").dataset.amount = String(res.perShare);
}

async function copyPerShare() {
  if ($("split-copy").disabled) return;
  const amount = $("split-copy").dataset.amount;
  if (amount === "" || amount == null) return;
  try {
    await copyText(amount);
    toast("Copied");
    closeSplit();
  } catch (err) {
    $("split-note").textContent = err.message || String(err);
  }
}

function sortMark(key) {
  if (tradeSort.key !== key) return "";
  return tradeSort.desc ? " ▼" : " ▲";
}

function ariaSort(key) {
  if (tradeSort.key !== key) return "none";
  return tradeSort.desc ? "descending" : "ascending";
}

function commodityTable(list, totals, totalLabel) {
  const cols = [
    ["commodity", "Commodity"], ["buy_scu", "Buy SCU"], ["cost", "Cost"], ["sell_scu", "Sell SCU"],
    ["sale", "Sale"], ["profit", "Profit"], ["margin", "Margin"], ["profit_per_scu", "/SCU"], ["auec_per_hour", "aUEC/h"],
  ];
  const head = cols.map(([key, label]) => `<th class="${key === "commodity" ? "" : "num"} sortable" aria-sort="${ariaSort(key)}"><button type="button" class="sort-btn" data-sort="${key}">${label}${sortMark(key)}</button></th>`).join("");
  const rows = (list || []).map((c) => `<tr>
        <td>${escapeHTML(c.commodity)}</td><td class="num">${c.buy_scu}</td><td class="num">${c.cost}</td>
        <td class="num">${c.sell_scu}</td><td class="num">${c.sale}</td><td class="num">${c.profit}</td>
        <td class="num">${((c.margin||0)*100).toFixed(1)}%</td><td class="num">${Math.round(c.profit_per_scu||0)}</td>
        <td class="num">${Math.round(c.auec_per_hour||0)}</td>
      </tr>`).join("");
  const tot = totals ? `<tr class="total-row">
        <td>${escapeHTML(totalLabel || "Total")}</td><td class="num">${totals.buy_scu || 0}</td><td class="num">${totals.cost || 0}</td>
        <td class="num">${totals.sell_scu || 0}</td><td class="num">${totals.sale || 0}</td><td class="num">${totals.profit || 0}</td>
        <td class="num">${((totals.margin||0)*100).toFixed(1)}%</td><td></td>
        <td class="num">${Math.round(totals.auec_per_hour||0)}</td>
      </tr>` : "";
  return `<table><thead><tr>${head}</tr></thead>
      <tbody>${rows}${tot}</tbody></table>`;
}

function csvEscape(v) {
  const s = String(v ?? "");
  if (/[",\n]/.test(s)) return `"${s.replace(/"/g, '""')}"`;
  return s;
}

function cardCSV(card) {
  const header = ["started_at", "ended_at", "commodity", "buy_scu", "cost", "sell_scu", "sale", "profit", "margin", "profit_per_scu", "auec_per_hour"];
  const lines = [header.join(",")];
  for (const c of card.commodities || []) {
    lines.push([
      card.started_at, card.ended_at, c.commodity, c.buy_scu, c.cost, c.sell_scu, c.sale, c.profit, c.margin, c.profit_per_scu, c.auec_per_hour,
    ].map(csvEscape).join(","));
  }
  lines.push([
    card.started_at, card.ended_at, "total", card.buy_scu || 0, card.cost || 0, card.sell_scu || 0, card.sale || 0, card.profit || 0, card.margin || 0, "", card.auec_per_hour || 0,
  ].map(csvEscape).join(","));
  return lines.join("\n") + "\n";
}

async function copyCard(idx, kind) {
  const card = tradeCards[idx];
  if (!card) return;
  try {
    if (kind === "csv") {
      await copyText(cardCSV(card));
      toast("Copied");
      return;
    }
    const blob = await renderCardPNG(card);
    await copyImage(blob, card);
  } catch (err) {
    toast(err.message || String(err));
  }
}

async function copyText(text) {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      return;
    }
  } catch (_) {}
  if (native) {
    await Desktop().CopyText(text);
    return;
  }
  throw new Error("Clipboard unavailable");
}

async function copyImage(blob, card) {
  try {
    if (navigator.clipboard && window.ClipboardItem) {
      await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
      toast("Copied");
      return;
    }
  } catch (_) {}
  if (native) {
    try {
      await Desktop().CopyImagePNG(await blobToB64(blob));
      toast("Copied");
      return;
    } catch (_) {}
  }
  toast("Clipboard unavailable", {
    label: "Save PNG",
    action: () => savePNG(blob, card),
  });
}

async function savePNG(blob, card) {
  const name = (card.kind === "trade" ? "trade-run" : "session") + ".png";
  if (native) {
    await Desktop().SavePNG(await blobToB64(blob), name);
    toast("Saved");
    return;
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  URL.revokeObjectURL(a.href);
}

function blobToB64(blob) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result || ""));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(blob);
  });
}

function toast(msg, extra) {
  const el = $("toast");
  el.innerHTML = "";
  const span = document.createElement("span");
  span.textContent = msg;
  el.appendChild(span);
  if (extra && extra.label) {
    const btn = document.createElement("button");
    btn.textContent = extra.label;
    btn.onclick = () => { el.classList.add("hidden"); extra.action(); };
    el.appendChild(btn);
  }
  el.classList.remove("hidden");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), extra ? 6000 : 1600);
}

async function renderCardPNG(card) {
  const scale = 2;
  const metrics = cardPNGMetrics(card);
  const pad = metrics.pad;
  const width = metrics.width;
  const rowH = metrics.rowH;
  const model = metrics.model;
  const commodities = metrics.commodities;
  const pillLayout = metrics.pillLayout;
  const height = metrics.height;
  renderCardPNG.sizeLayout = pillLayout;
  renderCardPNG.metrics = metrics;
  const canvas = document.createElement("canvas");
  canvas.width = width * scale;
  canvas.height = height * scale;
  const ctx = canvas.getContext("2d");
  ctx.scale(scale, scale);
  ctx.fillStyle = "#0e1014";
  ctx.fillRect(0, 0, width, height);
  ctx.fillStyle = "#161a21";
  roundRect(ctx, 8, 8, width - 16, height - 16, 10);
  ctx.fill();
  ctx.strokeStyle = "#2a3340";
  ctx.stroke();

  let y = pad + 8;
  ctx.font = "600 12px Segoe UI, sans-serif";
  ctx.fillStyle = "#8b98a8";
  const heading = card.kind === "group" ? String(card.title || "") : String(card.range || "");
  ctx.fillText(heading.toUpperCase(), pad, y);
  const profitText = Math.round(model.headerProfit || 0).toLocaleString() + " AUEC";
  const profitLabel = "PROFIT";
  ctx.font = "600 12px Segoe UI, sans-serif";
  const profitW = ctx.measureText(profitText).width;
  const labelW = ctx.measureText(profitLabel).width;
  const profitX = width - pad - profitW;
  ctx.fillStyle = "#8b98a8";
  ctx.fillText(profitLabel, profitX - 8 - labelW, y);
  ctx.fillStyle = (model.headerProfit || 0) >= 0 ? "#7ad0a8" : "#e07070";
  ctx.fillText(profitText, profitX, y);
  y += 22;
  const drawnPills = [];
  if (pillLayout.pills.length) {
    ctx.font = CARD_PILL_FONT;
    for (const pill of pillLayout.pills) {
      ctx.fillStyle = "#1d2833";
      roundRect(ctx, pill.x, pill.y - 14, pill.w, 20, 10);
      ctx.fill();
      ctx.strokeStyle = "#2a3340";
      ctx.stroke();
      ctx.fillStyle = "#e6edf5";
      ctx.fillText(pill.text, pill.x + CARD_PILL_PAD_X, pill.y);
      drawnPills.push({ text: pill.text, x: pill.x, y: pill.y, w: pill.w });
    }
    y = pillLayout.endY;
  }
  renderCardPNG.drawLayout = { pills: drawnPills, rows: pillLayout.rows, endY: pillLayout.pills.length ? y : pillLayout.endY, extra: pillLayout.extra };
  ctx.fillStyle = "#8b98a8";
  ctx.font = "600 12px Segoe UI, sans-serif";
  const summary = String(card.summary || `duration ${fmtDur(card.duration_sec)} · cost ${card.cost} · sale ${card.sale} · margin ${((card.margin || 0) * 100).toFixed(1)}% · ${Math.round(card.auec_per_hour || 0)} aUEC/h`).toUpperCase();
  ctx.fillText(summary, pad, y);
  y += 22;

  const cols = [
    ["Commodity", 0], ["Buy SCU", 150], ["Cost", 230], ["Sell SCU", 320],
    ["Sale", 410], ["Profit", 500], ["Margin", 590], ["/SCU", 670], ["aUEC/h", 760],
  ];
  ctx.fillStyle = "#8b98a8";
  ctx.font = "600 11px Segoe UI, sans-serif";
  cols.forEach(([label, x]) => ctx.fillText(label.toUpperCase(), pad + x, y));
  y += 8;
  ctx.strokeStyle = "#2a3340";
  ctx.beginPath();
  ctx.moveTo(pad, y);
  ctx.lineTo(width - pad, y);
  ctx.stroke();
  y += 18;
  ctx.font = "13px Segoe UI, sans-serif";
  const drawRow = (vals, color) => {
    ctx.fillStyle = color;
    vals.forEach((v, i) => ctx.fillText(String(v), pad + cols[i][1], y));
    y += rowH;
  };
  const drawSection = (section) => {
    for (const c of section.commodities) {
      drawRow([
        c.commodity, c.buy_scu, c.cost, c.sell_scu, c.sale, c.profit,
        ((c.margin || 0) * 100).toFixed(1) + "%", Math.round(c.profit_per_scu || 0), Math.round(c.auec_per_hour || 0),
      ], "#e6edf5");
    }
    const totals = section.totals || {};
    drawRow([
      section.totalLabel || "Total", totals.buy_scu || 0, totals.cost || 0, totals.sell_scu || 0, totals.sale || 0, totals.profit || 0,
      ((totals.margin || 0) * 100).toFixed(1) + "%", "", Math.round(totals.auec_per_hour || 0),
    ], "#7ad0a8");
  };
  drawSection(model.sections[0]);
  for (const section of model.sections.slice(1)) {
    y += 8;
    ctx.fillStyle = "#8b98a8";
    ctx.font = "600 12px Segoe UI, sans-serif";
    ctx.fillText(String(section.title || "").toUpperCase(), pad, y);
    y += 22;
    ctx.fillStyle = "#8b98a8";
    ctx.font = "600 11px Segoe UI, sans-serif";
    cols.forEach(([label, x]) => ctx.fillText(label.toUpperCase(), pad + x, y));
    y += 8;
    ctx.strokeStyle = "#2a3340";
    ctx.beginPath();
    ctx.moveTo(pad, y);
    ctx.lineTo(width - pad, y);
    ctx.stroke();
    y += 18;
    ctx.font = "13px Segoe UI, sans-serif";
    drawSection(section);
  }

  ctx.fillStyle = "#8b98a8";
  ctx.font = "12px Segoe UI, sans-serif";
  ctx.fillText("Citizen Log", pad, height - 18);

  return await new Promise((resolve, reject) => {
    canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error("PNG render failed")), "image/png");
  });
}

function roundRect(ctx, x, y, w, h, r) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function tradeRowHTML(t) {
  if (t.virtual) {
    const kind = t.kind === "payout" ? "payout" : "cost";
    return `<tr><td>${localStamp(t.at) || t.local_at}</td><td>${t.side}</td><td><span class="tag">CONTRACT</span> ${escapeHTML(t.location || t.commodity)} · ${kind}</td><td class="num">${t.scu || ""}</td><td class="num">${t.auec}</td><td><button type="button" class="icon-btn" data-contract="${escapeAttr(t.mission_id)}" data-kind="${kind}" aria-label="Remove contract ${kind} from P&L">−</button></td></tr>`;
  }
  return `<tr><td>${localStamp(t.at) || t.local_at}</td><td>${t.side}</td><td>${escapeHTML(t.commodity)}</td><td class="num">${t.scu}</td><td class="num">${t.auec}</td><td>${escapeHTML(t.location||"")}</td></tr>`;
}

function sessionContractRows(sessionID, rows) {
  const mine = (rows || []).filter((t) => t.virtual && t.session_id === sessionID);
  if (!mine.length) return "";
  return `<div class="contract-rows">${mine.map((t) => `<div class="nested"><span class="tag">CONTRACT</span> ${escapeHTML(t.location || "")} · ${t.kind || ""} · ${auec(t.auec)} <button type="button" class="icon-btn" data-contract="${escapeAttr(t.mission_id)}" data-kind="${t.kind || "cost"}" aria-label="Remove contract entry from P&L">−</button></div>`).join("")}</div>`;
}

function sourceHint(source, mismatch) {
  const bits = [];
  if (source && source !== "api" && source !== "no api") bits.push(source);
  if (mismatch) bits.push("mismatch");
  if (!bits.length) return "";
  return ` <span class="muted">${escapeHTML(bits.join(" · "))}</span>`;
}

function missionAmt(n, source, mismatch) {
  if (n == null) return source === "ambiguous" ? "ambiguous" : "—";
  return `${Number(n).toLocaleString()}${sourceHint(source, mismatch)}`;
}

function missionMoney(m) {
  const bits = [];
  if (m.contract_cost_auec != null) bits.push("cost " + auec(m.contract_cost_auec));
  if (m.payout_auec != null) bits.push("payout " + auec(m.payout_auec));
  if (m.net_auec != null) bits.push("net " + auec(m.net_auec));
  return bits.length ? "· " + bits.join(" · ") : "";
}

function knownAmount(n, source) {
  return n != null && source !== "ambiguous" && source !== "no api" && source !== "";
}

function hasAcceptance(m) {
  const at = m.accepted_at || "";
  return at !== "" && !String(at).startsWith("0001-");
}

function costEditable(m) {
  if (!hasAcceptance(m)) return false;
  return m.contract_cost_auec == null || m.cost_source === "ambiguous" || m.cost_source === "no api" || m.cost_source === "manual" || !m.cost_source;
}

function parseCostInput(raw) {
  const cleaned = String(raw || "").replace(/,/g, "").trim();
  if (!/^\d+$/.test(cleaned)) return null;
  return Number(cleaned);
}

function costCellHTML(m) {
  if (!costEditable(m)) return missionAmt(m.contract_cost_auec, m.cost_source);
  const label = m.contract_cost_auec == null ? (m.cost_source === "ambiguous" ? "ambiguous" : "—") : Number(m.contract_cost_auec).toLocaleString();
  const hint = m.contract_cost_auec == null && m.cost_source === "ambiguous" ? "" : sourceHint(m.cost_source, false);
  return `<button type="button" class="cost-edit" data-cost-edit="${escapeAttr(m.id)}" data-manual="${m.cost_source === "manual" ? "1" : "0"}" data-amount="${m.contract_cost_auec == null ? "" : m.contract_cost_auec}" aria-label="Edit contract cost">${label}</button>${hint}`;
}

function openCostEditor(btn) {
  const cell = btn.closest("td");
  const id = btn.dataset.costEdit;
  const manual = btn.dataset.manual === "1";
  const current = btn.dataset.amount || "";
  cell.innerHTML = `<span class="cost-editor">
    <input type="text" inputmode="numeric" class="cost-input" aria-label="Contract cost in aUEC" value="${escapeAttr(current)}" />
    <button type="button" class="icon-btn cost-save" aria-label="Save contract cost">✓</button>
    ${manual ? `<button type="button" class="icon-btn cost-clear" aria-label="Clear manual contract cost">↺</button>` : ""}
  </span>`;
  const input = cell.querySelector(".cost-input");
  const save = async () => {
    const amount = parseCostInput(input.value);
    if (amount == null) {
      input.focus();
      return;
    }
    await api.setManualCost(id, amount);
    renderMissions();
  };
  cell.querySelector(".cost-save").onclick = (e) => { e.stopPropagation(); save(); };
  const clear = cell.querySelector(".cost-clear");
  if (clear) {
    clear.onclick = async (e) => {
      e.stopPropagation();
      await api.clearManualCost(id);
      renderMissions();
    };
  }
  input.onkeydown = (e) => {
    if (e.key === "Enter") { e.preventDefault(); save(); }
    if (e.key === "Escape") { e.preventDefault(); renderMissions(); }
  };
  input.focus();
  input.select();
}

let missionSort = { key: "", desc: false };

function sortMissionRows(rows) {
  if (!missionSort.key) return rows;
  const key = missionSort.key;
  const desc = missionSort.desc;
  return rows.slice().sort((a, b) => {
    const miss = (m) => {
      if (key === "cost") return m.contract_cost_auec == null;
      if (key === "payout") return m.payout_auec == null;
      if (key === "net") return m.net_auec == null;
      return false;
    };
    const am = miss(a), bm = miss(b);
    if (am !== bm) return am ? 1 : -1;
    if (am && bm) return String(a.id).localeCompare(String(b.id));
    let cmp = 0;
    if (key === "cost") cmp = a.contract_cost_auec - b.contract_cost_auec;
    else if (key === "payout") cmp = a.payout_auec - b.payout_auec;
    else if (key === "net") cmp = a.net_auec - b.net_auec;
    else cmp = String(a[key] || "").localeCompare(String(b[key] || ""));
    return desc ? -cmp : cmp;
  });
}

function missionSubtotal(rows) {
  let cost = 0, payout = 0, net = 0, nc = false, np = false, nn = false;
  for (const m of rows) {
    if (m.contract_cost_auec != null) { cost += m.contract_cost_auec; nc = true; }
    if (m.payout_auec != null) { payout += m.payout_auec; np = true; }
    if (m.net_auec != null) { net += m.net_auec; nn = true; }
  }
  return `cost ${nc ? cost : "—"} · payout ${np ? payout : "—"} · net ${nn ? net : "—"}`;
}

async function renderMissions() {
  let rows = await api.missions() || [];
  const sessions = await api.sessions() || [];
  const sessionEnd = {};
  for (const s of sessions) sessionEnd[s.id] = s.ended_at || "";
  const cols = [["accepted", "Accepted"], ["status", "Status"], ["cost", "Cost"], ["payout", "Payout"], ["net", "Net"], ["title", "Title"]];
  const groups = [];
  const index = {};
  for (const m of rows) {
    if (index[m.session_id] == null) {
      index[m.session_id] = groups.length;
      groups.push({ id: m.session_id, day: m.day, rows: [] });
    }
    groups[index[m.session_id]].rows.push(m);
  }
  const head = cols.map(([key, label]) => `<th class="sortable${key === "accepted" ? " when-col" : ""}" aria-sort="${missionSort.key === key ? (missionSort.desc ? "descending" : "ascending") : "none"}"><button type="button" class="sort-btn" data-msort="${key}">${label}${missionSort.key === key ? (missionSort.desc ? " ▼" : " ▲") : ""}</button></th>`).join("");
  const cards = groups.map((g) => {
    const key = "mission:" + g.id;
    const collapsed = !!collapsedCards()[key];
    const hiddenN = g.rows.filter((m) => m.hidden).length;
    const show = !!showHiddenMap()[key];
    const visible = sortMissionRows(g.rows.filter((m) => show || !m.hidden));
    const body = visible.map((m) => {
      const costBtn = knownAmount(m.contract_cost_auec, m.cost_source) ? `<button type="button" class="pnl-btn" data-contract="${escapeAttr(m.id)}" data-kind="cost" data-add="${m.cost_in_pnl ? "0" : "1"}" aria-label="${m.cost_in_pnl ? "Remove contract cost from P&L" : "Add contract cost to P&L"}">${m.cost_in_pnl ? "−" : "+"}</button>` : "";
      const payBtn = knownAmount(m.payout_auec, m.payout_source) ? `<button type="button" class="pnl-btn" data-contract="${escapeAttr(m.id)}" data-kind="payout" data-add="${m.payout_in_pnl ? "0" : "1"}" aria-label="${m.payout_in_pnl ? "Remove contract payout from P&L" : "Add contract payout to P&L"}">${m.payout_in_pnl ? "−" : "+"}</button>` : "";
      const start = localStamp(m.accepted_at) || m.local_at;
      const done = m.ended_at && !String(m.ended_at).startsWith("0001-") ? `–${localTime(m.ended_at)}` : "";
      return `<tr class="${m.hidden ? "dim" : ""}"><td>${hideDot("mission:" + m.session_id + ":" + m.id, m.hidden)}</td><td class="when-cell">${start}${done}</td><td>${m.status}</td><td class="money-cell">${costCellHTML(m)}${costBtn}</td><td class="money-cell">${missionAmt(m.payout_auec, m.payout_source, m.payout_mismatch)}${payBtn}</td><td class="money-cell">${missionAmt(m.net_auec, "")}</td><td class="mission-title" title="${escapeAttr(m.title)}">${escapeHTML(m.title)}</td></tr>`;
    }).join("");
    const toggle = hiddenN ? `<button type="button" class="show-hidden" data-show-hidden="${escapeAttr(key)}">Show hidden (${hiddenN})</button>` : "";
    const range = missionSessionRange(g.rows, sessionEnd[g.id]) || (g.day || "");
    return `<div class="card trade-card mission-card${collapsed ? " collapsed" : ""}" data-card-key="${escapeAttr(key)}">
      <div class="session-head card-toggle"><strong>${escapeHTML(range)}</strong><span class="muted" title="${escapeAttr(g.id)}">${missionSubtotal(g.rows)}</span>${toggle}</div>
      <div class="card-detail"><table class="mission-table"><thead><tr><th></th>${head}</tr></thead><tbody>${body}</tbody></table></div>
    </div>`;
  }).join("");
  $("view-missions").innerHTML = `<div class="trades-toolbar"><span></span><div class="trades-bulk"><button type="button" id="mission-collapse-all">Collapse all</button><button type="button" id="mission-expand-all">Expand all</button></div></div>${cards || `<p class="hint">No missions yet.</p>`}`;
  sizeMissionWhenColumn($("view-missions"));
  $("mission-collapse-all").onclick = () => {
    groups.forEach((g) => setCollapsed("mission:" + g.id, true));
    renderMissions();
  };
  $("mission-expand-all").onclick = () => {
    groups.forEach((g) => setCollapsed("mission:" + g.id, false));
    renderMissions();
  };
  $("view-missions").querySelectorAll(".card-toggle").forEach((headEl) => {
    headEl.onclick = (e) => {
      if (e.target.closest("button")) return;
      const card = headEl.closest("[data-card-key]");
      if (!card) return;
      setCollapsed(card.dataset.cardKey, !collapsedCards()[card.dataset.cardKey]);
      renderMissions();
    };
  });
  $("view-missions").querySelectorAll("[data-msort]").forEach((btn) => {
    btn.onclick = () => {
      const key = btn.dataset.msort;
      missionSort = { key, desc: missionSort.key === key ? !missionSort.desc : false };
      renderMissions();
    };
  });
  $("view-missions").querySelectorAll("[data-contract]").forEach((btn) => {
    btn.onclick = async () => {
      await api.setContract(btn.dataset.contract, btn.dataset.kind, btn.dataset.add === "1");
      renderMissions();
    };
  });
  $("view-missions").querySelectorAll("[data-cost-edit]").forEach((btn) => {
    btn.onclick = (e) => {
      e.stopPropagation();
      openCostEditor(btn);
    };
  });
  bindHideControls($("view-missions"), renderMissions);
}

const shardCols = [
  ["shard", "Shard"],
  ["build", "Build"],
  ["version", "Version"],
  ["name", "Name"],
  ["region", "Region"],
  ["joins", "Joins"],
  ["time", "Time"],
  ["last", "Last joined"],
  ["fps", "Avg server FPS"],
  ["frame", "Worst ms"],
  ["overruns", "Overruns"],
  ["source", "Source"],
];

function sortArrow(col, active, desc) {
  if (col !== active) return "";
  return desc ? " ▼" : " ▲";
}

async function renderServers() {
  const data = await api.servers();
  const servers = data.servers || [];
  const regions = data.regions || [];
  const active = data.sort || "last";
  const desc = data.sort ? !!data.desc : true;
  const head = shardCols.map(([id, label]) => `<th class="sortable" data-sort="${id}">${label}${sortArrow(id, active, desc)}</th>`).join("");
  $("view-servers").innerHTML = `
    <div class="card" style="margin-bottom:12px"><h3>Regions</h3>
      <table><thead><tr><th>Region</th><th class="num">Joins</th><th>Time</th><th>Avg server FPS</th><th>Source</th></tr></thead>
      <tbody>${regions.map((r) => `<tr><td>${escapeHTML(regionLabel(r))}</td><td class="num">${r.joins}</td><td>${fmtDur(r.total_sec)}</td><td>${fpsLabel(r.server_fps)}</td><td>${(r.server_fps||{}).source || "no api"}</td></tr>`).join("")}</tbody></table>
    </div>
    <div class="card"><h3>Shards</h3>
      <table><thead><tr>${head}</tr></thead>
      <tbody>${servers.map((s) => {
        const fps = s.server_fps || {};
        const frame = fps.frame_samples ? Math.round(fps.worst_frame_ms || 0) : "—";
        const over = fps.frame_samples ? (fps.overruns || 0) : "—";
        const ver = s.version ? escapeHTML(s.version) : "—";
        const build = s.build ? escapeHTML(s.build) : "—";
        return `<tr><td title="${escapeAttr(s.shard)}">${escapeHTML(shardDisplay(s.shard, s))}</td><td>${build}</td><td>${ver}</td><td>${escapeHTML(shardNameLabel(s))}</td><td>${escapeHTML(regionLabel(s))}</td><td class="num">${s.joins}</td><td>${fmtDur(s.total_sec)}</td><td>${localStamp(s.last_joined)}</td><td>${fpsLabel(s.server_fps)}</td><td class="num">${frame}</td><td class="num">${over}</td><td>${(s.server_fps && s.server_fps.source) || "no api"}</td></tr>`;
      }).join("")}</tbody></table>
    </div>`;
  $("view-servers").querySelectorAll("th.sortable").forEach((th) => {
    th.onclick = async () => {
      const col = th.dataset.sort;
      const nextDesc = col === active ? !desc : false;
      await api.saveServersSort(col, nextDesc);
      renderServers();
    };
  });
}

async function openSettings() {
  $("settings").classList.remove("hidden");
  $("browse-panel").classList.add("hidden");
  $("find-results").innerHTML = "";
  $("cfg-msg").textContent = "";
  $("cfg-update-now").classList.add("hidden");
  checkUpdate();
  try {
    const v = await api.version();
    const ver = (v && (v.version || v.Version)) || "dev";
    $("cfg-version").textContent = ver === "dev" ? "Citizen Log dev" : ("Citizen Log " + versionLabel(ver));
  } catch (_) {
    $("cfg-version").textContent = "";
  }
  const cfg = await api.config();
  $("cfg-game").value = cfg.game_dir || "";
  $("cfg-shader").value = cfg.shader_cache_dir || "";
  $("cfg-channel").value = cfg.channel || "LIVE";
  $("cfg-pass").value = "";
  $("cfg-pass").placeholder = cfg.telemetry_passphrase ? "saved (leave blank to keep)" : "from Options → Comms → Game Telemetry Passphrase";
  $("cfg-tele").value = cfg.telemetry_addr || "127.0.0.1:2942";
  $("cfg-autoupdate").checked = !!cfg.auto_update;
  applyUIScale(cfg.ui_scale || 100, false);
  applyTimePrefs(cfg);
  $("cfg-time-format").value = cfg.time_format === "12h" ? "12h" : "24h";
  $("cfg-seconds").checked = cfg.show_seconds !== false;
  try {
    const p = await api.passphrase();
    $("cfg-pass-src").textContent = p && p.found ? ("found in " + p.source) : "manual entry is only needed to pull from another system";
  } catch (_) {
    $("cfg-pass-src").textContent = "";
  }
}

async function saveSettings() {
  const cfg = await api.config();
  cfg.game_dir = $("cfg-game").value.trim();
  cfg.shader_cache_dir = $("cfg-shader").value.trim();
  cfg.channel = $("cfg-channel").value;
  cfg.telemetry_addr = $("cfg-tele").value.trim();
  cfg.auto_update = $("cfg-autoupdate").checked;
  cfg.ui_scale = uiScale;
  cfg.time_format = $("cfg-time-format").value === "12h" ? "12h" : "24h";
  cfg.show_seconds = $("cfg-seconds").checked;
  const pass = $("cfg-pass").value;
  if (pass) cfg.telemetry_passphrase = pass;
  try {
    await api.saveConfig(cfg);
    applyTimePrefs(cfg);
    $("settings").classList.add("hidden");
    refresh();
  } catch (err) {
    $("cfg-msg").textContent = err.message || String(err);
  }
}

async function checkUpdate() {
  $("cfg-update-msg").textContent = "Checking…";
  $("cfg-update-now").classList.add("hidden");
  try {
    const r = await api.checkUpdate();
    showUpdateState(r);
  } catch (err) {
    const msg = String(err.message || err);
    $("cfg-update-msg").textContent = /HTTP 404|no releases published yet/i.test(msg)
      ? "No releases published yet"
      : "Check failed";
  }
}

function showUpdateState(r) {
  if (r && (r.failed || r.Failed)) {
    $("cfg-update-msg").textContent = "Check failed";
    $("cfg-update-now").classList.add("hidden");
    return;
  }
  $("cfg-update-msg").textContent = updateCheckLabel(r);
  const available = r && (r.available || r.Available);
  if (available) {
    const latest = versionLabel(r.latest || r.Latest);
    $("cfg-update-now").textContent = "Update now (" + latest + ")";
    $("cfg-update-now").classList.remove("hidden");
  } else {
    $("cfg-update-now").classList.add("hidden");
  }
  paintUpdatePill(r);
}

let lastUpdateNotice = "";
async function refreshUpdatePill() {
  try {
    const r = await api.updateStatus();
    paintUpdatePill(r);
    const notice = r && (r.notice || r.Notice);
    if (notice && notice !== lastUpdateNotice) {
      lastUpdateNotice = notice;
      toast(notice);
    }
  } catch (_) {}
}

function paintUpdatePill(r) {
  const pill = $("btn-update");
  if (!pill) return;
  const show = r && (r.show_pill || r.ShowPill);
  const latest = versionLabel((r && (r.latest || r.Latest)) || "");
  pill.classList.toggle("hidden", !show);
  pill.title = show ? ("Update available: " + latest) : "";
}

async function waitForServer() {
  for (let i = 0; i < 40; i++) {
    await new Promise((resolve) => setTimeout(resolve, 400));
    try {
      const r = await fetch("/api/version", { cache: "no-store" });
      if (r.ok) return;
    } catch (_) {}
  }
  throw new Error("Server did not come back after the update");
}

async function installUpdate() {
  $("cfg-update-now").disabled = true;
  $("btn-update").disabled = true;
  $("cfg-update-msg").textContent = "Downloading and verifying…";
  toast("Downloading and verifying…");
  try {
    await api.applyUpdate();
    $("cfg-update-msg").textContent = "Update installed. Restarting…";
    toast("Update installed. Restarting…");
    if (!native) {
      await waitForServer();
      location.reload();
      return;
    }
  } catch (err) {
    const msg = err.message || String(err);
    $("cfg-update-msg").textContent = msg;
    toast(msg);
    $("cfg-update-now").disabled = false;
    $("btn-update").disabled = false;
  }
}

function versionLabel(v) {
  const s = String(v || "").trim();
  if (!s || s === "dev") return s || "dev";
  return s.startsWith("v") ? s : "v" + s;
}

function updateCheckLabel(r) {
  if (!r) return "No releases published yet";
  const noRelease = r.no_release || r.NoRelease;
  const available = r.available || r.Available;
  const latest = r.latest || r.Latest;
  const current = r.current || r.Current;
  if (noRelease || (!latest && !available)) return "No releases published yet";
  if (available) return `Update available: ${versionLabel(latest)}`;
  return `Up to date (${versionLabel(current)})`;
}

async function findInstalls() {
  $("cfg-msg").textContent = "Searching…";
  $("cfg-find").disabled = true;
  try {
    const list = await api.find() || [];
    $("find-results").innerHTML = list.map((i) => `<button data-path="${escapeAttr(i.real_path)}">${i.channel} · ${escapeHTML(i.real_path)}</button>`).join("") || `<p class="hint">No installs found.</p>`;
    $("find-results").querySelectorAll("button").forEach((b) => {
      b.onclick = () => { $("cfg-game").value = b.dataset.path; $("cfg-channel").value = b.textContent.split("·")[0].trim(); };
    });
    $("cfg-msg").textContent = list.length ? `${list.length} install(s)` : "";
  } catch (err) {
    $("cfg-msg").textContent = err.message || String(err);
  }
  $("cfg-find").disabled = false;
}

async function browseGame() {
  if (native) {
    const dir = await api.browseGame();
    if (dir) $("cfg-game").value = dir;
    return;
  }
  showBrowser($("cfg-game").value, (p) => { $("cfg-game").value = p; });
}

async function browseShader() {
  if (native) {
    const dir = await api.browseShader();
    if (dir) $("cfg-shader").value = dir;
    return;
  }
  showBrowser($("cfg-shader").value, (p) => { $("cfg-shader").value = p; });
}

async function showBrowser(start, onPick) {
  const panel = $("browse-panel");
  panel.classList.remove("hidden");
  const data = await api.browse(start || "");
  panel.innerHTML = `<div class="row"><button id="br-up">Up</button><span class="muted">${escapeHTML(data.current || "This PC")}</span><button id="br-pick">Use this folder</button></div>` +
    (data.entries || []).map((e) => `<button data-path="${escapeAttr(e.path)}">${escapeHTML(e.name)}</button>`).join("");
  $("br-up").onclick = () => showBrowser(data.parent || "", onPick);
  $("br-pick").onclick = () => { if (data.current) onPick(data.current); panel.classList.add("hidden"); };
  panel.querySelectorAll("button[data-path]").forEach((b) => b.onclick = () => showBrowser(b.dataset.path, onPick));
}

async function importLogs() {
  $("cfg-msg").textContent = "Importing…";
  try {
    const n = await api.importLogs();
    $("cfg-msg").textContent = typeof n === "number" ? ("Imported " + n + " file(s).") : "Import started.";
    refresh();
  } catch (err) {
    $("cfg-msg").textContent = err.message || String(err);
  }
}

function escapeHTML(s) {
  return String(s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
function escapeAttr(s) { return escapeHTML(s).replace(/"/g, "&quot;"); }

api.config().then((cfg) => {
  applyUIScale(cfg.ui_scale || 100, false);
  applyTimePrefs(cfg);
  refresh();
}).catch(() => refresh());
setInterval(() => { if (view === "overview") refresh(); }, 60000);
setInterval(refreshUpdatePill, 15000);
