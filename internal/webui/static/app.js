const native = !!(window.go && window.go.gui && window.go.gui.Desktop);
if (!native) document.body.classList.add("browser");

const api = {
  async overview() { return native ? Desktop().Overview() : get("/api/overview"); },
  async sessions() { return native ? Desktop().GetSessions("", "", "") : get("/api/sessions"); },
  async trades() { return native ? Desktop().GetTrades("") : get("/api/trades"); },
  async missions() { return native ? Desktop().GetMissions("") : get("/api/missions"); },
  async servers() { return native ? Desktop().GetServers() : get("/api/servers"); },
  async config() { return native ? Desktop().GetConfig() : get("/api/config"); },
  async saveConfig(cfg) {
    if (native) return Desktop().SaveConfig(cfg);
    return send("/api/config", cfg);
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
let view = "overview";
let profitView = localStorage.getItem("clog.profitView") || "session";

document.querySelectorAll(".nav").forEach((btn) => {
  btn.addEventListener("click", () => {
    view = btn.dataset.view;
    document.querySelectorAll(".nav").forEach((b) => b.classList.toggle("active", b === btn));
    document.querySelectorAll(".view").forEach((v) => v.classList.add("hidden"));
    $("view-" + view).classList.remove("hidden");
    refresh();
  });
});

$("btn-settings").onclick = openSettings;
$("settings-close").onclick = () => $("settings").classList.add("hidden");
$("cfg-save").onclick = saveSettings;
$("cfg-find").onclick = findInstalls;
$("cfg-import").onclick = importLogs;
$("cfg-browse").onclick = browseGame;
$("cfg-browse-shader").onclick = browseShader;
$("cfg-check-update").onclick = checkUpdate;

if (native) {
  $("btn-pin").onclick = async () => {
    const pinned = await Desktop().TogglePin();
    $("btn-pin").classList.toggle("pinned", pinned);
  };
  $("btn-min").onclick = () => Desktop().Minimise();
  $("btn-max").onclick = async () => {
    const max = await Desktop().ToggleMaximise();
    $("btn-max").textContent = max ? "❐" : "☐";
  };
  $("btn-close").onclick = () => Desktop().CloseWindow();
  $("titlebar").addEventListener("dblclick", async (e) => {
    if (e.target.closest(".win-controls")) return;
    const max = await Desktop().ToggleMaximise();
    $("btn-max").textContent = max ? "❐" : "☐";
  });
  Desktop().IsPinned().then((p) => $("btn-pin").classList.toggle("pinned", p));
  Desktop().IsMaximised().then((m) => { $("btn-max").textContent = m ? "❐" : "☐"; });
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
function localTime(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n) => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
function localStamp(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso).replace("T", " ").slice(0, 19);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
function auec(n) { return (n || 0).toLocaleString() + " aUEC"; }
function gb(n) { return (n || 0).toFixed(2) + " GB"; }
function fpsLabel(s) {
  if (!s || !s.samples) return "—";
  return `${Number(s.avg || 0).toFixed(1)} avg · min ${Number(s.min || 0).toFixed(1)} · ${s.samples} samples · ${s.source || "?"}`;
}

async function refresh() {
  try {
    if (view === "overview") await renderOverview();
    if (view === "history") await renderHistory();
    if (view === "trades") await renderTrades();
    if (view === "missions") await renderMissions();
    if (view === "servers") await renderServers();
  } catch (err) {
    $("view-" + view).innerHTML = `<p class="hint">${err.message || err}</p>`;
  }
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
    <div class="toolbar"><button id="btn-refresh">Refresh</button></div>
    <div class="grid">
      <div class="card"><h3>Build</h3><div class="big">${o.version || "—"}</div><div class="muted">${o.branch || ""} · ${o.build || ""} · ${o.channel || ""}</div></div>
      <div class="card"><h3>Last played</h3><div class="big">${o.last_played_local || localStamp(o.last_played) || "—"}</div><div class="muted">${o.current_shard || "no shard"}</div></div>
      <div class="card"><h3>Session P&amp;L</h3><div class="big ${((o.session_pnl||{}).profit||0) >= 0 ? "profit" : "loss"}">${auec((o.session_pnl||{}).profit)}</div></div>
      <div class="card"><h3>Channel size</h3><div class="big">${gb(o.channel_size_gb)}</div><div class="muted">${o.game_dir || "no game folder"}</div></div>
      <div class="card"><h3>Shader cache</h3><div class="big">${gb(o.shader_cache_gb)}</div><div class="muted">${o.shader_cache_dir || ""}</div></div>
      <div class="card"><h3>Disk free</h3><div class="big">${gb(o.disk_free_gb)}</div></div>
      <div class="card"><h3>Screenshots</h3><div class="big">${o.screenshots || 0}</div></div>
      <div class="card"><h3>Live process</h3><div class="big">${m.game_running ? (m.process_cpu_percent||0).toFixed(0) + "% CPU" : "—"}</div><div class="muted">${m.game_running ? (m.process_ram_mb||0).toFixed(0) + " MB RAM" : "not running"}</div></div>
      <div class="card"><h3>GPU</h3><div class="big">${m.gpu_percent ? m.gpu_percent.toFixed(0) + "%" : (sys.gpu || "—")}</div><div class="muted">${sys.vram_mb ? sys.vram_mb + " MB VRAM" : ""}</div></div>
      <div class="card"><h3>Server FPS</h3><div class="big">${sf.samples ? Number(sf.avg).toFixed(1) : (t.server_fps ? Number(t.server_fps).toFixed(1) : "—")}</div><div class="muted">${fpsLabel(sf)}${t.fps ? " · client " + t.fps.toFixed(0) : ""}</div></div>
      <div class="card"><h3>Telemetry</h3><div class="big">${t.status || "idle"}</div><div class="muted">${t.location || t.shard || ""}</div></div>
    </div>
    <div class="card" style="margin-top:12px">
      <h3>System</h3>
      <div>${sys.cpu || "—"} · ${sys.cpu_logical || "?"} threads · ${sys.ram_mb || "?"} MB RAM</div>
      <div class="muted">${sys.os || ""} · ${sys.resolution || ""} · GPU ${sys.gpu || "—"}</div>
      <div class="muted">Log server FPS ${fmtNum(perf.fps_min)}–${fmtNum(perf.fps_max)} avg ${fmtNum(perf.fps_avg)} · level load ${fmtNum(perf.level_load_sec)}s · PSO ${fmtNum(perf.pso_cache_sec)}s</div>
    </div>`;
  $("btn-refresh").onclick = async () => {
    await api.refreshSizes();
    await renderOverview();
  };
}

function fmtNum(n) { return n ? Number(n).toFixed(1) : "—"; }

async function renderHistory() {
  const sessions = await api.sessions() || [];
  const days = {};
  for (const s of sessions) {
    const day = localDate(s.started_at);
    (days[day] ||= []).push(s);
  }
  const keys = Object.keys(days).sort().reverse();
  $("view-history").innerHTML = keys.map((day) => {
    const list = days[day];
    return `<div class="day">
      <div class="day-head" onclick="this.parentNode.classList.toggle('collapsed')"><strong>${day}</strong><span class="muted">${list.length} session(s)</span></div>
      ${list.map(sessionHTML).join("")}
    </div>`;
  }).join("") || `<p class="hint">No sessions yet. Open Settings and set the game folder, or run clog import.</p>`;
}

function sessionHTML(s) {
  const ended = s.ended === "crash" ? `<span class="tag crash">crash</span>` : `<span class="tag ok">${s.ended || ""}</span>`;
  const shards = (s.shards || []).map((sh) => {
    const again = sh.again ? `<span class="tag">again</span>` : "";
    const fps = sh.server_fps && sh.server_fps.samples ? ` · server FPS ${Number(sh.server_fps.avg).toFixed(1)} (${sh.server_fps.source})` : "";
    return `<div class="nested">${localTime(sh.joined_at)} · ${sh.shard} · ${sh.region_name || sh.region} · ${fmtDur(sh.duration_sec)} ${again}${fps}</div>`;
  }).join("");
  const discs = (s.disconnects || []).map((d) => `<div class="nested">${localTime(d.at)} · ${d.message}</div>`).join("");
  const missions = (s.missions || []).map((m) => `<div class="nested">${m.status} · ${escapeHTML(m.title)} ${m.reward_auec ? "· " + auec(m.reward_auec) : ""}</div>`).join("");
  const trades = (s.trades || []).map((t) => `<div class="nested">${t.side} ${t.scu} SCU ${escapeHTML(t.commodity)} · ${auec(t.auec)} · ${escapeHTML(t.location || "")}</div>`).join("");
  return `<div class="session">
    <div class="session-head" onclick="this.nextElementSibling.classList.toggle('hidden')">
      <strong>${localTime(s.started_at)}–${localTime(s.ended_at)}</strong>
      <span>${fmtDur(s.duration_sec)}</span>
      <span class="muted">${s.version || ""} ${s.build || ""}</span>
      ${ended}
    </div>
    <div class="session-body">
      ${shards || `<div class="muted">no shard joins</div>`}
      ${discs}
      ${missions}
      ${trades}
    </div>
  </div>`;
}

function profitToggle() {
  const opts = [
    ["session", "By session"],
    ["session-hour", "By session / hour"],
    ["trade", "By trade"],
    ["trade-hour", "By trade / hour"],
  ];
  return `<div class="seg">${opts.map(([id, label]) => `<button data-by="${id}" class="${profitView === id ? "active" : ""}">${label}</button>`).join("")}</div>`;
}

async function renderTrades() {
  const data = await api.trades();
  const rows = data.trades || [];
  const sessions = data.pnl_by_session || [];
  const runs = data.pnl_runs || [];
  let body = "";
  if (profitView === "session" || profitView === "session-hour") {
    body = sessions.map((g) => `<div class="card" style="margin-bottom:12px">
      <h3>${g.day} · ${escapeHTML(g.session_id || "")} · profit <span class="${g.profit>=0?"profit":"loss"}">${auec(g.profit)}</span> · ${fmtDur(g.duration_sec)}${profitView === "session-hour" ? " · " + Math.round(g.auec_per_hour||0) + " aUEC/h" : ""}</h3>
      <div class="muted">cost ${g.cost} · sale ${g.sale} · margin ${((g.margin||0)*100).toFixed(1)}%</div>
      ${commodityTable(g.commodities)}
    </div>`).join("");
  } else {
    body = runs.map((g) => `<div class="card" style="margin-bottom:12px">
      <h3>${localStamp(g.started_at)} → ${localStamp(g.ended_at)} · profit <span class="${g.profit>=0?"profit":"loss"}">${auec(g.profit)}</span> · ${fmtDur(g.duration_sec)}${profitView === "trade-hour" ? " · " + Math.round(g.auec_per_hour||0) + " aUEC/h" : ""}</h3>
      <div class="muted">cost ${g.cost} · sale ${g.sale} · margin ${((g.margin||0)*100).toFixed(1)}%</div>
      ${commodityTable(g.commodities)}
    </div>`).join("");
  }
  $("view-trades").innerHTML = `
    ${profitToggle()}
    ${body || `<p class="hint">No trades yet.</p>`}
    <div class="card"><h3>All trades</h3>
      <table><thead><tr><th>Time</th><th>Side</th><th>Commodity</th><th class="num">SCU</th><th class="num">aUEC</th><th>Location</th></tr></thead>
      <tbody>${rows.map((t) => `<tr><td>${t.local_at || localStamp(t.at)}</td><td>${t.side}</td><td>${escapeHTML(t.commodity)}</td><td class="num">${t.scu}</td><td class="num">${t.auec}</td><td>${escapeHTML(t.location||"")}</td></tr>`).join("")}</tbody></table>
    </div>`;
  $("view-trades").querySelectorAll(".seg button").forEach((b) => {
    b.onclick = () => {
      profitView = b.dataset.by;
      localStorage.setItem("clog.profitView", profitView);
      renderTrades();
    };
  });
}

function commodityTable(list) {
  return `<table><thead><tr><th>Commodity</th><th class="num">Buy SCU</th><th class="num">Cost</th><th class="num">Sell SCU</th><th class="num">Sale</th><th class="num">Profit</th><th class="num">Margin</th><th class="num">/SCU</th></tr></thead>
      <tbody>${(list||[]).map((c) => `<tr>
        <td>${escapeHTML(c.commodity)}</td><td class="num">${c.buy_scu}</td><td class="num">${c.cost}</td>
        <td class="num">${c.sell_scu}</td><td class="num">${c.sale}</td><td class="num">${c.profit}</td>
        <td class="num">${((c.margin||0)*100).toFixed(1)}%</td><td class="num">${Math.round(c.profit_per_scu||0)}</td>
      </tr>`).join("")}</tbody></table>`;
}

async function renderMissions() {
  const rows = await api.missions() || [];
  $("view-missions").innerHTML = `<div class="card"><table>
    <thead><tr><th>Accepted</th><th>Status</th><th>Reward</th><th>Title</th></tr></thead>
    <tbody>${rows.map((m) => `<tr><td>${m.local_at || localStamp(m.accepted_at)}</td><td>${m.status}</td><td>${m.reward_auec||""}</td><td>${escapeHTML(m.title)}</td></tr>`).join("")}</tbody>
  </table></div>`;
}

async function renderServers() {
  const data = await api.servers();
  const servers = data.servers || [];
  const regions = data.regions || [];
  $("view-servers").innerHTML = `
    <div class="card" style="margin-bottom:12px"><h3>Regions</h3>
      <table><thead><tr><th>Region</th><th class="num">Joins</th><th>Time</th><th>Avg server FPS</th><th>Source</th></tr></thead>
      <tbody>${regions.map((r) => `<tr><td>${r.region_name || r.region}</td><td class="num">${r.joins}</td><td>${fmtDur(r.total_sec)}</td><td>${fpsLabel(r.server_fps)}</td><td>${(r.server_fps||{}).source || ""}</td></tr>`).join("")}</tbody></table>
    </div>
    <div class="card"><h3>Shards</h3>
      <table><thead><tr><th>Shard</th><th>Region</th><th class="num">Joins</th><th>Time</th><th>Last joined</th><th>Avg server FPS</th><th>Source</th></tr></thead>
      <tbody>${servers.map((s) => `<tr><td>${s.shard}</td><td>${s.region_name}</td><td class="num">${s.joins}</td><td>${fmtDur(s.total_sec)}</td><td>${localStamp(s.last_joined)}</td><td>${fpsLabel(s.server_fps)}</td><td>${(s.server_fps||{}).source || ""}</td></tr>`).join("")}</tbody></table>
    </div>`;
}

async function openSettings() {
  $("settings").classList.remove("hidden");
  $("browse-panel").classList.add("hidden");
  $("find-results").innerHTML = "";
  $("cfg-msg").textContent = "";
  const cfg = await api.config();
  $("cfg-game").value = cfg.game_dir || "";
  $("cfg-shader").value = cfg.shader_cache_dir || "";
  $("cfg-channel").value = cfg.channel || "LIVE";
  $("cfg-pass").value = "";
  $("cfg-pass").placeholder = cfg.telemetry_passphrase ? "saved (leave blank to keep)" : "from Options → Comms → Game Telemetry Passphrase";
  $("cfg-tele").value = cfg.telemetry_addr || "127.0.0.1:2942";
  $("cfg-autoupdate").checked = !!cfg.auto_update;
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
  const pass = $("cfg-pass").value;
  if (pass) cfg.telemetry_passphrase = pass;
  try {
    await api.saveConfig(cfg);
    $("settings").classList.add("hidden");
    refresh();
  } catch (err) {
    $("cfg-msg").textContent = err.message || String(err);
  }
}

async function checkUpdate() {
  $("cfg-update-msg").textContent = "Checking…";
  try {
    const r = await api.checkUpdate();
    $("cfg-update-msg").textContent = r.available ? (`Update available: ${r.current} → ${r.latest}`) : (`Up to date (${r.current})`);
  } catch (err) {
    $("cfg-update-msg").textContent = err.message || String(err);
  }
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

refresh();
setInterval(() => { if (view === "overview") refresh(); }, 60000);
