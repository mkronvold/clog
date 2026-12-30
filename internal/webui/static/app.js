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
    return send("/api/import", {});
  },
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
function fmtTime(iso, offset) {
  if (!iso) return "";
  const d = new Date(iso);
  const local = new Date(d.getTime() + (offset || 0) * 1000);
  return local.toISOString().slice(11, 16);
}
function fmtDay(iso, offset) {
  if (!iso) return "";
  const d = new Date(iso);
  const local = new Date(d.getTime() + (offset || 0) * 1000);
  return local.toISOString().slice(0, 10);
}
function auec(n) { return (n || 0).toLocaleString() + " aUEC"; }
function gb(n) { return (n || 0).toFixed(2) + " GB"; }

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
  $("view-overview").innerHTML = `
    <div class="grid">
      <div class="card"><h3>Build</h3><div class="big">${o.version || "—"}</div><div class="muted">${o.branch || ""} · ${o.build || ""} · ${o.channel || ""}</div></div>
      <div class="card"><h3>Last played</h3><div class="big">${o.last_played_local || (o.last_played || "—").replace("T", " ").slice(0, 16)}</div><div class="muted">${o.current_shard || "no shard"}</div></div>
      <div class="card"><h3>Session P&amp;L</h3><div class="big ${((o.session_pnl||{}).profit||0) >= 0 ? "profit" : "loss"}">${auec((o.session_pnl||{}).profit)}</div></div>
      <div class="card"><h3>Channel size</h3><div class="big">${gb(o.channel_size_gb)}</div><div class="muted">${o.game_dir || "no game folder"}</div></div>
      <div class="card"><h3>Shader cache</h3><div class="big">${gb(o.shader_cache_gb)}</div><div class="muted">${o.shader_cache_dir || ""}</div></div>
      <div class="card"><h3>Disk free</h3><div class="big">${gb(o.disk_free_gb)}</div></div>
      <div class="card"><h3>Screenshots</h3><div class="big">${o.screenshots || 0}</div></div>
      <div class="card"><h3>Live process</h3><div class="big">${m.game_running ? (m.process_cpu_percent||0).toFixed(0) + "% CPU" : "—"}</div><div class="muted">${m.game_running ? (m.process_ram_mb||0).toFixed(0) + " MB RAM" : "not running"}</div></div>
      <div class="card"><h3>GPU</h3><div class="big">${m.gpu_percent ? m.gpu_percent.toFixed(0) + "%" : (sys.gpu || "—")}</div><div class="muted">${sys.vram_mb ? sys.vram_mb + " MB VRAM" : ""}</div></div>
      <div class="card"><h3>Telemetry</h3><div class="big">${t.status || "idle"}</div><div class="muted">${t.fps ? t.fps.toFixed(0) + " FPS · " : ""}${t.location || t.shard || ""}</div></div>
    </div>
    <div class="card" style="margin-top:12px">
      <h3>System</h3>
      <div>${sys.cpu || "—"} · ${sys.cpu_logical || "?"} threads · ${sys.ram_mb || "?"} MB RAM</div>
      <div class="muted">${sys.os || ""} · ${sys.resolution || ""} · GPU ${sys.gpu || "—"}</div>
      <div class="muted">FPS ${fmtNum(perf.fps_min)}–${fmtNum(perf.fps_max)} avg ${fmtNum(perf.fps_avg)} · level load ${fmtNum(perf.level_load_sec)}s · PSO ${fmtNum(perf.pso_cache_sec)}s</div>
    </div>`;
}

function fmtNum(n) { return n ? Number(n).toFixed(1) : "—"; }

async function renderHistory() {
  const sessions = await api.sessions() || [];
  const days = {};
  for (const s of sessions) {
    const day = fmtDay(s.started_at, s.local_offset_sec);
    (days[day] ||= []).push(s);
  }
  const keys = Object.keys(days).sort().reverse();
  $("view-history").innerHTML = keys.map((day) => {
    const list = days[day];
    return `<div class="day">
      <div class="day-head" onclick="this.parentNode.classList.toggle('collapsed')"><strong>${day}</strong><span class="muted">${list.length} session(s)</span></div>
      ${list.map(sessionHTML).join("")}
    </div>`;
  }).join("") || `<p class="hint">No sessions yet. Open Settings and set the game folder, or run sclog import.</p>`;
}

