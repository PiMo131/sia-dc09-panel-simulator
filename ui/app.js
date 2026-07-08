/* SIA DC-09 Panel Simulator — UI logic. No frameworks, no build step. */
"use strict";

/* ---- event catalog: human names first, codes in brackets ---- */
const CATALOG = [
  ["Alarms", [
    ["BA", "Burglary alarm (BA)"],
    ["FA", "Fire alarm (FA)"],
    ["TA", "Tamper alarm (TA)"],
    ["PA", "Panic alarm (PA)"],
    ["HA", "Hold-up alarm (HA)"],
    ["MA", "Medical alarm (MA)"],
    ["QA", "Emergency alarm (QA)"],
    ["GA", "Gas alarm (GA)"],
    ["WA", "Water / flood alarm (WA)"],
    ["ZA", "Freeze alarm (ZA)"],
    ["KA", "Heat alarm (KA)"],
    ["BV", "Burglary verified (BV)"],
    ["FV", "Fire verified (FV)"],
  ]],
  ["Restores (all clear)", [
    ["BR", "Burglary restore (BR)"],
    ["FR", "Fire restore (FR)"],
    ["TR", "Tamper restore (TR)"],
    ["PR", "Panic restore (PR)"],
    ["HR", "Hold-up restore (HR)"],
    ["MR", "Medical restore (MR)"],
    ["GR", "Gas restore (GR)"],
    ["WR", "Water / flood restore (WR)"],
    ["ZR", "Freeze restore (ZR)"],
  ]],
  ["Arm / disarm", [
    ["CL", "Arm — close (CL)"],
    ["OP", "Disarm — open (OP)"],
    ["CG", "Arm partial (CG)"],
    ["OG", "Disarm partial (OG)"],
    ["CA", "Auto-arm (CA)"],
    ["OA", "Auto-disarm (OA)"],
    ["OR", "Disarm after alarm (OR)"],
  ]],
  ["Faults / troubles", [
    ["YT", "Battery fault (YT)"],
    ["YM", "Battery missing (YM)"],
    ["YR", "Battery restored (YR)"],
    ["AT", "AC power fail (AT)"],
    ["AR", "AC power restored (AR)"],
    ["YP", "Power supply trouble (YP)"],
    ["YC", "Communications fail (YC)"],
    ["LT", "Phone line trouble (LT)"],
    ["BT", "Zone trouble (BT)"],
    ["FT", "Fire zone trouble (FT)"],
  ]],
  ["Other", [
    ["BB", "Zone bypass (BB)"],
    ["BU", "Zone unbypass (BU)"],
    ["RP", "Automatic test report (RP)"],
    ["NULL", "Heartbeat / poll (NULL)"],
  ]],
];

const HINTS = {
  NAK: "NAK usually means the account ID is not configured on the receiver, " +
       "the clocks differ by more than 40 seconds, or (for encrypted accounts) " +
       "the encryption key doesn't match. Check the account on the receiver " +
       "side and make sure both machines are on time (NTP).",
  TIMEOUT: "No answer. Check the host and port, that the receiver is really " +
           "listening on the selected transport (TCP/UDP), and that no " +
           "firewall in between is dropping the connection.",
  DUH: "The receiver answered DUH — it can't handle this frame (often a " +
       "too-long or unsupported message). Try again without a free-text message.",
  ERROR: "Could not connect at all. Wrong port? Receiver not running? " +
         "A firewall refusing the connection?",
  UNKNOWN: "The receiver answered, but not with a DC-09 ACK/NAK — is the " +
           "right service running on that port?",
};

const $ = (id) => document.getElementById(id);
const state = { transport: "tcp", msgType: "SIA-DCS", demoRunning: false };

/* ---- event picker ---- */
const sel = $("event");
for (const [group, items] of CATALOG) {
  const og = document.createElement("optgroup");
  og.label = group;
  for (const [code, name] of items) {
    const o = document.createElement("option");
    o.value = code;
    o.textContent = name;
    og.appendChild(o);
  }
  sel.appendChild(og);
}

/* ---- segmented controls ---- */
for (const t of ["tcp", "udp"]) {
  $(t).addEventListener("click", () => {
    state.transport = t;
    $("tcp").classList.toggle("on", t === "tcp");
    $("udp").classList.toggle("on", t === "udp");
    saveSettings();
  });
}
for (const [id, mt] of [["mt-sia", "SIA-DCS"], ["mt-adm", "ADM-CID"]]) {
  $(id).addEventListener("click", () => {
    state.msgType = mt;
    $("mt-sia").classList.toggle("on", mt === "SIA-DCS");
    $("mt-adm").classList.toggle("on", mt === "ADM-CID");
    saveSettings();
  });
}

/* ---- settings persistence (JSON next to the executable) ---- */
const FIELDS = ["host", "port", "account", "key", "zone", "message", "receiver", "line", "hb-int"];
let saveTimer;
function saveSettings() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    const s = { transport: state.transport, msgType: state.msgType, event: sel.value };
    for (const f of FIELDS) s[f] = $(f).value;
    fetch("/api/settings", { method: "PUT", body: JSON.stringify(s) }).catch(() => {});
  }, 400);
}
async function loadSettings() {
  try {
    const s = await (await fetch("/api/settings")).json();
    for (const f of FIELDS) if (s[f] !== undefined) $(f).value = s[f];
    if (s.event) sel.value = s.event;
    if (s.transport === "udp") $("udp").click();
    if (s.msgType === "ADM-CID") $("mt-adm").click();
  } catch { /* first run */ }
}
for (const f of FIELDS) $(f).addEventListener("input", saveSettings);
sel.addEventListener("change", saveSettings);

