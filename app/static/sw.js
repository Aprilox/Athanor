// (badge: the small icon of the phone's status bar, which Android draws from its shape only: white on
// transparent; the icon in colour shows in the notification itself)
// Athanor's service worker, on a paired device: its notifications (distance_push.go), and the page shown
// when Athanor is out of reach (its computer off, the tunnel down) instead of the browser's or Cloudflare's
// error. That page is kept at each opening that works; the app's own requests never go through the cache.
const CACHE = "athanor-hors-ligne", GARDES = ["/hors-ligne.html", "/app.css?hors-ligne", "/logo.svg?hors-ligne"];
const garder = () => caches.open(CACHE).then((c) => c.addAll(GARDES)).catch(() => {}); // a failed copy keeps the one before
const horsLigne = (r) => caches.match("/hors-ligne.html").then((p) => p || r || Response.error());
self.addEventListener("install", (e) => { self.skipWaiting(); e.waitUntil(garder()); });
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (u.origin !== self.location.origin) return;
  if (GARDES.includes(u.pathname + u.search)) return e.respondWith(caches.match(e.request).then((r) => r || fetch(e.request)));
  if (e.request.mode !== "navigate") return;
  // 502 and over: Cloudflare's answer with nothing behind the tunnel (502, 530…); a network error: no tunnel at all
  e.respondWith(fetch(e.request).then((r) => {
    if (r.status < 502) { e.waitUntil(garder()); return r; }
    return horsLigne(r);
  }, () => horsLigne()));
});
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
const page = (u) => typeof u === "string" && u.startsWith("/") && !u.startsWith("//") ? u : "";
self.addEventListener("push", (e) => {
  let m = {};
  try { m = e.data ? e.data.json() : {}; } catch (_) { m = { texte: e.data ? e.data.text() : "" }; }
  // its buttons (3.3.6, two at most; an iPhone shows none: a tap opens the page): open a page, close, or ask Athanor
  const actions = (Array.isArray(m.actions) ? m.actions : []).slice(0, 2).filter((a) => a && typeof a.action === "string" && typeof a.titre === "string");
  e.waitUntil(self.registration.showNotification(m.titre || "Athanor Hub", {
    body: m.texte || "", icon: "/icone-180.png", badge: "/badge-96.png", tag: m.tag || undefined,
    renotify: !!m.tag, actions: actions.map((a) => ({ action: a.action, title: a.titre })),
    data: { url: page(m.url) || "/#suivi", actions, jeton: typeof m.jeton === "string" ? m.jeton : "" },
  }));
});
const ouvrir = (url) => self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((liste) => {
  for (const c of liste) {
    if (new URL(c.url).origin === self.location.origin && "focus" in c) return c.focus().then((f) => (f && "navigate" in f ? f.navigate(url) : f)).catch(() => {});
  }
  return self.clients.openWindow(url);
});
self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const d = e.notification.data || {}, url = d.url || "/#suivi"; // a bare "/" opens Home now, the Overview before
  const a = (d.actions || []).find((x) => x.action === e.action);
  if (a && a.fermer) return;
  if (a && !a.url && d.jeton) {
    // done by Athanor with this device's key (its cookie) and the notification's single-use token; refused (locked, gone,
    // decided meanwhile) or out of reach: the page opens instead, where it can be done
    e.waitUntil(fetch("/api/push/action", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jeton: d.jeton, action: a.action }) })
      .then((r) => (r.ok ? r.json() : Promise.reject(r.status)))
      .then((r) => self.registration.showNotification(e.notification.title, { body: r.texte || "", icon: "/icone-180.png", badge: "/badge-96.png", tag: e.notification.tag || undefined, data: { url } }))
      .catch(() => ouvrir(url)));
    return;
  }
  e.waitUntil(ouvrir(page(a && a.url) || url));
});