function sessionHTML(s) {
  const ended = s.ended === "crash" ? `<span class="tag crash">crash</span>` : `<span class="tag ok">${s.ended || ""}</span>`;
  const shards = (s.shards || []).map((sh) => {
    const again = sh.again ? `<span class="tag">again ×${sh.reuse_count}</span>` : "";
    return `<div class="nested">${fmtTime(sh.joined_at, s.local_offset_sec)} · ${sh.shard} · ${sh.region_name || sh.region} · ${fmtDur(sh.duration_sec)} ${again}</div>`;
  }).join("");
  const discs = (s.disconnects || []).map((d) => `<div class="nested">${fmtTime(d.at, s.local_offset_sec)} · ${d.message}</div>`).join("");
  const missions = (s.missions || []).map((m) => `<div class="nested">${m.status} · ${escapeHTML(m.title)} ${m.reward_auec ? "· " + auec(m.reward_auec) : ""}</div>`).join("");
  const trades = (s.trades || []).map((t) => `<div class="nested">${t.side} ${t.scu} SCU ${escapeHTML(t.commodity)} · ${auec(t.auec)}</div>`).join("");
  return `<div class="session">
    <div class="session-head" onclick="this.nextElementSibling.classList.toggle('hidden')">
      <strong>${fmtTime(s.started_at, s.local_offset_sec)}–${fmtTime(s.ended_at, s.local_offset_sec)}</strong>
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

async function renderTrades() {
  const data = await api.trades();
  const days = data.pnl_by_day || [];
  const rows = data.trades || [];
  $("view-trades").innerHTML = `
    ${days.map((g) => `<div class="card" style="margin-bottom:12px">
      <h3>${g.day} · profit <span class="${g.profit>=0?"profit":"loss"}">${auec(g.profit)}</span> · ${fmtDur(g.duration_sec)} · ${Math.round(g.auec_per_hour||0)} aUEC/h</h3>
      <table><thead><tr><th>Commodity</th><th class="num">Buy SCU</th><th class="num">Cost</th><th class="num">Sell SCU</th><th class="num">Sale</th><th class="num">Profit</th><th class="num">Margin</th><th class="num">/SCU</th></tr></thead>
      <tbody>${(g.commodities||[]).map((c) => `<tr>
        <td>${escapeHTML(c.commodity)}</td><td class="num">${c.buy_scu}</td><td class="num">${c.cost}</td>
        <td class="num">${c.sell_scu}</td><td class="num">${c.sale}</td><td class="num">${c.profit}</td>
        <td class="num">${((c.margin||0)*100).toFixed(1)}%</td><td class="num">${Math.round(c.profit_per_scu||0)}</td>
      </tr>`).join("")}</tbody></table>
    </div>`).join("")}
    <div class="card"><h3>All trades</h3>
      <table><thead><tr><th>Time</th><th>Side</th><th>Commodity</th><th class="num">SCU</th><th class="num">aUEC</th><th>Location</th></tr></thead>
      <tbody>${rows.map((t) => `<tr><td>${t.local_at || (t.at||"").replace("T"," ").slice(0,19)}</td><td>${t.side}</td><td>${escapeHTML(t.commodity)}</td><td class="num">${t.scu}</td><td class="num">${t.auec}</td><td>${escapeHTML(t.location||"")}</td></tr>`).join("")}</tbody></table>
    </div>`;
}

async function renderMissions() {
  const rows = await api.missions() || [];
  $("view-missions").innerHTML = `<div class="card"><table>
    <thead><tr><th>Accepted</th><th>Status</th><th>Reward</th><th>Title</th></tr></thead>
    <tbody>${rows.map((m) => `<tr><td>${(m.accepted_at||"").replace("T"," ").slice(0,19)}</td><td>${m.status}</td><td>${m.reward_auec||""}</td><td>${escapeHTML(m.title)}</td></tr>`).join("")}</tbody>
  </table></div>`;
}

async function renderServers() {
  const data = await api.servers();
  const servers = data.servers || [];
  const regions = data.regions || [];
  $("view-servers").innerHTML = `
    <div class="card" style="margin-bottom:12px"><h3>Regions</h3>
      <table><thead><tr><th>Region</th><th class="num">Joins</th><th class="num">Reuse</th><th>Time</th></tr></thead>
      <tbody>${regions.map((r) => `<tr><td>${r.region_name || r.region}</td><td class="num">${r.joins}</td><td class="num">${r.reuse_count}</td><td>${fmtDur(r.total_sec)}</td></tr>`).join("")}</tbody></table>
    </div>
    <div class="card"><h3>Shards</h3>
      <table><thead><tr><th>Shard</th><th>Region</th><th class="num">Joins</th><th class="num">Reuse</th><th>Time</th><th>Last joined</th></tr></thead>
      <tbody>${servers.map((s) => `<tr><td>${s.shard}${s.joins>1?' <span class="tag">again</span>':''}</td><td>${s.region_name}</td><td class="num">${s.joins}</td><td class="num">${s.reuse_count}</td><td>${fmtDur(s.total_sec)}</td><td>${(s.last_joined||"").replace("T"," ").slice(0,19)}</td></tr>`).join("")}</tbody></table>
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
}

async function saveSettings() {
  const cfg = await api.config();
  cfg.game_dir = $("cfg-game").value.trim();
  cfg.shader_cache_dir = $("cfg-shader").value.trim();
  cfg.channel = $("cfg-channel").value;
  cfg.telemetry_addr = $("cfg-tele").value.trim();
  const pass = $("cfg-pass").value;
  if (pass) cfg.telemetry_passphrase = pass;
  try {
    await api.saveConfig(cfg);
    $("cfg-msg").textContent = "Saved.";
    refresh();
  } catch (err) {
    $("cfg-msg").textContent = err.message || String(err);
  }
}

async function findInstalls() {
  $("cfg-msg").textContent = "Searching…";
  const list = await api.find() || [];
  $("find-results").innerHTML = list.map((i) => `<button data-path="${escapeAttr(i.real_path)}">${i.channel} · ${escapeHTML(i.real_path)}</button>`).join("") || `<p class="hint">No installs found.</p>`;
  $("find-results").querySelectorAll("button").forEach((b) => {
    b.onclick = () => { $("cfg-game").value = b.dataset.path; $("cfg-channel").value = b.textContent.split("·")[0].trim(); };
  });
  $("cfg-msg").textContent = list.length ? `${list.length} install(s)` : "";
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
    $("cfg-msg").textContent = "Imported " + n + " file(s).";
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
setInterval(() => { if (view === "overview") refresh(); }, 3000);