/* ---- building requests ---- */
function target() {
  return {
    host: $("host").value.trim(),
    port: parseInt($("port").value, 10) || 0,
    transport: state.transport,
    key: $("key").value.trim(),
  };
}
function currentSignal() {
  const raw = $("rawcode").value.trim().toUpperCase();
  const code = raw || sel.value;
  const name = raw
    ? `Custom code ${raw}${$("zone").value ? " zone " + $("zone").value : ""}`
    : sel.selectedOptions[0].textContent + ($("zone").value ? ` — zone ${$("zone").value}` : "");
  return {
    ...target(),
    account: $("account").value.trim(),
    code,
    zone: $("zone").value.trim(),
    message: $("message").value.trim(),
    receiver: $("receiver").value.trim(),
    line: $("line").value.trim(),
    msgType: state.msgType,
    name,
  };
}

async function post(url, body) {
  const r = await fetch(url, { method: "POST", body: JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

/* ---- send / demo ---- */
$("send").addEventListener("click", async () => {
  try {
    await post("/api/send", currentSignal());
  } catch (e) {
    logLocalError("Could not send: " + e.message);
  }
});

$("demo").addEventListener("click", async () => {
  if (state.demoRunning) return;
  state.demoRunning = true;
  $("demo").disabled = true;
  $("demo").textContent = "Demo running…";
  try {
    await post("/api/demo", { ...target(), account: $("account").value.trim() });
  } catch (e) {
    logLocalError("Demo failed to start: " + e.message);
  } finally {
    state.demoRunning = false;
    $("demo").disabled = false;
    $("demo").textContent = "Run demo sequence";
  }
});

/* ---- heartbeat ---- */
async function pushHeartbeat() {
  const cfg = {
    enabled: $("hb-on").checked,
    intervalSec: parseInt($("hb-int").value, 10) || 30,
    account: $("account").value.trim(),
    ...target(),
  };
  try {
    await post("/api/heartbeat", cfg);
    $("hb-status").textContent = cfg.enabled ? `beating every ${cfg.intervalSec}s` : "";
  } catch (e) {
    $("hb-on").checked = false;
    $("hb-status").textContent = "";
    logLocalError("Heartbeat: " + e.message);
  }
}
$("hb-on").addEventListener("change", pushHeartbeat);
$("hb-int").addEventListener("change", () => { if ($("hb-on").checked) pushHeartbeat(); });

/* ---- live log ---- */
const log = $("log");
function esc(s) {
  return s.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" }[c]));
}
function showFrame(s) {
  return esc(s).replace(/\n/g, "\\n").replace(/\r/g, "\\r");
}
function addEntry(e) {
  $("log-empty")?.remove();
  const kind = (e.result.kind || "ERROR").toLowerCase();
  const div = document.createElement("div");
  div.className = "entry " + kind;
  const lat = e.result.latencyMs ? `${e.result.latencyMs.toFixed(1)} ms` : "";
  const hint = HINTS[e.result.kind];
  div.innerHTML = `
    <div class="top">
      <span class="time">${esc(e.time)}</span>
      <span class="name">${esc(e.name)}</span>
      <span class="lat">${lat}</span>
      <span class="badge ${kind}">${esc(e.result.kind)}</span>
    </div>
    ${e.result.kind !== "ACK" && hint ? `<p class="why">${esc(hint)}${e.result.error ? `<br>(${esc(e.result.error)})` : ""}</p>` : ""}
    <details>
      <summary>Raw frames</summary>
      <pre>→ ${showFrame(e.result.sent)}\n← ${e.result.response ? showFrame(e.result.response) : "(nothing)"}</pre>
    </details>`;
  log.prepend(div);
  while (log.children.length > 200) log.lastChild.remove();
}
function logLocalError(msg) {
  addEntry({
    time: new Date().toTimeString().slice(0, 8),
    name: msg,
    result: { kind: "ERROR", sent: "", response: "" },
  });
}
$("clear").addEventListener("click", () => {
  log.innerHTML = '<p class="empty" id="log-empty">Log cleared.</p>';
});

/* ---- SSE stream from the local app ---- */
function connectStream() {
  const es = new EventSource("/api/stream");
  es.onopen = () => {
    $("conn-pill").textContent = "connected";
    $("conn-pill").classList.add("live");
  };
  es.onmessage = (m) => addEntry(JSON.parse(m.data));
  es.onerror = () => {
    $("conn-pill").textContent = "app closed?";
    $("conn-pill").classList.remove("live");
    es.close();
    setTimeout(connectStream, 2000);
  };
}

loadSettings();
connectStream();

// ?shot=1 keeps the load event open until the server's delayed response
// arrives, so headless screenshots see settings + log already rendered.
if (new URLSearchParams(location.search).has("shot")) {
  const img = new Image();
  img.src = "/api/screenshot-wait";
}
