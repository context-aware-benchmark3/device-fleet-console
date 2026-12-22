const NAV = [
  ["/", "Dashboard"],
  ["/devices", "Devices"],
  ["/firmware", "Firmware"],
  ["/sites", "Sites"],
  ["/users", "Users"],
  ["/settings", "Settings"],
];

async function api(path, options = {}) {
  const opts = Object.assign({ credentials: "same-origin", headers: {} }, options);
  if (opts.body && typeof opts.body !== "string") {
    opts.body = JSON.stringify(opts.body);
    opts.headers["Content-Type"] = "application/json";
  }
  const res = await fetch(path, opts);
  if (res.status === 401) {
    window.location.href = "/login";
    throw new Error("Sign in required");
  }
  const type = res.headers.get("content-type") || "";
  const data = type.includes("application/json") ? await res.json() : null;
  if (!res.ok) {
    throw new Error((data && data.error) || "Request failed");
  }
  return data;
}

async function loadShell(active) {
  const me = await api("/api/me");
  const links = NAV.map(([href, label]) => `<a href="${href}" class="${href === active ? "active" : ""}">${label}</a>`).join("");
  document.getElementById("topbar").innerHTML = `
    <div class="brand">Fleet<span>Ops</span> Console</div>
    <nav class="nav">${links}</nav>
    <div class="userbox"><span>${escapeHtml(me.fullName)} &middot; ${escapeHtml(me.role)}</span><button id="logout">Sign out</button></div>`;
  document.getElementById("logout").addEventListener("click", async () => {
    await fetch("/api/session", { method: "DELETE", credentials: "same-origin" });
    window.location.href = "/login";
  });
  return me;
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
}

function formatTime(value) {
  if (!value) return "";
  return new Date(value).toLocaleString();
}

function statusBadge(device) {
  if (device.status === "decommissioned") return '<span class="badge grey">Decommissioned</span>';
  if (device.networkIsolated) return '<span class="badge red">Isolated</span>';
  return device.online ? '<span class="badge green">Online</span>' : '<span class="badge amber">Offline</span>';
}

function showNotice(id, message, ok) {
  const el = document.getElementById(id);
  el.textContent = message;
  el.className = "notice " + (ok ? "ok" : "error");
}
