/* Athanor — the code's sky (Suivi, Delivery): a project's git history drawn as a map of its files, folders as branches
   and files as stars, kept live and silent while the pilot works, its point going to the files Claude reads and
   writes between two commits; a replay started by a click (a few soft tones once its sound is turned on) goes back
   to the live view, or ends on the delivery (a project reopened: each delivery in turn). The data: GET
   /api/projets/{nom}/replay (replay.go): commits, milestones, quota waits, deliveries; /activite: Claude's tool
   calls at the end of the cycle's logs. Nothing asks Claude. */
"use strict";

const creerCiel = (() => {
  const KINDS = [["go", "Go", "#4fd1e8"], ["ts", "TypeScript", "#5b9dff"], ["js", "JavaScript", "#f2c14e"], ["test", "Tests", "#a98bff"], ["css", "CSS", "#ef6fa8"], ["html", "HTML", "#ff7a59"], ["md", "Markdown", "#9fb3cc"], ["img", "Images", "#a6d65e"], ["conf", "Config", "#f2923f"], ["autre", "Other", "#6b7788"]];
  const COUL = Object.fromEntries(KINDS.map((k) => [k[0], k[2]]));
  const nomKind = (k) => { const n = KINDS.find((x) => x[0] === k)[1]; return n === "Other" ? t("Other") : n; };
  const kind = (p) => {
    const e = (p.split(".").pop() || "").toLowerCase(), base = p.split("/").pop();
    if (/(_test\.go|\.(test|spec)\.[tj]sx?|_test\.py)$/.test(p) || /(^|\/)tests?\//.test(p)) return "test";
    if (e === "go") return "go";
    if (e === "ts" || e === "tsx") return "ts";
    if (["js", "mjs", "cjs", "jsx"].includes(e)) return "js";
    if (["css", "scss", "sass", "less"].includes(e)) return "css";
    if (["html", "htm", "vue", "svelte"].includes(e)) return "html";
    if (["md", "txt", "rst"].includes(e)) return "md";
    if (["png", "svg", "ico", "jpg", "jpeg", "gif", "webp", "avif"].includes(e)) return "img";
    if (["json", "yml", "yaml", "toml", "mod", "sum", "rc", "cmd", "sh", "ps1", "syso", "lock", "ini", "cfg", "xml", "gradle"].includes(e) || base.startsWith(".") || base === "Dockerfile" || base === "Makefile") return "conf";
    return "autre";
  };
  // the replay's speed follows the number of commits: x1 up to 20, x10 at 200, x20 at 500, x30 at 1500, smoothly in
  // between; beyond 1500 in proportion, so a replay lasts about 35 s whatever the size
  const REPERES = [[20, 1], [200, 10], [500, 20], [1500, 30]];
  const vitesseAuto = (n) => {
    if (n <= 20) return 1;
    if (n >= 1500) return (30 * n) / 1500;
    for (let i = 1; i < REPERES.length; i++) if (n <= REPERES[i][0]) { const [a, va] = REPERES[i - 1], [b, vb] = REPERES[i]; return va * Math.pow(vb / va, Math.log(n / a) / Math.log(b / a)); }
  };
  console.assert(vitesseAuto(20) === 1 && Math.round(vitesseAuto(200)) === 10 && Math.round(vitesseAuto(500)) === 20 && Math.round(vitesseAuto(1500)) === 30 && vitesseAuto(3000) === 60, "vitesseAuto");
  const VITESSES = [1, 3, 10, 20, 30];
  const R0 = 4.2, BASE = 700; // a file's spacing in its folder; ms per commit at x1
  const T = { coche: 1900, fin: 3000 }; // the finale, in ms: the stars line up into one bar, the tick draws
  const QUOTA = "#f2a93b";
  const reduit = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const etoiles = Array.from({ length: 170 }, (_, i) => { let s = (i + 1) * 7919; const r = () => (s = (s * 16807) % 2147483647) / 2147483647; return [r(), r(), r() * 0.9 + 0.2]; });
  const clamp = (x) => Math.max(0, Math.min(1, x));
  const easeInOut = (x) => (x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2);
  const backOut = (x) => Math.max(0, 1 + 2.7 * Math.pow(x - 1, 3) + 1.7 * Math.pow(x - 1, 2)); // 0 at x=0 can round to -6e-15
  const langue = () => document.documentElement.lang || "en";
  const premier = (s) => (langue() === "fr" ? s.replace(/\b1 (?=[a-zéû])/, "1er ") : s);
  const heure = (x) => new Date(x * 1000).toLocaleTimeString(langue(), { hour: "2-digit", minute: "2-digit" });
  const dureeTxt = (min) => (min >= 60 ? `${Math.floor(min / 60)} h ${String(Math.round(min % 60)).padStart(2, "0")}` : t("{0} min", [Math.round(min)]));
  const nombre = (n) => n.toLocaleString(langue());
  const fmt = (n) => (n >= 10000 ? Math.round(n / 1000) + " k" : nombre(n));
  const dateLongue = (x) => premier(new Date(x * 1000).toLocaleString(langue(), { weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }));
  const jour = (x) => premier(new Date(x * 1000).toLocaleDateString(langue(), { day: "numeric", month: "long" }));
  const echap = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const memo = (k, v) => { try { if (v === undefined) return localStorage.getItem(k); localStorage.setItem(k, v); } catch (e) { /* storage unavailable */ } return null; };
  const ICONE_SON = '<svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9h4l5-4v14l-5-4H4z" fill="currentColor"/><path d="M16 8.5a5 5 0 0 1 0 7M18.5 6a8.5 8.5 0 0 1 0 12" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>';
  const ICONE_MUET = '<svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9h4l5-4v14l-5-4H4z" fill="currentColor"/><path d="M16.5 9.5l5 5m0-5l-5 5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>';
  const ICONE_REJOUER = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12a8 8 0 1 0 2.4-5.7M4 4v4.5h4.5" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICONE_PAUSE = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z" fill="currentColor"/></svg>';
  const ICONE_LIRE = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 4.5v15l12-7.5z" fill="currentColor"/></svg>';

  // the sound: a few soft pure tones, only in a replay a click started, off until its button turns it on; one context for the page
  const SON = { ctx: null, on: memo("ciel-son") === "1", master: null };
  function contexte() { // created on the click that starts a replay: a browser lets sound start only then
    if (!SON.on) return null;
    try {
      if (!SON.ctx) {
        const AC = window.AudioContext || window.webkitAudioContext;
        if (!AC) return null;
        const c = new AC(), comp = c.createDynamicsCompressor();
        comp.threshold.value = -14; comp.knee.value = 10; comp.ratio.value = 3;
        SON.master = c.createGain(); SON.master.gain.value = 0.8; SON.master.connect(comp); comp.connect(c.destination);
        // a little room around the tones: a generated impulse response
        const ir = c.createBuffer(2, c.sampleRate * 2, c.sampleRate), salle = c.createConvolver(), humide = c.createGain();
        for (let ch = 0; ch < 2; ch++) { const d = ir.getChannelData(ch); for (let i = 0; i < d.length; i++) d[i] = (Math.random() * 2 - 1) * Math.pow(1 - i / d.length, 3); }
        salle.buffer = ir; humide.gain.value = 0.3; SON.master.connect(salle); salle.connect(humide); humide.connect(c.destination);
        SON.ctx = c;
      }
      if (SON.ctx.state === "suspended") SON.ctx.resume().catch(() => {});
    } catch (e) { SON.ctx = null; }
    return SON.ctx;
  }
  function ton(f, at, o = {}) {
    const c = SON.ctx, { a = 0.004, h = 0, d = 0.3, v = 0.1, out = SON.master } = o, osc = c.createOscillator(), g = c.createGain();
    osc.type = "sine"; osc.frequency.setValueAtTime(f, at);
    g.gain.setValueAtTime(0.0001, at); g.gain.linearRampToValueAtTime(v, at + a);
    if (h) g.gain.setValueAtTime(v, at + a + h);
    g.gain.exponentialRampToValueAtTime(0.0001, at + a + h + d);
    osc.connect(g); g.connect(out); osc.start(at); osc.stop(at + a + h + d + 0.05);
  }
  function couper(g) { if (!g || !SON.ctx) return; try { g.gain.setTargetAtTime(0, SON.ctx.currentTime, 0.02); setTimeout(() => { try { g.disconnect(); } catch (e) { /* gone */ } }, 400); } catch (e) { /* gone */ } }

  return function creer({ nom, titre = "", jusqua = 0, total = 0 }) {
    const el = document.createElement("div");
    el.className = "ciel";
    el.innerHTML = `<canvas class="ciel-scene" role="img" aria-label="${echap(t("The project's files drawn as a sky that grows commit after commit"))}"></canvas>
      <div class="ciel-charge">${echap(t("Loading the history…"))}</div>
      <div class="ciel-haut"><div><div class="ciel-ligne-etat"><span class="ciel-etat" role="status"></span><span class="ciel-quand"></span></div>
        <div class="ciel-attente" hidden><svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="none" stroke="currentColor" stroke-width="2"/><line class="ciel-aiguille h" x1="12" y1="12" x2="12" y2="7.5" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/><line class="ciel-aiguille" x1="12" y1="12" x2="12" y2="4.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg><span class="ciel-a-texte"></span></div></div>
        <div class="ciel-compteurs"><div><b class="ciel-n-commits">0</b><span>${echap(t("commits"))}</span></div><div><b class="ciel-n-fichiers">0</b><span>${echap(t("files"))}</span></div><div><b class="ciel-n-lignes">0</b><span>${echap(t("lines"))}</span></div><div><b class="ciel-n-jalons">0</b><span>${echap(t("milestones"))}</span></div></div></div>
      <div class="ciel-info" role="status" hidden></div>
      <div class="ciel-chapitre" aria-live="polite"><span class="ciel-c-quoi"></span><b class="ciel-c-titre"></b><span class="ciel-c-sous"></span><i></i></div>
      <div class="ciel-fin ciel-fin-haut" hidden><svg width="44" height="44" viewBox="0 0 48 48" aria-hidden="true"><circle cx="24" cy="24" r="22" pathLength="1"/><path d="M15 24.5l6.5 6.5L34 18" pathLength="1"/></svg><h3>${echap(t("Delivered"))}</h3><p class="ciel-f-ligne"></p></div>
      <div class="ciel-fin ciel-fin-bas" hidden><div class="ciel-f-cles"></div><div class="ciel-f-chiffres"></div><p class="ciel-f-suite"></p><button type="button" class="ciel-plein ciel-g-rejouer">${ICONE_REJOUER} ${echap(t("Replay"))}</button></div>
      <div class="ciel-bas"><div class="ciel-legende"></div><div class="ciel-commit"><span class="ciel-puce" hidden></span><span class="ciel-msg"></span></div>
        <div class="ciel-barre"><button type="button" class="ciel-lecture"></button><canvas class="ciel-frise" aria-label="${echap(t("The commits in order: click to jump to a moment"))}"></canvas>
          <select class="ciel-vitesse" aria-label="${echap(t("Replay speed"))}"></select><button type="button" class="ciel-son"></button><button type="button" class="ciel-direct" hidden>${echap(t("Back to live"))}</button></div></div>`;
    const q = (c) => el.querySelector(".ciel-" + c);
    // the theme's colours, read as the sky draws: it follows a theme changed while it runs (defaults: detached)
    const style = getComputedStyle(el), coul = (v, d) => style.getPropertyValue(v).trim() || d;
    const teintes = () => ({ fond: coul("--panel", "#12151b"), encre: coul("--ink", "#e6ebf3"), mu: coul("--muted", "#97a3b6"), accent: coul("--accent", "#3fc6a5"), ok: coul("--ok", "#3fc6a5") });
    // a light theme: the stars painted, not added as light (white would wash them out)
    const clair = (c) => /^#[0-9a-f]{6}$/i.test(c) && [1, 3, 5].reduce((a, i) => a + parseInt(c.slice(i, i + 2), 16), 0) > 382;
    console.assert(clair("#ffffff") && clair("#fffdf8") && !clair("#12151b") && !clair("color-mix(x)"), "clair");
    let te = teintes();
    const cv = q("scene"), ctx = cv.getContext("2d"), fr = q("frise"), fx = fr.getContext("2d");
    // "direct": the project as it is now, kept up to date and silent; "replay": started by a click, with sound once turned on
    let mode = "direct", C = [], vivant = 0, idx = 0, files = new Map(), root, ghosts = [], beams = [], jalons = 0, chapitreT = 0, totalJalons = 0;
    let W = 0, H = 0, dpr = 1, playing = true, speed = 1, acc = 0, last = performance.now(), banniereA = -1e9, attente = null, attenteIdx = -1, fin = null, finPrevue = 0;
    let boucleOn = false, ferme = false, charge = false, demande = null, demandeLe = 0, derniereRep = null, police = "sans-serif", teteVue = "";
    const son = { dernier: 0, cloche: 0, busAttente: null, busFin: null };
    const comet = { x: 0, y: 0, tx: 0, ty: 0, trail: [] }, cam = { x: 0, y: 0, s: 1, tx: 0, ty: 0, ts: 1, my: 0 };
    // the sky moved and zoomed by hand (offset in px, zoom ×1 to ×4), back to normal a moment after it is let go
    const tire = { x: 0, y: 0, z: 1, x0: 0, y0: 0, d0: 0, z0: 1, m: [0, 0], lache: -1e9, doigts: new Map(), dep: [0, 0] }, RETOUR = 1200;
    const PRES = 1.5; // the view, a little closer than the whole map, follows the point
    const info = { quoi: "", o: null, f: null }; // the card of what was tapped: a live point ("pt"), a star ("f"), a folder ("n", f: the star under the finger)
    const echelle = () => cam.s * tire.z;
    let rouvertSans = false;
    const complet = () => !rouvertSans && vivant > 0 && !!C[vivant - 1].l; // delivered, and not reopened since
    // live, between two commits: what Claude does now. The lead is the comet; pts: the other points (a parallel
    // worker "M4", a sub-agent "M4>ab12cd34" tied to who started it, another computer "pc:<name>"); file: each point's
    // actions still to show; vus: the last line seen of each log; fantomes: files written, not committed yet; ondes: commands
    const vif = { file: new Map(), vus: null, actif: false, le: 0, demande: null, pts: new Map(), fantomes: new Map(), ondes: [] };
    const hache = (s) => [...s].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 6283, 7) / 1000; // an angle of its own

    const ac = () => (SON.on && mode === "replay" && SON.ctx && SON.ctx.state !== "closed" ? SON.ctx : null);
    const bus = () => { const c = ac(); if (!c) return null; const g = c.createGain(); g.connect(SON.master); return g; };
    const doux = (f, at, v, d) => ton(f, at, { a: 0.02, d, v });
    const sons = {
      commit() { const x = ac(); if (!x) return; const at = x.currentTime; if (at - son.dernier < (speed >= 10 ? 0.14 : 0.08)) return; son.dernier = at; const v = speed >= 10 ? 0.04 : 0.055; ton(392, at, { a: 0.003, d: 0.09, v }); ton(784, at, { a: 0.002, d: 0.05, v: v * 0.35 }); }, // a short tick sounds softer than a held tone of the same gain: louder, with its octave, so it sits level with the bells
      jalon() { const x = ac(); if (!x) return; const at = x.currentTime; if (at - son.cloche < 1.2) return; son.cloche = at; doux(220, at, 0.04, 1.8); doux(329.63, at + 0.12, 0.03, 2.2); },
      quota(duree) { const x = ac(); if (!x) return; couper(son.busAttente); const b = (son.busAttente = bus()); ton(110, x.currentTime, { a: 0.5, h: Math.max(0.1, duree - 1), d: 0.5, v: 0.035, out: b }); },
      livraison() { const x = ac(); if (!x) return; const at = x.currentTime; doux(146.83, at, 0.045, 2); doux(220, at + 0.12, 0.035, 2.4); },
      aJour() { const x = ac(); if (!x) return; doux(220, x.currentTime, 0.035, 2); },
      fin() { const x = ac(); if (!x || reduit) return; couper(son.busFin); const b = (son.busFin = bus()), at = x.currentTime + T.coche / 1000; [146.83, 220, 369.99, 587.33].forEach((f, k) => ton(f, at + k * 0.04, { a: 0.5, h: 0.4, d: 3, v: 0.03, out: b })); },
    };
    function majSon() { const b = q("son"), l = SON.on ? t("Mute the replay") : t("Sound on for the replay"); b.innerHTML = SON.on ? ICONE_SON : ICONE_MUET; b.setAttribute("aria-label", l); b.title = l; }
    function basculerSon() { SON.on = !SON.on; memo("ciel-son", SON.on ? "1" : "0"); if (SON.on) contexte(); else if (SON.ctx) SON.ctx.suspend().catch(() => {}); majSon(); }

    // ---------------------------------------------------------------- the map: folders as branches, files as stars
    function reset() { fermerInfo(); root = { name: "", chemin: "", kids: new Map(), files: [], x: 0, y: 0, tx: 0, ty: 0, depth: 0, w: 0 }; files = new Map(); ghosts = []; beams = []; idx = 0; jalons = 0; attente = null; attenteIdx = -1; }
    function dossier(path) {
      let n = root;
      if (!path) return n;
      for (const part of path.split("/")) {
        let k = n.kids.get(part);
        if (!k) { k = { name: part, chemin: (n.chemin ? n.chemin + "/" : "") + part, kids: new Map(), files: [], x: n.x, y: n.y, tx: n.x, ty: n.y, depth: n.depth + 1, w: 0 }; n.kids.set(part, k); }
        n = k;
      }
      return n;
    }
    function appliquer(c, now, instant) {
      const touches = [];
      let structure = false;
      for (const [p, a, d, st] of c.f) {
        let f = files.get(p);
        if (st === "D") {
          if (f) { files.delete(p); f.dir.files.splice(f.dir.files.indexOf(f), 1); if (!instant) ghosts.push({ ...f, dead: now }); structure = true; }
          continue;
        }
        if (!f) {
          const i = p.lastIndexOf("/"), n = dossier(i < 0 ? "" : p.slice(0, i));
          f = { p, k: kind(p), dir: n, lines: 0, x: n.x, y: n.y, tx: n.x, ty: n.y, born: instant ? -1e9 : now, hit: -1e9 };
          n.files.push(f); files.set(p, f); structure = true;
        }
        f.lines = Math.max(1, f.lines + a - d);
        if (!instant) f.hit = now;
        touches.push(f);
      }
      if (c.j) jalons = Math.max(jalons + 1, c.j.rang || 0); // the plan's rank: milestones older than their proofs counted
      return { touches, structure };
    }
    const rayon = (n) => R0 * Math.sqrt(n.files.length + 1) + 4;
    function poids(n) { n.w = n.files.length; for (const k of n.kids.values()) n.w += poids(k); return n.w; }
    function placer(n, x, y, ang, span) {
      n.tx = x; n.ty = y;
      n.files.forEach((f, i) => { const r = R0 * Math.sqrt(i + 0.6), a = i * 2.39996 + n.depth; f.tx = x + Math.cos(a) * r; f.ty = y + Math.sin(a) * r; });
      const kids = [...n.kids.values()].filter((k) => k.w > 0);
      if (!kids.length) return;
      const ws = kids.map((k) => Math.pow(k.w, 0.6)), tot = ws.reduce((a, b) => a + b, 0);
      let cumul = 0;
      kids.forEach((k, i) => {
        const a = ang - span / 2 + (span * (cumul + ws[i] / 2)) / tot, d = rayon(n) + rayon(k) + 26 + (k.kids.size ? 14 : 0);
        cumul += ws[i];
        placer(k, x + Math.cos(a) * d, y + Math.sin(a) * d, a, Math.min(Math.PI * 0.85, (span * ws[i]) / tot + 0.9));
      });
    }
    function noeuds(n, out = []) { out.push(n); for (const k of n.kids.values()) if (k.w > 0) noeuds(k, out); return out; }
    const dansCiel = (e) => e.getBoundingClientRect().top - el.getBoundingClientRect().top;
    function cadrer() {
      let x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9;
      for (const n of noeuds(root)) { const r = rayon(n); x0 = Math.min(x0, n.tx - r); y0 = Math.min(y0, n.ty - r); x1 = Math.max(x1, n.tx + r); y1 = Math.max(y1, n.ty + r); }
      // 28 under the figures: room for the top folder's name, drawn above its stars
      const haut = dansCiel(q("haut")) + q("haut").offsetHeight + 28, bas = H - dansCiel(q("bas")) + 8, ah = Math.max(80, H - haut - bas);
      const plafond = files.size < 60 ? 3.2 : 2.4;
      cam.ts = Math.min(plafond, PRES * Math.min(plafond, (W - 40) / Math.max(1, x1 - x0), ah / Math.max(1, y1 - y0)));
      cam.tx = (x0 + x1) / 2; cam.ty = (y0 + y1) / 2; cam.my = haut + ah / 2; cam.b = [x0, y0, x1, y1]; cam.ah = ah;
    }
    function suivre() { // the view goes with the point, never past the map's edges (a map smaller than the view: its middle)
      if (!cam.b) return;
      const [x0, y0, x1, y1] = cam.b, dans = (v, a, b, m) => (b - a <= 2 * m ? (a + b) / 2 : Math.max(a + m, Math.min(b - m, v)));
      cam.tx = dans(comet.tx, x0, x1, (W - 40) / 2 / cam.ts); cam.ty = dans(comet.ty, y0, y1, cam.ah / 2 / cam.ts);
    }
    function relayout() { poids(root); placer(root, 0, 0, -Math.PI / 2, Math.PI * 2); cadrer(); }
    function figer() { for (const n of noeuds(root)) { n.x = n.tx; n.y = n.ty; } for (const f of files.values()) { f.x = f.tx; f.y = f.ty; } cam.x = cam.tx; cam.y = cam.ty; cam.s = cam.ts; }
    const totalLignes = () => { let l = 0; for (const f of files.values()) l += f.lines; return l; };
    function hud(c) {
      q("n-commits").textContent = idx < vivant ? nombre(idx) + " / " + nombre(vivant) : nombre(vivant);
      q("n-fichiers").textContent = fmt(files.size);
      q("n-lignes").textContent = fmt(totalLignes());
      q("n-jalons").textContent = jalons;
      if (!c) return;
      if (!attente) q("quand").textContent = dateLongue(c.t);
      q("puce").hidden = !c.j; q("puce").textContent = c.j ? c.j.n : "";
      q("msg").textContent = c.m;
    }
    function carte(cls, quoi, grand, sous) { // a chapter card on the left edge, while the map keeps going
      const ch = q("chapitre");
      q("c-quoi").textContent = quoi; q("c-titre").textContent = grand; q("c-sous").textContent = sous || "";
      ch.className = "ciel-chapitre " + cls; void ch.offsetWidth; ch.classList.add("vue");
      clearTimeout(chapitreT); chapitreT = setTimeout(() => ch.classList.remove("vue"), cls === "jalon" ? 1900 : 2800);
    }
    function pas(now) {
      const c = C[idx], r = appliquer(c, now, false);
      idx++;
      if (r.structure) relayout();
      if (r.touches.length) {
        comet.tx = r.touches.reduce((a, f) => a + f.tx, 0) / r.touches.length;
        comet.ty = r.touches.reduce((a, f) => a + f.ty, 0) / r.touches.length;
        beams = r.touches.slice(0, 40).map((f) => ({ f, t: now }));
      }
      sons.commit();
      hud(c);
      if (c.r !== undefined) { // reopened after a delivery
        const avant = C.slice(0, idx - 1).filter((x) => x.l).pop();
        carte("rouvert", t("Reopened after delivery {0}", [avant ? avant.l : 1]), c.r || t("Reopened"), t("The pilot takes the project up again."));
      } else if (c.l && idx < vivant) { // a delivery the project went on after
        carte("livraison", t("Delivery {0}, {1}", [c.l, dateLongue(c.t)]), t("Delivered"), t("{0} milestones, {1} commits", [jalons, nombre(idx)])); sons.livraison();
      } else if (c.j && now - banniereA > 2200) {
        banniereA = now;
        carte("jalon", t("{0}, milestone {1} of {2}", [c.j.n, jalons, Math.max(jalons, totalJalons)]), c.j.t || c.j.n);
        sons.jalon();
      }
      frise();
    }
    function finAttente() { attente = null; q("attente").hidden = true; el.classList.remove("en-attente"); }
    function aller(k) {
      reset(); finir(); finAttente(); couper(son.busAttente); son.busAttente = null;
      const now = performance.now();
      for (let i = 0; i < k; i++) appliquer(C[i], now, true);
      idx = k; relayout(); figer();
      const der = k ? C[k - 1].f.map((e) => files.get(e[0])).filter(Boolean) : []; // where the last commit worked
      comet.x = comet.tx = der.length ? der.reduce((a, f) => a + f.tx, 0) / der.length : cam.tx;
      comet.y = comet.ty = der.length ? der.reduce((a, f) => a + f.ty, 0) / der.length : cam.ty; comet.trail = [];
      suivre(); cam.x = cam.tx; cam.y = cam.ty;
      q("chapitre").classList.remove("vue");
      hud(C[Math.max(0, k - 1)]); frise();
    }
    function frise() { // only the commits that exist yet: a project in progress has no future
      const w = fr.clientWidth, h = fr.clientHeight, n = vivant;
      if (!w || !n) return;
      if (fr.width !== Math.round(w * dpr)) { fr.width = Math.round(w * dpr); fr.height = Math.round(h * dpr); }
      fx.setTransform(dpr, 0, 0, dpr, 0, 0); fx.clearRect(0, 0, w, h);
      const bw = w / n, tf = teintes();
      for (let i = 0; i < n; i++) {
        const c = C[i], v = c.f.reduce((a, e) => a + e[1] + e[2], 0), bh = Math.max(2, Math.min(1, Math.log10(1 + v) / 4) * (h - 10));
        fx.fillStyle = i < idx ? tf.accent : "rgba(150,170,200,.28)";
        fx.fillRect(i * bw + (bw > 6 ? 1 : 0), h - bh, Math.max(1, bw - (bw > 6 ? 2 : 0.3)), bh);
        if (c.j) { fx.fillStyle = tf.encre; fx.globalAlpha = i < idx ? 1 : 0.35; fx.fillRect(i * bw, 0, Math.max(1.5, Math.min(bw, 4)), 4); fx.globalAlpha = 1; }
        if (c.q) { fx.fillStyle = QUOTA; fx.fillRect(Math.max(0, i * bw - 2), 0, 3, h); }
        if (c.l) { fx.fillStyle = tf.ok; fx.fillRect(Math.min(w - 3, (i + 1) * bw - 1), 0, 3, h); }
      }
      fx.fillStyle = tf.encre; fx.fillRect(Math.min(w - 2, idx * bw), 0, 2, h);
    }
    const ecran = (x, y) => [W / 2 + (x - cam.x) * echelle() + tire.x, cam.my + (y - cam.y) * echelle() + tire.y];
    const tailleEtoile = (f) => Math.max(0.8, (1.1 + Math.log2(1 + f.lines) * 0.26) * Math.max(0.55, Math.min(2.2, cam.s)) * Math.sqrt(tire.z)); // zoomed: further apart more than bigger
    function fond() {
      ctx.globalCompositeOperation = "source-over"; ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, cv.width, cv.height); // whole pixels: W × dpr can end on half of one (125 %), never cleared
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      te = teintes(); ctx.fillStyle = te.encre;
      for (const [sx, sy, a] of etoiles) { ctx.globalAlpha = a * 0.3; ctx.fillRect(sx * W, sy * H, 1.2, 1.2); }
      ctx.globalAlpha = 1;
    }
    function dessiner(now, dt) {
      const e = Math.min(1, (dt / 1000) * 5), ec = Math.min(1, (dt / 1000) * 2.2);
      suivre();
      cam.x += (cam.tx - cam.x) * ec; cam.y += (cam.ty - cam.y) * ec; cam.s += (cam.ts - cam.s) * ec;
      if (!tire.doigts.size && now - tire.lache > RETOUR) { const k = reduit ? 1 : Math.min(1, (dt / 1000) * 5); tire.x -= tire.x * k; tire.y -= tire.y * k; tire.z += (1 - tire.z) * k; }
      const ns = noeuds(root);
      for (const n of ns) { n.x += (n.tx - n.x) * e; n.y += (n.ty - n.y) * e; }
      for (const f of files.values()) { f.x += (f.tx - f.x) * e; f.y += (f.ty - f.y) * e; }
      fond();
      const terne = attente ? 0.45 : 1;
      ctx.strokeStyle = te.mu; ctx.globalAlpha = 0.3 * terne; ctx.lineWidth = 1; ctx.beginPath();
      const lien = (n) => { for (const k of n.kids.values()) if (k.w > 0) { const [a, b] = ecran(n.x, n.y), [c, d] = ecran(k.x, k.y); ctx.moveTo(a, b); ctx.lineTo(c, d); lien(k); } };
      lien(root); ctx.stroke(); ctx.globalAlpha = 1;
      const peint = clair(te.fond);
      ctx.globalCompositeOperation = peint ? "source-over" : "lighter";
      for (const f of files.values()) {
        const [x, y] = ecran(f.x, f.y), pop = backOut(Math.min(1, (now - f.born) / 450)), chaud = Math.max(0, 1 - (now - f.hit) / 1400), lu = f.lu ? Math.max(0, 1 - (now - f.lu) / 1600) : 0;
        const r = tailleEtoile(f) * pop;
        ctx.fillStyle = COUL[f.k];
        if (chaud > 0) { ctx.globalAlpha = chaud * 0.32 * terne; ctx.beginPath(); ctx.arc(x, y, r * (2 + chaud * 3), 0, 7); ctx.fill(); }
        ctx.globalAlpha = (peint ? 0.9 : 0.55 + chaud * 0.45) * terne; ctx.beginPath(); ctx.arc(x, y, r, 0, 7); ctx.fill();
        if (chaud > 0.5) { ctx.fillStyle = "#fff"; ctx.globalAlpha = chaud - 0.5; ctx.beginPath(); ctx.arc(x, y, r * 0.55, 0, 7); ctx.fill(); }
        if (lu > 0) { ctx.strokeStyle = COUL[f.k]; ctx.lineWidth = 1.2; ctx.globalAlpha = lu * 0.7 * terne; ctx.beginPath(); ctx.arc(x, y, r * 2.2 + (1 - lu) * 4, 0, 7); ctx.stroke(); } // read: a light ring
      }
      for (const [p, g] of mode === "direct" && idx >= vivant ? vif.fantomes : []) { // written, not committed yet: a dashed star in its folder
        if (files.has(p) || now - g.t > 9e5) { vif.fantomes.delete(p); continue; } // committed, or forgotten a quarter of an hour
        const [x, y] = ecran(...place(g)), r = Math.max(2.2, 2.4 * Math.sqrt(cam.s * tire.z)), k = Math.max(0, 1 - (now - g.t) / 1400);
        ctx.strokeStyle = ctx.fillStyle = COUL[g.k]; ctx.lineWidth = 1.2; ctx.setLineDash([2, 2]); ctx.globalAlpha = 0.8 * terne;
        ctx.beginPath(); ctx.arc(x, y, r * 1.6, 0, 7); ctx.stroke(); ctx.setLineDash([]);
        ctx.globalAlpha = (0.35 + 0.5 * k) * terne; ctx.beginPath(); ctx.arc(x, y, r * (0.7 + k), 0, 7); ctx.fill();
      }
      ghosts = ghosts.filter((g) => now - g.dead < 700);
      for (const g of ghosts) { const [x, y] = ecran(g.x, g.y), k = (now - g.dead) / 700; ctx.globalAlpha = 1 - k; ctx.fillStyle = "#ff6b6b"; ctx.beginPath(); ctx.arc(x, y, 3 * (1 - k) + 0.5, 0, 7); ctx.fill(); }
      if (vivant) {
        comet.x += (comet.tx - comet.x) * Math.min(1, (dt / 1000) * 4); comet.y += (comet.ty - comet.y) * Math.min(1, (dt / 1000) * 4);
        const [cx, cy] = ecran(comet.x, comet.y), cc = attente ? QUOTA : te.accent;
        comet.trail.push([cx, cy]); if (comet.trail.length > 22) comet.trail.shift();
        ctx.strokeStyle = cc; ctx.lineWidth = 1.2;
        for (const b of beams) { const k = (now - b.t) / 900; if (k >= 1) continue; const [x, y] = ecran(b.f.x, b.f.y); ctx.globalAlpha = (1 - k) * 0.45; ctx.beginPath(); ctx.moveTo(cx, cy); ctx.lineTo(x, y); ctx.stroke(); }
        comet.trail.forEach(([x, y], i) => { ctx.globalAlpha = (i / comet.trail.length) * 0.35; ctx.fillStyle = cc; ctx.beginPath(); ctx.arc(x, y, 2 + i * 0.18, 0, 7); ctx.fill(); });
        comet.sx = cx; comet.sy = cy;
        if (mode === "direct" && idx >= vivant) points(now, dt, cc);
        vif.ondes = vif.ondes.filter((o) => now - o.t < 1100); // a command: rings around the point that runs it
        ctx.strokeStyle = cc; ctx.lineWidth = 1.2;
        for (const o of vif.ondes) { const k = (now - o.t) / 1100; ctx.globalAlpha = (1 - k) * 0.5; ctx.beginPath(); ctx.arc(o.pt.sx, o.pt.sy, 7 + k * 26, 0, 7); ctx.stroke(); }
        const pulse = attente || (mode === "direct" && idx >= vivant) ? 0.6 + 0.4 * Math.sin(now / 180) : 1; // live: Claude waits where it last worked
        ctx.fillStyle = cc; ctx.globalAlpha = 0.25 * pulse; ctx.beginPath(); ctx.arc(cx, cy, 16, 0, 7); ctx.fill();
        ctx.globalAlpha = 1; ctx.fillStyle = attente ? "#ffe3b5" : "#eafff8"; ctx.beginPath(); ctx.arc(cx, cy, 4.5, 0, 7); ctx.fill();
      }
      ctx.globalCompositeOperation = "source-over"; ctx.globalAlpha = 1;
      if (attente) { // the quota wait: the edges warm up
        const g = ctx.createRadialGradient(W / 2, H / 2, Math.min(W, H) * 0.35, W / 2, H / 2, Math.max(W, H) * 0.75);
        g.addColorStop(0, "rgba(242,169,59,0)"); g.addColorStop(1, `rgba(242,169,59,${0.18 + 0.04 * Math.sin(now / 300)})`);
        ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
      }
      ctx.font = `600 13px ${police}`; ctx.textAlign = "center"; ctx.lineWidth = 4; ctx.strokeStyle = te.fond; ctx.fillStyle = te.encre; ctx.globalAlpha = 0.85 * terne;
      const nomme = (n) => (n.depth ? (n.depth <= 2 && n.w >= (files.size < 60 ? 1 : 4)) || rayon(n) * echelle() >= 24 : n.files.length > 0); // a deeper folder once it is big enough on screen
      for (const n of ns) if (nomme(n)) { const [x, y] = ecran(n.x, n.y), ty = y - rayon(n) * echelle() - 8, s = n.depth ? n.name : titre || nom; ctx.strokeText(s, x, ty); ctx.fillText(s, x, ty); }
      if (vif.pts.size && mode === "direct" && idx >= vivant) { // who each point is: its milestone, its kind, its computer
        ctx.font = `700 12px ${police}`; ctx.textAlign = "left"; ctx.lineWidth = 4;
        for (const p of vif.pts.values()) if (p.nom && p.sx !== undefined) { ctx.globalAlpha = p.fin ? Math.max(0, 1 - (now - p.fin) / 900) : p.sous ? 0.85 : 1; ctx.fillStyle = te.encre;
          const g = p.sx + 11 + ctx.measureText(p.nom).width > W - 4, lx = g ? p.sx - 11 : p.sx + 11; // by the right edge: on its left
          ctx.textAlign = g ? "right" : "left"; ctx.strokeText(p.nom, lx, p.sy - 9); ctx.fillText(p.nom, lx, p.sy - 9); }
      }
      ctx.globalAlpha = 1;
    }

    // ---------------------------------------------------------------- the finale: every star lines up into one bar, the project's make-up
    function mise(F) { // everything that depends on the panel's size
      const hb = dansCiel(q("haut")) + q("haut").firstElementChild.offsetHeight, n = Math.max(1, F.pts.length);
      F.bw = Math.min(560, W - 48); F.x0 = (W - F.bw) / 2; F.y = Math.min(H - Math.min(250, H * 0.5), Math.max(H * 0.46, hb + Math.min(200, H * 0.4))); F.pas = F.bw / n;
      q("fin-haut").style.bottom = H - F.y + 24 + "px"; q("fin-bas").style.top = F.y + 22 + "px";
    }
    function remplirFin() {
      const vus = C.slice(0, vivant), der = vus[vus.length - 1], n = der.l || 1;
      const iAvant = vus.slice(0, -1).map((c) => !!c.l).lastIndexOf(true), avant = iAvant >= 0 ? vus[iAvant] : null;
      const rouvert = avant ? vus.slice(iAvant + 1).find((c) => c.r !== undefined) : null, qs = vus.filter((c) => c.q), min = (der.t - vus[0].t) / 60;
      q("f-ligne").textContent = `${titre || nom}, ${dateLongue(der.t)}`;
      const compte = {}; for (const f of files.values()) compte[f.k] = (compte[f.k] || 0) + 1;
      q("f-cles").innerHTML = Object.entries(compte).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([k, c]) => `<span><i style="background:${COUL[k]}"></i>${echap(nomKind(k))} ${Math.max(1, Math.round((c * 100) / files.size))} %</span>`).join("");
      const ch = [[nombre(jalons), t("milestones")], [nombre(vus.length), t("commits")], [nombre(files.size), t("files")], [nombre(totalLignes()), t("lines")], [min >= 2880 ? t("{0} days", [Math.round(min / 1440)]) : dureeTxt(min), ""]];
      if (qs.length) ch.push([dureeTxt(qs.reduce((a, c) => a + c.q, 0)), t("of quota wait")]); // a git history alone doesn't know the quota waits
      q("f-chiffres").replaceChildren(...ch.map(([v, l]) => { const d = document.createElement("span"), b = document.createElement("b"); b.textContent = v; d.append(b, l); return d; }));
      q("f-suite").textContent = q("f-suite").title = avant ? (rouvert && rouvert.r ? t("Delivery {0}. Reopened after the one of {1} for: {2}.", [n, jour(avant.t), rouvert.r.charAt(0).toLowerCase() + rouvert.r.slice(1)]) : t("Delivery {0}. Reopened after the one of {1}.", [n, jour(avant.t)])) : ""; // cut to two lines (app.css)
    }
    function lancerFin(now, instant) {
      const compte = {}; for (const f of files.values()) compte[f.k] = (compte[f.k] || 0) + 1;
      const pts = [...files.values()].sort((p, o) => compte[o.k] - compte[p.k] || p.k.localeCompare(o.k) || o.lines - p.lines)
        .map((f, i, tous) => { const [x, y] = ecran(f.x, f.y); return { x, y, r: tailleEtoile(f), c: COUL[f.k], depart: (i / tous.length) * 450 + Math.random() * 120 }; });
      const liens = [], lien = (n) => { for (const k of n.kids.values()) if (k.w > 0) { liens.push([...ecran(n.x, n.y), ...ecran(k.x, k.y)]); lien(k); } };
      lien(root);
      fin = { t0: reduit || instant ? now - 20000 : now, pts, liens };
      el.classList.add("en-fin"); q("chapitre").classList.remove("vue");
      remplirFin();
      for (const c of ["fin-haut", "fin-bas"]) { const e = q(c); e.classList.remove("vue"); e.classList.toggle("instant", !!instant || reduit); e.hidden = false; }
      mise(fin);
      if (!instant) sons.fin();
    }
    function finir() { fin = null; finPrevue = 0; el.classList.remove("en-fin"); for (const c of ["fin-haut", "fin-bas"]) { q(c).hidden = true; q(c).classList.remove("vue"); } couper(son.busFin); son.busFin = null; }
    function dessinerFin(now) {
      const F = fin, k0 = now - F.t0, VOL = 1200;
      fond();
      const lf = 1 - clamp(k0 / 700); // the sky's branches fade out
      if (lf > 0) { ctx.strokeStyle = te.mu; ctx.globalAlpha = 0.3 * lf; ctx.lineWidth = 1; ctx.beginPath(); for (const [x1, y1, x2, y2] of F.liens) { ctx.moveTo(x1, y1); ctx.lineTo(x2, y2); } ctx.stroke(); ctx.globalAlpha = 1; }
      F.pts.forEach((s, i) => {
        const k = easeInOut(clamp((k0 - s.depart) / VOL)), tx = F.x0 + (i + 0.5) * F.pas;
        ctx.fillStyle = s.c;
        if (k >= 1) { ctx.globalAlpha = 1; ctx.fillRect(F.x0 + i * F.pas, F.y - 2, F.pas + 0.6, 4); return; } // landed: a slice of the bar
        const r = s.r + (2 - s.r) * k;
        ctx.globalAlpha = 0.85 + 0.15 * k; ctx.beginPath(); ctx.arc(s.x + (tx - s.x) * k, s.y + (F.y - s.y) * k, r, 0, 7); ctx.fill();
      });
      ctx.globalAlpha = 1;
      if (k0 >= T.coche && !F.vue) { F.vue = 1; q("fin-haut").classList.add("vue"); q("fin-bas").classList.add("vue"); }
      if (k0 >= T.fin && !F.fini) { F.fini = 1; if (mode === "replay") { mode = "direct"; playing = true; majEtat(); } } // the replay has caught up with the live view
    }

    // ---------------------------------------------------------------- the two modes
    function auBout(now) { // the playhead has reached the last commit there is
      if (complet()) { finPrevue = now + 900; return; }
      if (mode === "replay") { sons.aJour(); mode = "direct"; playing = true; carte("direct", t("You are up to date"), t("Live"), t("The pilot is still working on this project.")); majEtat(); }
    }
    function boucle(now) {
      if (ferme || !el.isConnected) { boucleOn = false; return; } // off the page: started again by placer()
      const dt = Math.min(64, now - last); last = now;
      if (fin) { dessinerFin(now); requestAnimationFrame(boucle); return; }
      if (attente) {
        const p = clamp((now - attente.debut) / attente.duree);
        q("quand").textContent = dateLongue(attente.t0 + (attente.t1 - attente.t0) * p);
        if (p >= 1) { finAttente(); acc = BASE; }
      } else if (playing && idx < vivant) {
        const v = mode === "replay" ? speed : 1;
        acc += dt * v;
        while (acc >= BASE && idx < vivant) {
          const c = C[idx];
          if (c.q && attenteIdx !== idx) { // the pilot waited for the quota before this commit
            attenteIdx = idx; acc = 0;
            const t0 = idx ? C[idx - 1].t : c.t - c.q * 60;
            attente = { debut: now, duree: 2800 / Math.sqrt(v), t0, t1: t0 + c.q * 60 };
            q("a-texte").textContent = t("Quota reached: the pilot waits {0}, resumes at {1}.", [dureeTxt(c.q), heure(t0 + c.q * 60)]);
            q("attente").hidden = false; el.classList.add("en-attente");
            sons.quota(attente.duree / 1000);
            break;
          }
          acc -= BASE; pas(now);
        }
        if (idx >= vivant && !attente) auBout(now);
      }
      if (finPrevue && now >= finPrevue) { finPrevue = 0; if (idx >= vivant && complet()) lancerFin(now, false); }
      if (mode !== "direct") vif.file.clear();
      else if (!attente) {
        for (const [q, l] of vif.file) { const pt = q ? vif.pts.get(q) : comet; if (pt && now < (pt.prochain || 0)) continue; agir(l.shift(), now); if (!l.length) vif.file.delete(q); } // each point its own pace
        for (const p of vif.pts.values()) if (p.pc && now >= (p.prochain || 0)) { // another computer: from one file of its milestone to the next
          p.prochain = now + 4000;
          const f = p.fichiers.length ? p.fichiers[(p.i = ((p.i ?? -1) + 1) % p.fichiers.length)] : "", st = f && files.get(f);
          if (st) { p.tx = st.tx; p.ty = st.ty; st.lu = now; } else if (f) [, , p.tx, p.ty] = place({ p: f, a: hache(f) });
        }
      }
      dessiner(now, dt);
      if (info.o) { if (infoVivante()) placerInfo(); else fermerInfo(); }
      requestAnimationFrame(boucle);
    }
    function majEtat() {
      const e = q("etat"), l = complet() ? C[vivant - 1].l : 0;
      e.className = "ciel-etat " + (mode === "replay" ? "replay" : l ? "livre" : "direct");
      e.textContent = mode === "replay" ? t("Replaying") : l ? (l > 1 ? t("Delivered, delivery {0}", [l]) : t("Delivered")) : t("Live");
      q("direct").hidden = mode !== "replay";
      const b = q("lecture"), enLecture = mode === "replay" && idx < vivant;
      b.innerHTML = enLecture ? (playing ? ICONE_PAUSE : ICONE_LIRE) : `${ICONE_REJOUER} ${echap(t("Replay"))}`;
      b.classList.toggle("ciel-plein", !enLecture);
      b.setAttribute("aria-label", enLecture ? (playing ? t("Pause") : t("Play")) : t("Replay the project from the start"));
    }
    function vitesses() {
      const s = q("vitesse"), v = s.value || "auto";
      s.innerHTML = `<option value="auto">${echap(t("Auto (×{0})", [Math.max(1, Math.round(vitesseAuto(vivant)))]))}</option>` + VITESSES.map((x) => `<option value="${x}">×${x}</option>`).join("");
      s.value = v;
    }
    const choisie = () => (q("vitesse").value === "auto" ? vitesseAuto(vivant) : Number(q("vitesse").value));
    function rejouer() { // started by a click: the only time the sound plays
      if (!vivant) return;
      mode = "replay"; contexte(); vitesses(); speed = choisie();
      if (reduit) { aller(vivant); mode = "direct"; playing = true; if (complet()) lancerFin(performance.now(), true); majEtat(); return; }
      aller(0); playing = true; acc = BASE; majEtat();
    }
    function direct() { mode = "direct"; aller(vivant); playing = true; if (complet()) lancerFin(performance.now(), true); majEtat(); }
    function taille() {
      const w = el.clientWidth, h = el.clientHeight;
      if (!w || !h) return;
      dpr = Math.min(2, window.devicePixelRatio || 1); W = w; H = h;
      cv.width = Math.round(W * dpr); cv.height = Math.round(H * dpr); fr.width = 0;
      if (vivant) { cadrer(); frise(); }
      if (fin) mise(fin);
    }

    // ---------------------------------------------------------------- the data: the project's history, then only what is new
    // annoter: the milestones, quota waits, deliveries and reopenings put on the commits they belong to
    function annoter(d) {
      const pref = (a, b) => !!a && !!b && (a.startsWith(b) || b.startsWith(a));
      const indice = (h) => C.findIndex((c) => pref(c.h, h));
      for (const c of C) { delete c.j; delete c.q; delete c.l; delete c.r; }
      for (const j of d.jalons || []) { // the plan's title without its id, already said above it ("M1, milestone 1 of 5")
        const i = indice(j.commit);
        if (i >= 0) C[i].j = { n: j.n, t: String(j.t || "").replace(new RegExp("^" + j.n + "\\s*[:.\\-–—]?\\s+"), ""), rang: j.rang };
      }
      totalJalons = Math.max(d.total || total, C.filter((c) => c.j).length);
      rouvertSans = !jusqua && !!d.rouvert; // reopened: live, even before its first new commit
      for (const a of d.attentes || []) {
        const debut = Date.parse(a.debut) / 1000, finA = Date.parse(a.fin) / 1000, c = C.find((x) => x.t >= finA);
        if (c && finA > debut) c.q = (c.q || 0) + (finA - debut) / 60;
      }
      const livs = (d.livraisons || []).map((l) => ({ ...l, i: indice(l.commit) })).filter((l) => l.i >= 0);
      livs.forEach((l, k) => {
        C[l.i].l = l.n;
        const suivante = C[l.i + 1];
        if (suivante && (k + 1 < livs.length || d.rouvert)) suivante.r = k + 1 < livs.length ? livs[k + 1].raison || "" : d.reouverture || ""; // what the work after this delivery was for
      });
      const der = C[C.length - 1];
      if (der && !jusqua && d.livre && !d.rouvert && !der.l) { // delivered: the present is the delivery (a commit made after it, e.g. its report, included)
        const lv = livs[livs.length - 1];
        if (lv) delete C[lv.i].l;
        der.l = lv ? lv.n : 1;
      }
      if (jusqua) { const l = livs.find((x) => x.n === jusqua); if (l) C.length = l.i + 1; if (C.length) C[C.length - 1].l = jusqua; }
    }
    async function maj(force) {
      if (ferme || demande || (!force && Date.now() - demandeLe < 10000)) return;
      demandeLe = Date.now();
      const depuis = !jusqua && C.length ? teteVue : ""; // the HEAD seen: what a merge brings (a worker, another computer) comes too, whatever its date
      demande = api("projets/" + encodeURIComponent(nom) + "/replay" + (depuis ? "?depuis=" + encodeURIComponent(depuis) : ""), "GET", undefined, nom)
        .then((d) => recevoir(d, depuis))
        .catch(() => { if (!charge) q("charge").textContent = t("Could not read the project's history."); })
        .finally(() => { demande = null; });
    }
    function recevoir(d, depuis) {
      if (ferme) return;
      teteVue = d.tete || "";
      const nouveaux = d.commits || [];
      const memes = depuis && d.suite && !nouveaux.length && JSON.stringify([d.jalons, d.attentes, d.livraisons, d.livre, d.rouvert]) === derniereRep;
      derniereRep = JSON.stringify([d.jalons, d.attentes, d.livraisons, d.livre, d.rouvert]);
      if (memes) return;
      const etaitComplet = complet();
      C = depuis && d.suite ? C.concat(nouveaux) : nouveaux;
      annoter(d);
      const avant = vivant;
      vivant = C.length;
      q("charge").hidden = !!vivant;
      if (!vivant) { q("charge").textContent = t("No commit yet: the first one will appear here."); el.classList.add("vide"); majEtat(); return; }
      el.classList.remove("vide");
      const presents = new Set(C.flatMap((c) => c.f.map((e) => kind(e[0]))));
      q("legende").innerHTML = KINDS.filter((k) => presents.has(k[0])).map((k) => `<span><i style="background:${k[2]}"></i>${echap(nomKind(k[0]))}</span>`).join("");
      vitesses(); if (mode !== "replay") speed = choisie();
      if (!charge || !(depuis && d.suite)) { // first look, or a history rewritten: the present at once
        charge = true; taille(); aller(vivant); mode = "direct"; playing = true;
        if (complet()) lancerFin(performance.now(), true); // a delivered project opens on its delivery
      } else if (mode === "direct") {
        if (fin && (vivant > avant || !complet())) aller(idx); // reopened after its delivery: back to its map
        else if (!fin && complet() && !etaitComplet && idx >= vivant) finPrevue = performance.now() + 900;
        playing = true; // the new commits come in one by one, at the live pace
      }
      hud(); frise(); majEtat();
    }

    // ---------------------------------------------------------------- live: what Claude does between two commits
    async function activite() {
      if (ferme || vif.demande || jusqua || !charge || !vivant || mode !== "direct" || fin) return;
      if (!vif.actif && Date.now() - vif.le < 12000) return; // the pilot stopped: asked again now and then
      vif.le = Date.now();
      vif.demande = api("projets/" + encodeURIComponent(nom) + "/activite", "GET", undefined, nom).then((d) => {
        const now = performance.now(), pcs = new Set();
        vif.actif = !!d.actif; vif.ia = d.ia;
        for (const x of d.pcs || []) { // the team's other computers at work: a ring on their milestone's files
          const q = "pc:" + x.nom;
          if (!vif.pts.has(q)) vif.pts.set(q, { x: root.tx, y: root.ty, tx: root.tx, ty: root.ty, pc: true, ne: now, t: now });
          Object.assign(vif.pts.get(q), { nom: x.nom + " · " + x.jalon, fichiers: x.fichiers || [] }); pcs.add(q);
        }
        for (const [q, p] of vif.pts) if (p.pc ? !pcs.has(q) : !vif.actif) vif.pts.delete(q);
        if (!vif.actif) { vif.file.clear(); vif.fantomes.clear(); vif.vus = null; comet.hist = []; return; }
        const premiere = !vif.vus, vus = vif.vus || {};
        for (const a of d.a || []) {
          const i = a.id.lastIndexOf(":"), j = a.id.slice(0, i), n = Number(a.id.slice(i + 1));
          if (n <= vus[j]) continue;
          vus[j] = n;
          const q = a.q || "", l = vif.file.get(q) || [];
          l.push(a); if (l.length > (premiere ? 1 : 4)) l.shift(); // a burst: its last few, the point does not lag behind
          vif.file.set(q, l);
        }
        vif.vus = vus;
      }).catch(() => {}).finally(() => { vif.demande = null; });
    }
    // a file not in the sky yet goes in the deepest of its folders the sky has, at a place of its own
    function place(g) { // where it is, then where it goes
      let n = root;
      for (const part of g.p.split("/").slice(0, -1)) { const k = n.kids.get(part); if (!k || !k.w) break; n = k; }
      const d = rayon(n) + 7, cx = Math.cos(g.a) * d, cy = Math.sin(g.a) * d;
      return [n.x + cx, n.y + cy, n.tx + cx, n.ty + cy];
    }
    const parent = (p) => (p.parent ? vif.pts.get(p.parent) || comet : comet);
    function point(q, n, now) { // the lead's comet, or the point of a worker or a sub-agent, made where who started it is
      if (!q) return comet;
      let p = vif.pts.get(q);
      if (!p || p.fin) {
        const i = q.lastIndexOf(">"), sous = i >= 0, pa = sous ? point(q.slice(0, i), "", now) : comet, d = sous ? 18 / echelle() : 0, a = hache(q);
        p = { x: pa.x, y: pa.y, tx: pa.x + Math.cos(a) * d, ty: pa.y + Math.sin(a) * d, trail: [], sous, parent: sous ? q.slice(0, i) : "", nom: sous ? "" : q, ne: now };
        vif.pts.set(q, p);
      }
      if (n && p.sous) p.nom = n;
      p.t = now;
      return p;
    }
    function agir(a, now) {
      const pt = point(a.q, a.n, now);
      pt.prochain = now + 650;
      if (a.k !== "fin") { pt.hist = [a, ...(pt.hist || [])].slice(0, 6); if (info.o === pt) remplirInfo(); } // the card tells them
      if (a.k === "cmd") { // a ripple, on the first file it names that the sky draws (replay.go fichiersCommande)
        const i = (a.f || []).findIndex((p) => files.has(p)), f = i >= 0 && files.get(a.f[i]);
        if (f) { pt.tx = f.tx; pt.ty = f.ty; if (a.e && i === 0) f.hit = now; else f.lu = now; }
        vif.ondes.push({ t: now, pt }); return;
      }
      if (a.k === "agent") { const s = point(a.s, a.n, now); if (a.d) s.tache = a.d; return; } // a sub-agent leaves its parent
      if (a.k === "fin") { const s = vif.pts.get(a.s); if (s && !s.fin) s.fin = now; return; } // it has answered: back into its parent
      const f = files.get(a.p);
      if (f) { pt.tx = f.tx; pt.ty = f.ty; if (a.k === "ecrit") f.hit = now; else f.lu = now; vif.fantomes.delete(a.p); return; }
      if (a.k !== "ecrit") return; // read outside what git keeps: nothing to point at
      const g = vif.fantomes.get(a.p) || { p: a.p, k: kind(a.p), a: hache(a.p) };
      g.t = now; vif.fantomes.set(a.p, g);
      [, , pt.tx, pt.ty] = place(g);
    }
    // the other points, live: a worker (a smaller comet, its milestone), a sub-agent (a dot tied to who started it, its
    // kind), another computer of the team (a ring); quiet for long, or answered, they go
    function points(now, dt, cc) {
      const k = Math.min(1, (dt / 1000) * 4);
      for (const [q, p] of vif.pts) {
        if (!p.pc && !p.fin && now - p.t > (p.sous ? 120000 : 300000)) p.fin = now;
        if (p.fin && now - p.fin > 900) { vif.pts.delete(q); continue; }
        if (p.fin) { const pa = parent(p); p.tx = pa.x; p.ty = pa.y; }
        p.x += (p.tx - p.x) * k; p.y += (p.ty - p.y) * k;
        [p.sx, p.sy] = ecran(p.x, p.y);
      }
      // painted over the stars, each in a ring of the sky's own colour: they stand out from the files around them
      const op = ctx.globalCompositeOperation, rond = (x, y, r) => { ctx.beginPath(); ctx.arc(x, y, r, 0, 7); };
      ctx.globalCompositeOperation = "source-over";
      for (const p of vif.pts.values()) {
        const a = p.fin ? Math.max(0, 1 - (now - p.fin) / 900) : Math.min(1, (now - p.ne) / 400), x = p.sx, y = p.sy, pouls = 0.75 + 0.25 * Math.sin(now / 260 + (p.ne || 0));
        if (p.pc) { ctx.fillStyle = te.fond; ctx.globalAlpha = 0.9 * a; rond(x, y, 10); ctx.fill(); ctx.strokeStyle = ctx.fillStyle = te.encre; ctx.lineWidth = 2; ctx.globalAlpha = a; rond(x, y, 7.5); ctx.stroke(); rond(x, y, 3); ctx.fill(); continue; }
        if (p.sous) {
          const pa = parent(p);
          ctx.strokeStyle = cc; ctx.lineWidth = 1.4; ctx.setLineDash([4, 3]); ctx.globalAlpha = 0.7 * a; ctx.beginPath(); ctx.moveTo(pa.sx, pa.sy); ctx.lineTo(x, y); ctx.stroke(); ctx.setLineDash([]);
          ctx.fillStyle = cc; ctx.globalAlpha = 0.25 * a * pouls; rond(x, y, 11); ctx.fill();
          ctx.fillStyle = te.fond; ctx.globalAlpha = a; rond(x, y, 7); ctx.fill();
          ctx.lineWidth = 2; ctx.globalAlpha = a; rond(x, y, 5); ctx.stroke(); ctx.fillStyle = cc; rond(x, y, 2.2); ctx.fill();
          continue;
        }
        ctx.fillStyle = cc;
        p.trail.push([x, y]); if (p.trail.length > 14) p.trail.shift();
        p.trail.forEach(([tx, ty], i) => { ctx.globalAlpha = (i / p.trail.length) * 0.4 * a; rond(tx, ty, 1.8 + i * 0.18); ctx.fill(); });
        ctx.globalAlpha = 0.3 * a * pouls; rond(x, y, 15); ctx.fill();
        ctx.fillStyle = te.fond; ctx.globalAlpha = a; rond(x, y, 8); ctx.fill();
        ctx.fillStyle = cc; rond(x, y, 6); ctx.fill(); ctx.fillStyle = "#fff"; ctx.globalAlpha = 0.9 * a; rond(x, y, 2.4); ctx.fill();
      }
      ctx.globalCompositeOperation = op;
    }

    // ---------------------------------------------------------------- what a tap shows: who a point is and what it does, a file, a folder
    const enDirect = () => mode === "direct" && idx >= vivant;
    function viser(x, y) { // a live point first, then a folder's cluster (the deepest that holds the tap) with the star under the finger, else a star
      const d = (sx, sy) => Math.hypot(sx - x, sy - y);
      if (enDirect()) {
        const p = [comet, ...vif.pts.values()].filter((o) => o.sx !== undefined && !o.fin).sort((a, b) => d(a.sx, a.sy) - d(b.sx, b.sy))[0];
        if (p && d(p.sx, p.sy) < 20) return ["pt", p];
      }
      let f = null, fd = 1e9;
      for (const g of files.values()) { const e = d(...ecran(g.x, g.y)); if (e < fd) { f = g; fd = e; } }
      const sous = f && fd < Math.max(12, tailleEtoile(f) + 6) ? f : null;
      const n = noeuds(root).filter((o) => o.files.length && d(...ecran(o.x, o.y)) < rayon(o) * echelle() + 6).pop();
      return n ? ["n", n, sous] : sous ? ["f", sous] : null;
    }
    const action = (a) => a.k === "lit" ? t("Reads ") + a.p : a.k === "ecrit" ? t("Writes ") + a.p
      : a.k === "cmd" ? t("Runs: ") + ([a.d, ...(a.f || []).slice(0, 2)].filter(Boolean).join(" · ") || t("a command"))
      : (t("Sub-agent ") + (a.n || "")).trim() + (a.d ? " · " + a.d : "");
    function remplirInfo() {
      const o = info.o;
      let titre1 = "", sous = "", liste = [], fichier = "";
      if (info.quoi === "f") { titre1 = o.p; sous = nomKind(o.k) + " · " + t("{0} lines", [nombre(o.lines)]); }
      else if (info.quoi === "n") { // its stars: how many, of which kinds
        const c = {}; for (const g of o.files) c[g.k] = (c[g.k] || 0) + 1;
        titre1 = o.depth ? o.chemin + "/" : titre || nom;
        sous = [t("{0} files", [nombre(o.files.length)]), ...Object.entries(c).sort((a, b) => b[1] - a[1]).slice(0, 3).map(([k, v]) => nomKind(k) + " " + v)].join(" · ");
        if (info.f && files.get(info.f.p) === info.f) fichier = info.f.p.slice(o.chemin ? o.chemin.length + 1 : 0) + " · " + t("{0} lines", [nombre(info.f.lines)]);
      }
      else {
        if (o === comet) { titre1 = vif.ia ? t("The project lead") : t("Claude, the lead"); if (!vif.actif) sous = t("The pilot is not running: the point stays where the last commit worked."); }
        else if (o.pc) { titre1 = o.nom; sous = t("Another computer on this project, on its milestone's files"); }
        else if (o.sous) { titre1 = (t("Sub-agent ") + (o.nom || "")).trim(); sous = o.tache || ""; }
        else { titre1 = t("Worker ") + o.nom; sous = t("Builds milestone ") + o.nom; }
        liste = (o.hist || []).map(action);
        if (!liste.length && !sous) sous = t("Nothing seen yet in this cycle.");
      }
      q("info").innerHTML = `<button type="button" class="ciel-info-x" aria-label="${echap(t("Close"))}">×</button><b>${echap(titre1)}</b>${sous ? `<p>${echap(sous)}</p>` : ""}${fichier ? `<p class="ciel-info-f">${echap(fichier)}</p>` : ""}${liste.length ? `<ul>${liste.map((x, i) => `<li${i ? "" : ' class="maintenant"'}>${echap(x)}</li>`).join("")}</ul>` : ""}`;
    }
    function infoVivante() { // what the card tells about is still drawn
      const o = info.o;
      if (fin) return false;
      if (info.quoi === "f") return files.get(o.p) === o;
      if (info.quoi === "n") return o.w > 0;
      return enDirect() && (o === comet || (!o.fin && [...vif.pts.values()].includes(o)));
    }
    function placerInfo() { // by what it tells about, inside the sky
      const o = info.o, [x, y] = info.quoi === "pt" ? [o.sx, o.sy] : ecran(o.x, o.y), b = q("info"), w = b.offsetWidth, h = b.offsetHeight;
      const gx = Math.max(8, Math.min(W - w - 8, x + 14)), gy = Math.max(8, Math.min(H - h - 8, y - h - 14 >= 8 ? y - h - 14 : y + 14));
      b.style.transform = `translate(${Math.round(gx)}px, ${Math.round(gy)}px)`;
    }
    function fermerInfo() { info.o = info.f = null; info.quoi = ""; q("info").hidden = true; }

    // ---------------------------------------------------------------- the panel's life on the page
    q("vitesse").onchange = () => { speed = choisie(); };
    q("lecture").onclick = () => { if (mode !== "replay" || idx >= vivant) rejouer(); else { playing = !playing; majEtat(); } };
    q("g-rejouer").onclick = rejouer;
    q("direct").onclick = direct;
    q("son").onclick = basculerSon;
    const chercher = (ev) => { if (!vivant) return; const r = fr.getBoundingClientRect(); mode = "replay"; aller(Math.max(0, Math.min(vivant, Math.round(((ev.clientX - r.left) / r.width) * vivant)))); playing = false; majEtat(); };
    fr.addEventListener("pointerdown", (ev) => { fr.setPointerCapture(ev.pointerId); chercher(ev); });
    fr.addEventListener("pointermove", (ev) => { if (ev.buttons) chercher(ev); });
    // by hand: the mouse moves the sky a little, with more and more resistance, the wheel zooms where it points; two
    // fingers move it and zoom between them. RETOUR ms after it is let go, it goes back to normal. One finger still
    // scrolls the page and swipes to Progress (touch-action: pan-x pan-y), as a map in a page; full screen, it moves too.
    const borne = () => Math.max(1, Math.min(W, H) * 0.3 * tire.z), elastique = (d, L) => (L * d) / (Math.abs(d) + L);
    const dansBorne = (o, L) => Math.max(-0.95 * L, Math.min(0.95 * L, o));
    const inverse = (o, L) => { o = dansBorne(o, L); return (L * o) / (L - Math.abs(o)); }; // bounded: the panel may have shrunk
    const local = (ev) => { const r = cv.getBoundingClientRect(); return [ev.clientX - r.left, ev.clientY - r.top]; };
    function zoomer(z, qx, qy) { // the point under the pointer (or between the fingers) stays where it is
      z = Math.max(1, Math.min(4, z));
      const k = z / tire.z, L = Math.max(1, Math.min(W, H) * 0.3 * z);
      tire.x = dansBorne((qx - W / 2) * (1 - k) + tire.x * k, L); tire.y = dansBorne((qy - cam.my) * (1 - k) + tire.y * k, L); tire.z = z;
    }
    function ancrer() { // the move starts again from where the sky is, with the finger left (or the mouse)
      const p = [...tire.doigts.values()];
      if (p.length === 1) { const L = borne(); tire.x0 = p[0][0] - inverse(tire.x, L); tire.y0 = p[0][1] - inverse(tire.y, L); }
      if (p.length === 2) { tire.d0 = Math.hypot(p[0][0] - p[1][0], p[0][1] - p[1][1]) || 1; tire.z0 = tire.z; tire.m = [(p[0][0] + p[1][0]) / 2, (p[0][1] + p[1][1]) / 2]; }
    }
    cv.addEventListener("pointerdown", (ev) => {
      tire.dep = [ev.clientX, ev.clientY];
      if (ev.isPrimary) tire.doigts.clear(); // nothing else is down: a finger whose release was missed is gone
      if (ev.button || !vivant || fin || tire.doigts.size >= 2) return;
      tire.doigts.set(ev.pointerId, local(ev)); ancrer();
      cv.setPointerCapture(ev.pointerId); el.classList.add("tire");
    });
    // move and release on the document: Overview is rebuilt every 1.5 s and takes the sky out and back, its pointer
    // capture lost, so a finger lifted off the sky right after would never be seen by it (the sky then stuck, held)
    const bouger = (ev) => {
      if (!tire.doigts.has(ev.pointerId)) return;
      tire.doigts.set(ev.pointerId, local(ev));
      const p = [...tire.doigts.values()];
      if (p.length === 2) { // the point between the fingers follows them, then the zoom keeps it there
        const mx = (p[0][0] + p[1][0]) / 2, my = (p[0][1] + p[1][1]) / 2, L = borne();
        tire.x = dansBorne(tire.x + mx - tire.m[0], L); tire.y = dansBorne(tire.y + my - tire.m[1], L); tire.m = [mx, my];
        zoomer(tire.z0 * Math.hypot(p[0][0] - p[1][0], p[0][1] - p[1][1]) / tire.d0, mx, my);
      } else if (ev.pointerType !== "touch" || document.fullscreenElement === el) { const L = borne(); tire.x = elastique(p[0][0] - tire.x0, L); tire.y = elastique(p[0][1] - tire.y0, L); }
    };
    const lacher = (ev) => {
      if (!tire.doigts.delete(ev.pointerId)) return;
      tire.lache = performance.now(); ancrer();
      if (!tire.doigts.size) el.classList.remove("tire");
    };
    const gestes = [["pointermove", bouger], ["pointerup", lacher], ["pointercancel", lacher]];
    for (const [n, f] of gestes) document.addEventListener(n, f);
    cv.addEventListener("touchmove", (ev) => { if (tire.doigts.size > 1 && ev.cancelable) ev.preventDefault(); }, { passive: false }); // two fingers are the sky's: the page neither scrolls nor zooms
    cv.addEventListener("wheel", (ev) => {
      if (!vivant || fin) return;
      ev.preventDefault();
      zoomer(tire.z * Math.exp(-ev.deltaY * (ev.deltaMode ? 0.05 : 0.002)), ...local(ev));
      tire.lache = performance.now();
    }, { passive: false });
    // a tap (not a drag): what is under it, told in a card by it; a tap on it again or elsewhere closes it
    cv.addEventListener("click", (ev) => {
      if (fin || !vivant || Math.hypot(ev.clientX - tire.dep[0], ev.clientY - tire.dep[1]) > 8) return;
      const v = viser(...local(ev));
      if (!v || v[1] === info.o) { fermerInfo(); return; }
      [info.quoi, info.o, info.f] = v; remplirInfo(); q("info").hidden = false; placerInfo();
    });
    q("info").addEventListener("click", (ev) => { if (ev.target.closest(".ciel-info-x")) fermerInfo(); });
    console.assert(Math.abs(inverse(elastique(37, 90), 90) - 37) < 1e-9 && Math.abs(elastique(1e6, 90)) < 90, "elastique");
    const ro = new ResizeObserver(() => taille());
    ro.observe(el);
    const minuterie = setInterval(() => { if (el.isConnected && !document.hidden && !jusqua) { maj(); activite(); } }, 3000); // live: what Claude does; the new commits every 12 s or so (maj waits 10 s between two)
    majSon(); reset(); majEtat();
    return {
      el, rejouer,
      placer() { // put back in the page after a refresh rebuilt it: the sky goes on where it was
        police = getComputedStyle(el).fontFamily || police;
        taille();
        if (!boucleOn && !ferme) { boucleOn = true; last = performance.now(); requestAnimationFrame(boucle); }
        if (!jusqua || !charge) maj(!charge);
      },
      pleinEcran() { if (document.fullscreenElement === el) document.exitFullscreen().catch(() => {}); else if (el.requestFullscreen) el.requestFullscreen().catch(() => {}); },
      fermer() { ferme = true; for (const [n, f] of gestes) document.removeEventListener(n, f); clearInterval(minuterie); ro.disconnect(); clearTimeout(chapitreT); couper(son.busAttente); couper(son.busFin); el.remove(); },
    };
  };
})();
