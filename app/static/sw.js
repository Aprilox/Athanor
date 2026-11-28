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
self.addEventListener("push", (e) => {
  let m = {};
  try { m = e.data ? e.data.json() : {}; } catch (_) { m = { texte: e.data ? e.data.text() : "" }; }
  e.waitUntil(self.registration.showNotification(m.titre || "Athanor Hub", {
    body: m.texte || "", icon: "/icone-180.png", badge: "/badge-96.png", tag: m.tag || undefined,
    renotify: !!m.tag, data: { url: typeof m.url === "string" && m.url.startsWith("/") && !m.url.startsWith("//") ? m.url : "/#suivi" },
  }));
});
self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = (e.notification.data && e.notification.data.url) || "/#suivi"; // a bare "/" opens Home now, the Overview before
  e.waitUntil(self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((liste) => {
    for (const c of liste) {
      if (new URL(c.url).origin === self.location.origin && "focus" in c) return c.focus().then((f) => (f && "navigate" in f ? f.navigate(url) : f)).catch(() => {});
    }
    return self.clients.openWindow(url);
  }));
});
