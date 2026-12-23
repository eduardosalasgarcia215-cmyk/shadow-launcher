"use strict";
(() => {
const $ = s => document.querySelector(s);
const token = location.hash.slice(1);
const LOADERS = { vanilla: "Vanilla", fabric: "Fabric", quilt: "Quilt", forge: "Forge", neoforge: "NeoForge" };
let state = null, capturing = false, formLoaded = false, shownFor = "";

// La vista previa define window.shadowMock; el launcher real usa fetch.
async function api(path, body) {
  if (window.shadowMock) return window.shadowMock(path, body);
  const res = await fetch("/api/" + path, {
    method: body ? "POST" : "GET",
    headers: { "X-Shadow-Token": token },
    body: body ? JSON.stringify(body) : undefined
  });
  const data = await res.json().catch(() => ({ error: "Respuesta no válida (" + res.status + ")" }));
  if (!res.ok) throw new Error(data.error);
  return data;
}

function showError(msg) { const e = $("#error"); e.textContent = msg || ""; e.hidden = !msg; }
const run = fn => async ev => {
  if (ev) ev.preventDefault();
  try { showError(""); await fn(ev); await refresh(); } catch (e) { showError(e.message); }
};

// Los textos de APIs externas se insertan siempre como texto, nunca como HTML.
function item(title, detail, action, label) {
  const li = document.createElement("li"), box = document.createElement("div"), sm = document.createElement("small");
  box.textContent = title; sm.textContent = detail || ""; box.append(sm); li.append(box);
  if (action) { const b = document.createElement("button"); b.textContent = label; b.onclick = run(action); li.append(b); }
  return li;
}
function fill(sel, items, empty) { $(sel).replaceChildren(...(items.length ? items : [item(empty)])); }

async function save(patch) { await api("config", patch); }

async function loaderInfo() {
  const c = state.config, id = c.minecraftVersion + "|" + c.loader;
  if (shownFor === id) return;
  shownFor = id;
  const el = $("#loaderInfo");
  el.textContent = c.loader === "vanilla" ? "Sin loader" : "Buscando versión del loader…";
  if (c.loader === "vanilla" || !c.minecraftVersion) return;
  try {
    const r = await api("loader-version");
    if (shownFor === id) el.textContent = LOADERS[c.loader] + " " + r.version;
  } catch (e) { if (shownFor === id) el.textContent = e.message; }
}

function render() {
  const c = state.config, a = state.account, busy = !!state.busy;
  $("#whoName").textContent = a ? a.name : "Sin cuenta";
  $("#whoType").textContent = a ? (a.type === "microsoft" ? "Premium" : "Offline") : "Crea un perfil para jugar";
  $("#uuid").textContent = a ? "UUID: " + a.uuid : "";
  $("#logout").hidden = !a;
  const who = $("#who"), sig = JSON.stringify(state.accounts);
  if (who.dataset.sig !== sig) { who.dataset.sig = sig; who.replaceChildren(...state.accounts.map(x => new Option(x.name + (x.type === "microsoft" ? " (Premium)" : " (Offline)"), x.uuid))); }
  if (a && document.activeElement !== who) who.value = a.uuid;
  fill("#accounts", state.accounts.map(x => item(x.name, x.type === "microsoft" ? "Premium" : "Offline",
    a && a.uuid === x.uuid ? null : () => api("account/select", { uuid: x.uuid }), "Usar")), "Aún no hay cuentas.");
  if (document.activeElement !== $("#mc") && c.minecraftVersion) $("#mc").value = c.minecraftVersion;
  for (const b of $("#loader").children) b.classList.toggle("on", b.dataset.v === c.loader);
  for (const b of $("#presets").children) b.classList.toggle("on", b.dataset.v === c.preset);
  $("#target").textContent = c.minecraftVersion ? "Minecraft " + c.minecraftVersion + " · " + LOADERS[c.loader] : "Elige una versión";
  const btn = $("#launch");
  btn.disabled = busy || state.running || !c.minecraftVersion;
  btn.textContent = state.running ? "En juego" : busy ? "Trabajando…" : "Iniciar juego";
  $("#optimize").disabled = busy || c.loader === "vanilla" || !c.minecraftVersion;
  const log = $("#log"), text = state.logs.join("\n");
  if (log.textContent !== text) { log.textContent = text; log.scrollTop = log.scrollHeight; }
  if (!capturing) $("#keyCapture").textContent = c.overlayKey;
  fill("#suggestions", state.suggestions.map(s => item(s.slug, s.why)), "No hay catálogo para esta selección.");
  fill("#installed", Object.entries(state.installed).map(([k, m]) =>
    item(m.title, m.file, () => api("mods/remove", { key: k }), "Quitar")), "Todavía no hay mods.");
  if (!formLoaded) {
    for (const el of $("#cfg").elements) if (el.name) el[el.type === "checkbox" ? "checked" : "value"] = c[el.name];
    formLoaded = true;
  }
  if (state.error) showError(state.error);
  loaderInfo();
}

async function refresh() { state = await api("state"); render(); }

async function showFlags() {
  const r = await api("jvm");
  $("#flags").textContent = r.flags.join(" ");
}

for (const [v, name] of Object.entries(LOADERS)) {
  const b = document.createElement("button");
  b.type = "button"; b.dataset.v = v; b.textContent = name; b.onclick = run(() => save({ loader: v }));
  $("#loader").append(b);
}
for (const b of $("#presets").children) b.onclick = run(() => save({ preset: b.dataset.v }));
for (const b of document.querySelectorAll("nav button")) b.onclick = () => {
  for (const o of document.querySelectorAll("nav button")) o.classList.toggle("on", o === b);
  for (const s of document.querySelectorAll("main section")) s.hidden = s.id !== b.dataset.tab;
  if (b.dataset.tab === "settings") showFlags().catch(e => showError(e.message));
};

$("#who").onchange = run(() => api("account/select", { uuid: $("#who").value }));
$("#mc").onchange = run(() => save({ minecraftVersion: $("#mc").value }));
$("#launch").onclick = run(() => api("launch", {}));
$("#optimize").onclick = run(() => api("optimize", {}));
$("#folder").onclick = run(() => api("open-folder", {}));
$("#offline").onsubmit = run(() => api("account/offline", { name: $("#name").value.trim() }));
$("#logout").onclick = run(() => api("account/logout", {}));
$("#ms").onclick = run(async () => {
  const r = await api("account/microsoft", {});
  const p = $("#msCode"); p.hidden = false;
  p.textContent = "Entra en " + r.url + " y escribe el código " + r.code;
});
$("#search").onsubmit = run(async () => {
  const source = $("#source").value;
  fill("#results", [], "Buscando…");
  try {
    const list = await api("mods/search?source=" + source + "&q=" + encodeURIComponent($("#q").value));
    fill("#results", list.map(m => {
      const li = item(m.title, m.description, () => api("mods/install", { source, id: m.id }), "Instalar");
      if (m.icon) { const i = new Image(); i.src = m.icon; i.alt = ""; li.prepend(i); }
      return li;
    }), "Sin resultados.");
  } catch (e) { fill("#results", [], "Sin resultados."); throw e; }
});
$("#cfg").onsubmit = run(async () => {
  const patch = {};
  for (const el of $("#cfg").elements) if (el.name)
    patch[el.name] = el.type === "checkbox" ? el.checked : el.type === "number" ? Number(el.value) : el.value.trim();
  await save(patch);
  $("#saved").textContent = "Guardado";
  setTimeout(() => $("#saved").textContent = "", 2000);
  await showFlags();
});
$("#clean").onclick = run(async () => {
  const r = await api("clean", {});
  $("#clean").textContent = "Liberados " + (r.bytes / 1e6).toFixed(1) + " MB";
});

// Captura de tecla: event.code distingue Shift izquierdo y derecho.
const CODES = { ShiftRight: "RSHIFT", ShiftLeft: "LSHIFT", ControlRight: "RCONTROL", AltRight: "RALT", Insert: "INSERT",
  Home: "HOME", End: "END", Delete: "DELETE", PageUp: "PAGEUP", PageDown: "PAGEDOWN", Backquote: "GRAVE" };
const keyName = code => CODES[code] || (/^F([1-9]|1[0-2])$/.test(code) ? code : /^Key[A-Z]$/.test(code) ? code.slice(3) : null);
$("#keyCapture").onclick = () => { capturing = true; $("#keyCapture").textContent = "…"; $("#keyHint").textContent = "Pulsa una tecla (Esc cancela)"; };
document.addEventListener("keydown", ev => {
  if (!capturing) return;
  ev.preventDefault();
  const name = keyName(ev.code);
  if (ev.code !== "Escape" && !name) { $("#keyHint").textContent = "Esa tecla no está disponible"; return; }
  capturing = false;
  $("#keyHint").textContent = "Pulsa el botón y luego la tecla nueva";
  run(async () => { if (name) await save({ overlayKey: name }); })();
});

(async () => {
  try {
    if (!window.shadowMock) new EventSource("/api/events?t=" + token);
    await refresh();
    const versions = await api("versions");
    $("#mc").replaceChildren(...versions.map(v => new Option(v, v)));
    if (!state.config.minecraftVersion && versions.length) await save({ minecraftVersion: versions[0] });
    await refresh();
  } catch (e) { showError(e.message); }
  setInterval(() => refresh().catch(() => showError("Se perdió la conexión con el launcher. Vuelve a abrirlo.")), 1500);
})();
})();
