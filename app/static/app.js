/* Athanor — interface. Vanilla JS, no dependency. All strings go through t(). */
"use strict";

const CSRF = document.querySelector('meta[name="csrf"]').content;
// My Athanors (athanors.go): this page relayed by another Athanor, under its /athanors/<id>/. Every path asked is
// relative for it; the service worker and the notifications stay the other Athanor's (its own origin).
const RELAIS = location.pathname !== "/";
const $ = (s, r = document) => r.querySelector(s);
const h = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
// M239: a sober icon drawn by a CSS mask in the text colour (no emoji, no symbol font), hidden from screen readers
const ic = (n) => `<i class="ic ic-${n}" aria-hidden="true"></i>`;
// what this page may do: everything on the computer; on a paired device, what Remote › Permissions allows
const permis = (n) => !(etat.vue || {}).distant || !!((etat.vue || {}).permis_distance || {})[n];
// pilot phase (STATE.json) -> status dot class
const classePhase = (x) => x && x.imprevu ? "erreur" : !x || !x.actif ? "" : ({ travail: "travaille", quota: "quota", budget: "quota", attente_vous: "quota", erreur: "erreur", connexion: "erreur", entre_cycles: "entre_cycles" }[x.phase] || "travaille");
// escaped text with `code` spans rendered (the plan and requests are Markdown-ish)
const md = (s) => h(s).replace(/`([^`]+)`/g, "<code>$1</code>");
// a milestone as the pilot reports it is the full plan line: find its short title in the plan
// Milestone state for the plan lists: done, in progress (the first unchecked one, or in parallel mode
// every milestone a worker is building), or to do.
function etatDuJalon(j, premierLibre) {
  if (j.fait) return "coche";
  const ouvriers = (etat.vue && etat.vue.actif && etat.vue.etat && etat.vue.etat.ouvriers || "").split(/\s+/).filter(Boolean);
  if (ouvriers.length) {
    const m = j.titre.match(/^([A-Za-z]+\d+(?:[.\-]?[A-Za-z0-9]+)?)/);
    const id = m ? m[1].replace(/[^A-Za-z0-9_]/g, "_").slice(0, 20) : "";
    return id && ouvriers.includes(id) ? "en-cours" : "a-faire";
  }
  return premierLibre() ? "en-cours" : "a-faire";
}

// the milestones the pilot adds itself when a delivered project resumes: said in the page's language (PREFIXES)
const titrePlan = (s) => s.startsWith("Resume: ") ? t(s) : s;
function titreJalon(texte) {
  if (!texte) return "";
  texte = texte.replace(/^- \[[ xX]\] +/, "");
  const j = ((etat.vue && etat.vue.plan) || []).find((x) => x.complet === texte || texte.startsWith(x.complet) || x.complet.startsWith(texte));
  if (j) return titrePlan(j.titre);
  const coupe = texte.split(/ — | – /)[0];
  return coupe.length > 90 ? coupe.slice(0, 88) + "…" : coupe;
}
// A milestone: one line with its title; a click opens the details (files, dependencies, acceptance,
// notes) and the actions (move, remove) that edit PLAN.md. `etat.ouverts` remembers which are open.
function rendreJalon(j, etatJalon, compact) {
  const ico = j.fait ? ic("ok") : etatJalon === "en-cours" ? ic("lecture") : j.etape ? ic("losange") : ic("cercle");
  const cle = "jalon:" + (j.id || j.titre), ouvert = etat.ouverts.has(cle);
  const peutEditer = !j.fait && !(etatJalon === "en-cours" && etat.vue && etat.vue.actif); // "next up" while stopped is still editable
  const details = ouvert ? `<div class="jalon-details">
      ${j.etape && !j.fait ? `<div class="muet">${t("Next stage: planned in detail when the previous one is done.")}</div>` : ""}
      ${j.detail ? `<div>${md(j.detail)}</div>` : ""}
      ${j.fichiers ? `<div><span class="muet">${t("Files")}</span> <code>${h(j.fichiers)}</code></div>` : ""}
      ${j.depend && j.depend.length ? `<div><span class="muet">${t("Depends on")}</span> ${j.depend.map((d) => `<code>${h(d)}</code>`).join(" ")}</div>` : ""}
      ${j.acceptation ? `<div><span class="muet">${t("Acceptance")}</span> ${md(j.acceptation)}</div>` : ""}
      ${j.notes && j.notes.length ? `<ul class="jalon-notes">${j.notes.map((n) => `<li>${md(n)}</li>`).join("")}</ul>` : ""}
      ${j.id ? `<div class="ligne jalon-actions">
        ${peutEditer ? `<button class="btn btn-petit" data-jalon="${h(j.id)}" data-jalon-action="monter" title="${h(t("Move up"))}">${ic("haut")}</button><button class="btn btn-petit" data-jalon="${h(j.id)}" data-jalon-action="descendre" title="${h(t("Move down"))}">${ic("descendre")}</button><button class="btn btn-petit btn-danger" data-jalon="${h(j.id)}" data-jalon-action="retirer">${t("Remove from the plan")}</button>` : `<span class="muet petit">${j.fait ? t("Done: it stays in the plan.") : t("Being built: stop after the cycle to change it.")}</span>`}
      </div>` : ""}
    </div>` : "";
  return `${j.vague ? `<li class="vague">${h(j.vague)}</li>` : ""}<li class="${etatJalon} ${ouvert ? "ouvert" : ""}${j.etape ? " etape" : ""}" data-jalon-cle="${h(cle)}"><span class="jalon-ico">${ico}</span><div class="jalon-corps"><div class="jalon-titre"><span class="jalon-texte">${md(titrePlan(j.titre))}</span><span class="jalon-chevron">${ouvert ? ic("bas") : ic("droite")}</span></div>${details}</div></li>`;
}

// A plan in stages (a large request): "Stage 2/5 · " before its progress, from the project's view.
const texteEtape = (x) => x && x.etapes ? t("Stage {0}/{1}", [x.etape, x.etapes]) + " · " : "";

// The plan's list: the milestones the pilot archived (done long ago) are folded into one line that opens them.
function listePlan(plan, compact) {
  let premier = true;
  const archives = plan.filter((j) => j.archive), reste = plan.filter((j) => !j.archive);
  const ouvert = etat.ouverts.has("plan:archives");
  const ligne = (j) => rendreJalon(j, etatDuJalon(j, () => premier ? (premier = false, true) : false), compact);
  const tete = archives.length ? `<li class="coche plan-archives" data-plan-archives><span class="jalon-ico">${ic("ok")}</span><div class="jalon-corps"><div class="jalon-titre">${tn(archives.length, "1 milestone done earlier", "{0} milestones done earlier", [archives.length])}<span class="jalon-chevron">${ouvert ? ic("bas") : ic("droite")}</span></div></div></li>` : "";
  return tete + (ouvert ? archives.map(ligne).join("") : "") + reste.map(ligne).join("");
}

// Auto-scroll of the log (follows the new lines) and of the plan (keeps the milestone being built in view):
// one small switch each, remembered on this computer. Scrolling up in the log pauses it, back at the end resumes it.
function lireDefilAuto() {
  const d = { journal: true, plan: false };
  try { Object.assign(d, JSON.parse(localStorage.getItem("athanor.defilAuto") || "{}")); } catch (e) { /* storage off */ }
  return d;
}
function ecrireDefilAuto() { try { localStorage.setItem("athanor.defilAuto", JSON.stringify(etat.defilAuto)); } catch (e) { /* storage off */ } }
// a mouse with its wheel: scrolling (not a download)
const ICONE_DEFIL = '<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><rect x="4.25" y="1.75" width="7.5" height="12.5" rx="3.75" fill="none" stroke="currentColor" stroke-width="1.5"/><path class="molette" d="M8 4.6v2.3" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>';
function boutonDefil(quoi) {
  const actif = etat.defilAuto[quoi];
  const titre = quoi === "plan" ? (actif ? t("Auto-scroll on: the plan keeps the milestone being built in view. Click to turn it off.") : t("Auto-scroll off: the plan stays where you leave it. Click to follow the milestone being built."))
    : (actif ? t("Auto-scroll on: the log follows the new lines. Click to turn it off (scrolling up pauses it too).") : t("Auto-scroll off: the log stays where you leave it. Click to follow the new lines."));
  return `<button type="button" class="defil-auto ${actif ? "actif" : ""}" data-defil="${quoi}" title="${h(titre)}" aria-label="${h(titre)}" aria-pressed="${actif}">${ICONE_DEFIL}<span>${t("Auto-scroll")}</span></button>`;
}

// ----------------------------------------------------------------------------- state
const etat = {
  pieces: {}, // files waiting to be attached, per form
  pvTic: 0, srvEtatTic: 0, hubTic: 0, suiviTic: 0, suivi: null, hubSig: "", accueilTexte: "", preRempli: null, pvAnnonces: {}, pvSignature: "",
  pvForm: {}, // answers being written on the For you page (text and secret values, per task; memory only)
  apprForm: {}, // choices being made on an approval of For you (vault entry, variable; never the password)
  // page: none until naviguer() reads the address (no flash of another page at load)
  page: "", projet: "", vue: null, verrouille: false, langue: "en", theme: document.documentElement.dataset.theme || "", accent: document.documentElement.dataset.accent || "", assistant: -1, visite: -1, demarrage: {},
  dernierJournal: 0, evenements: [], ouverts: new Set(),
  filtres: { pilote: true, texte: true, outil: true, resultat: false, sous_agent: true, brut: false }, recherche: "",
  tacheChoisie: null, verifChoisie: null, envSecrets: false, defilAuto: lireDefilAuto(), srvTic: 0, explorateur: "", selecteurOuvert: false, rechercheProjet: "",
};

// ----------------------------------------------------------------------------- api
function messageDe(r) {
  if (!r) return "";
  if (r.message_key) return t(r.message_key, r.args || []);
  return r.message || "";
}
// projet: the project the call is for, the selected one by default; an action that waits before its call (Start's
// GitHub check) gives the one it was clicked on, or another project chosen meanwhile would get it
async function api(chemin, methode = "GET", corps, projet = etat.projet) {
  if (methode !== "GET") { etat.hubLu = 0; etat.ecritLe = Infinity; } // a change: the next lireHub() asks again; ecritLe: see rafraichir
  if (projet) chemin += (chemin.includes("?") ? "&" : "?") + "p=" + encodeURIComponent(projet);
  // Athanor stopped or out of reach: said in plain words, never the browser's "Failed to fetch" (M313b3)
  const r = await fetch("api/" + chemin, {
    method: methode, headers: { "X-Athanor": CSRF, "Content-Type": "application/json" },
    body: corps === undefined ? undefined : JSON.stringify(corps),
  }).catch(() => { throw new Error(t("Athanor no longer answers.")); }).finally(() => { if (methode !== "GET") etat.ecritLe = Date.now(); });
  const data = await r.json().catch(() => ({}));
  if (r.status === 403 && data.erreur_key === "Request refused (origin)") rechargerApresRedemarrage();
  if (r.status === 401 && data.erreur_key === "Not paired") { afficherNonAppaire(); throw new Error(t("Not paired")); }
  if (r.status === 401 && data.erreur_key === "Locked") { etat.verrouille = true; afficherVerrou(); throw new Error(t("Locked")); }
  if (!r.ok) throw Object.assign(new Error(data.erreur_key ? t(data.erreur_key, data.args || []) : (data.erreur || t("Error {0}", [r.status]))), { data });
  return data;
}
// Athanor restarted (an update, a stop then a start): a new secret header, this page's is refused. The page again, with
// the new one (a paired device goes on as before). Once in 30 s: a page refused for another reason never reloads in a
// loop (no storage: no reload).
function rechargerApresRedemarrage() {
  try {
    if (Date.now() - Number(sessionStorage.getItem("athanor.recharge") || 0) < 30000) return;
    sessionStorage.setItem("athanor.recharge", String(Date.now()));
  } catch (e) { return; }
  location.reload();
}
let toastTimer;
function toast(msg, genre = "", duree = 6000) {
  const el = $("#toast");
  el.textContent = msg; el.className = "toast " + genre; el.hidden = false;
  clearTimeout(toastTimer); toastTimer = setTimeout(() => (el.hidden = true), duree);
}
// a folder Windows will not move: the refusal names the programs holding its files (a preview server Claude left
// running, an editor), and the stoppable ones are stopped on the owner's yes, then the deletion is tried again
async function supprimerAvecBloquants(corps) {
  try { const r = await api("projets/gestion", "POST", corps); const m = messageDe(r); if (m) toast(m, "ok"); return r; }
  catch (e) {
    if (e.message === t("Locked")) return null;
    const l = ((e.data && e.data.bloquants) || []).filter((b) => b.arretable);
    if (!l.length) { toast(e.message, "erreur"); return null; }
    if (!(await confirmer(e.message, { titre: t("Programs are using the project's files"), ok: t("Stop them and delete"), danger: true }))) return null;
    return action(api("projets/gestion", "POST", { ...corps, arreter: l.map((b) => b.pid) }));
  }
}
async function action(promesse, genreOk = "ok") {
  try { const r = await promesse; const m = messageDe(r); if (m) toast(m, genreOk); return r; }
  catch (e) { if (e.message !== t("Locked")) toast(e.message, "erreur"); return null; }
}

// choisir(message, [{ id, texte, primaire, danger }], { titre, case }) → Promise<id | null> (Escape: null);
// with case (the text of a checkbox under the message): Promise<{ choix, coche }>
// A popup opened by a first Enter (or click) is never validated by the next one (note 12h28): no Enter or Space for
// 400 ms after it opens, never a held key's repeat, no click that began before it opened or ends a double click.
let appuiDernier = 0;
document.addEventListener("pointerdown", () => { appuiDernier = performance.now(); }, true);
function gardePopup() {
  const ouverte = performance.now();
  return {
    touche: (e) => (e.key === "Enter" || e.key === " ") && (e.repeat || performance.now() - ouverte < 400),
    clic: (e) => e.detail > 1 || (e.detail === 1 && appuiDernier < ouverte), // detail 0: a key, already filtered
  };
}
// Enter sends once (note 12h28): not the repeats of a held key nor the Enter that ends a composition; Shift+Enter is a new line
function entreeEnvoie(ev, envoyer) {
  if (ev.key !== "Enter" || ev.shiftKey || ev.isComposing || ev.keyCode === 229) return false;
  ev.preventDefault(); if (!ev.repeat) envoyer();
  return true;
}
function choisir(message, boutons, options = {}) {
  const fond = $("#choix");
  $("#choix-texte").textContent = message;
  $("#choix-titre").textContent = options.titre || ""; $("#choix-titre").hidden = !options.titre;
  fond.classList.toggle("dialogue-large", !!options.large);
  const kase = $("#choix-case"); kase.hidden = !options.case; kase.querySelector("input").checked = false; kase.querySelector("span").textContent = options.case || "";
  $("#choix-boutons").innerHTML = boutons.map((b) => `<button type="button" class="btn ${b.primaire ? "btn-primaire" : b.danger ? "btn-danger" : ""}" data-choix="${h(b.id)}">${h(b.texte)}</button>`).join("");
  const avant = document.activeElement;
  fond.hidden = false;
  // the safest first: Cancel, else a plain button, never the main or a destructive action
  const sur = $('#choix-boutons [data-choix=""]') || $("#choix-boutons button:not(.btn-primaire):not(.btn-danger)") || $("#choix-boutons button"); if (sur) sur.focus();
  const garde = gardePopup();
  return new Promise((resoudre) => {
    const fin = (v) => { fond.hidden = true; fond.onclick = null; document.removeEventListener("keydown", clavier, true); if (avant && avant.focus) avant.focus(); resoudre(options.case ? { choix: v, coche: kase.querySelector("input").checked } : v); };
    const clavier = (e) => { if (garde.touche(e)) { e.preventDefault(); e.stopPropagation(); } else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); fin(null); } };
    fond.onclick = (e) => { const b = e.target.closest("[data-choix]"); if (b) { if (!garde.clic(e)) fin(b.dataset.choix); } else if (e.target === fond) fin(null); };
    document.addEventListener("keydown", clavier, true);
  });
}

// this computer's connection to GitHub (outil_github_connexion.go): one sign-in, kept, for every project
function rendreConnexionGH(c) {
  if (!c) return `<p class="muet petit">${t("Updating…")}</p>`;
  if (c.connecte) return `<p class="ok m0">${ic("ok")} ${t("Connected as {0}", [h(c.login)])}${c.lie_le ? ` <span class="muet petit">· ${h(t("since {0}", [dateLisible(c.lie_le)]))}</span>` : ""}</p>
    <p class="muet petit">${t("Every project of this computer is linked to a repository your account can push to (yours, or one you are a collaborator of) without signing in again: Manage › GitHub › Use one of my repositories. Only creating a new repository opens a sign-in.")}</p>
    <p class="muet petit">${t("Athanor keeps a key “Athanor (this computer)” on your GitHub account (Settings › SSH and GPG keys), out of Claude's reach. It opens every repository your account can push to.")}</p>
    <div class="ligne"><button class="btn btn-petit" data-connexion-gh="connecter">${t("Connect again")}</button><button class="btn btn-petit btn-danger" data-connexion-gh="deconnecter">${t("Disconnect")}</button></div>
    <div class="mt-1"><p class="m0">${c.acces_garde ? `<span class="ok">${ic("ok")}</span> ${t("Create repositories without a window: on")}` : `<span class="muet">${ic("cercle")}</span> ${t("Create repositories without a window: off")}`}</p>
      <p class="muet petit m0">${t("Creating a repository goes through GitHub's API, which the key cannot reach: by default it opens a sign-in each time, and nothing of it is kept. On: one sign-in is kept on this computer, out of Claude's reach, and used only to create your repositories. It opens your account's repositories: keeping it is keeping that power on the disk (revocable on GitHub, Settings › Applications).")}</p>
      <div class="ligne mt-1">${c.acces_garde ? `<button class="btn btn-petit" data-connexion-gh="oublier-acces">${t("Forget this access")}</button>` : `<button class="btn btn-petit" data-connexion-gh="garder-acces">${t("Keep the access (one sign-in)")}</button>`}</div></div>`;
  return `<p class="muet petit m0">${t("Connect this computer to your GitHub account once: then every project is linked to one of your repositories, or one you are a collaborator of, without signing in again.")}</p>
    <div class="ligne mt-1"><button class="btn btn-primaire" data-connexion-gh="connecter">${t("Connect to GitHub")}</button></div>`;
}
// connexionConnueGH: what is known of the connection; read once in the background (the page follows)
function connexionConnueGH() {
  if (etat.ghConnexion || etat.ghConnexionLu) return etat.ghConnexion;
  etat.ghConnexionLu = true;
  majConnexionGH().then((c) => { if (c && ["nouveau", "projet", "suivi", "nouvelle-mission"].includes(etat.page)) rendrePage(); });
  return null;
}
async function majConnexionGH() {
  const c = await api("github/connexion").catch(() => null);
  if (c) etat.ghConnexion = c;
  const b = document.getElementById("bloc-connexion-gh"); if (b) b.innerHTML = "<h2>GitHub</h2>" + rendreConnexionGH(etat.ghConnexion || { connecte: false });
  return c;
}
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-connexion-gh]"); if (!b) return;
  const act = b.dataset.connexionGh;
  if (act === "deconnecter" && !(await confirmer(t("Disconnect this computer from GitHub? The projects that use this connection stay linked: they push again as soon as this computer is connected again. The key stays listed in GitHub's Settings › SSH and GPG keys, where you can remove it."), { ok: t("Disconnect"), danger: true }))) return;
  b.disabled = true;
  await action(api("github/connexion", "POST", { action: act }));
  b.disabled = false;
  etat.ghTest = null; // a former test said what the connection was then
  if (act === "connecter") etat.ghConnexionSuivi = Date.now() + 5 * 60000;
  if (act === "garder-acces") etat.ghAccesSuivi = Date.now() + 5 * 60000;
  majConnexionGH(); if (etat.page === "projet") majGitHub();
});
// what linking with the connection did (lier-compte); false when nothing is linked
async function resultatLierCompte(r, corps) {
  const l = r && r.lie_compte; if (!l) return !!r;
  if (l.resultat === "workflows") {
    const ok = await confirmer(t("{0} runs {1} GitHub Actions workflow(s): every push runs them on the code Claude writes, with the repository's secrets if it has any (a secret able to change other repositories could be used). Prefer a repository without secrets. Link anyway?", [l.depot, l.workflows]), { ok: t("Link anyway"), danger: true });
    if (!ok) return false;
    return resultatLierCompte(await action(api("github", "POST", Object.assign({}, corps, { workflows_ok: true }))), corps);
  }
  const textes = {
    lie: [t("Linked to {0} (branch {1}) with your GitHub connection.", [l.depot, l.branche]), "ok"],
    "lie-sans-equipe": [t("Linked to {0}, but not joined to the other computers: {1}", [l.depot, l.detail || ""]), "erreur"],
    introuvable: [t("Your GitHub account ({0}) cannot see {1}: check the name, or ask its owner to add you as a collaborator.", [l.login || "?", l.depot]), "erreur"],
    refuse: [t("Your GitHub account ({0}) can read {1} but not push to it: its owner must give you write access (Settings › Collaborators).", [l.login || "?", l.depot]), "erreur"],
    reseau: [t("GitHub cannot be reached (network): try again in a moment."), "erreur"],
    deconnecte: [t("This computer is not connected to GitHub: Settings › Options › GitHub."), "erreur"],
  }[l.resultat] || [t("Not linked: {0}", [l.detail || l.resultat]), "erreur"];
  toast(textes[0], textes[1]);
  if (l.resultat === "lie" && l.detail === "ancienne-cle") toast(t("The repository's previous key stays listed in its Settings › Deploy keys, where you can remove it."), "ok");
  return l.resultat === "lie" || l.resultat === "lie-sans-equipe";
}

// working on one repository in turns (outil_github_recuperer.go): GitHub's work brought in, or only counted
async function recupererGitHub(verifier, projet = etat.projet) {
  return api("github", "POST", { action: verifier ? "verifier" : "recuperer" }, projet).catch((e) => { if (!verifier) toast(e.message, "erreur"); return null; });
}
// what bringing GitHub's work in did; true when the pilot can start after it
function annoncerRecuperation(r) {
  const n = r.resultat;
  const textes = {
    "a-jour": [t("Already up to date with GitHub."), "ok"],
    "fusion": [t("{0} commit(s) of GitHub brought into the project.", [r.detail || "?"]), "ok"],
    "rejoint": [t("The project starts from GitHub's work ({0}).", [r.detail || ""]), "ok"],
    "aucun": [t("GitHub's branch {0} has no commit yet: nothing to bring in.", [r.branche || "main"]), "ok"],
    "conflit": [t("GitHub's work and this folder's change the same lines: nothing was changed yet. Claude merges them at the start of the next cycle, keeping both."), "ok"],
    "sale": [t("This folder has changes not committed: save them first (Save and push the work in progress), then get GitHub's work."), "erreur"],
    "pilote": [t("The pilot is running: stop it first (Stop › Finish the current milestone), then get GitHub's work."), "erreur"],
  }[n] || [t("GitHub's work not brought in: {0}", [r.detail || n || "?"]), "erreur"];
  toast(textes[0], textes[1]);
  return ["a-jour", "fusion", "rejoint", "aucun", "conflit"].includes(n);
}
// before a start: a project behind its repository (someone pushed meanwhile) asks first; GitHub slow or
// unreachable: the start goes on (at most 25 s)
async function avantDemarrageGitHub(projet) {
  const v = await Promise.race([recupererGitHub(true, projet), new Promise((r) => setTimeout(() => r(null), 25000))]);
  if (!v || v.equipe || v.resultat !== "verifie" || !(v.derriere > 0)) return true;
  const quand = v.quand ? dateLisible(v.quand) : "";
  const c = await choisir((v.sans_lien ? t("GitHub's branch {0} has a history of its own, nothing in common with this project's: {1} commit(s), the last one “{2}” by {3}, {4}. Usually the README, licence or .gitignore GitHub adds when it creates the repository.", [v.branche || "main", v.derriere, v.sujet || "?", v.auteur || "?", quand])
    : t("GitHub has {0} commit(s) this folder does not have: someone pushed since your last work (the last one: “{1}”, by {2}, {3}). Bring them in before starting?", [v.derriere, v.sujet || "?", v.auteur || "?", quand]))
    + (v.devant > 0 ? " " + t("This folder also has {0} commit(s) of its own: both are merged.", [v.devant]) : "")
    + " " + t("Starting from here instead: the pushes are refused until GitHub's work is brought in."), [
    { id: "recuperer", texte: t("Bring them in, then start"), primaire: true }, { id: "ici", texte: t("Start from here") }, { id: "", texte: t("Cancel") }],
    { titre: t("Not up to date with GitHub") });
  if (c === "ici") return true;
  if (c !== "recuperer") return false;
  const r = v.sans_lien ? await api("github", "POST", { action: "integrer" }, projet).catch((e) => { toast(e.message, "erreur"); return null; }) : await recupererGitHub(false, projet);
  return !!r && annoncerRecuperation(r);
}
// GitHub's branch has commits the project has not (a repository made on GitHub with a README, someone's
// push): bring them in (GitHub's files, when its history shares nothing with the project's), or replace
// GitHub's branch with the project, as the user sees it now
async function resoudreBrancheGitHub() {
  const v = await recupererGitHub(true);
  if (!v || v.resultat !== "verifie") { toast(t("GitHub cannot be read now: try again in a moment."), "erreur"); return; }
  if (!(v.derriere > 0)) { toast(t("Already up to date with GitHub."), "ok"); return; }
  const quand = v.quand ? dateLisible(v.quand) : "";
  const intro = v.sans_lien
    ? t("GitHub's branch {0} has a history of its own, nothing in common with this project's: {1} commit(s), the last one “{2}” by {3}, {4}. Usually the README, licence or .gitignore GitHub adds when it creates the repository.", [v.branche || "main", v.derriere, v.sujet || "?", v.auteur || "?", quand])
    : t("GitHub's branch {0} has {1} commit(s) this project does not have (the last one: “{2}”, by {3}, {4}).", [v.branche || "main", v.derriere, v.sujet || "?", v.auteur || "?", quand]);
  const options = [{ id: "integrer", texte: v.sans_lien ? t("Bring GitHub's files in") : t("Bring them in"), primaire: true }];
  if (!v.equipe) options.push({ id: "remplacer", texte: t("Replace GitHub's branch with this project"), danger: true });
  options.push({ id: "", texte: t("Cancel") });
  const c = await choisir(intro + " " + (v.equipe ? t("Several computers work on this project: GitHub's branch holds their work, it is never replaced.") : t("Bring them into the project (nothing is lost on either side), or replace GitHub's branch with this project?")), options, { titre: t("GitHub's branch") });
  if (c === "integrer") {
    const r = await api("github", "POST", { action: v.sans_lien ? "integrer" : "recuperer" }).catch((e) => { toast(e.message, "erreur"); return null; });
    if (r) annoncerRecuperation(r);
    return majGitHub();
  }
  if (c !== "remplacer") return;
  if (!(await confirmer(t("Replace GitHub's branch {0} with this project? Its {1} commit(s) that this project does not have leave the branch (the last one: “{2}”). Nothing of this project is lost.", [v.branche || "main", v.derriere, v.sujet || "?"]), { ok: t("Replace"), danger: true }))) return;
  const r = await action(api("github", "POST", { action: "remplacer", valeur: v.sha }));
  if (r && r.github && r.github.dernier) { const d = r.github.dernier; toast(t(d.modele || d.message || "", d.args || []), d.resultat === "ok" ? "ok" : "erreur"); }
  majGitHub();
}

// Start: always there. When the tooling was not seen installed or the request is empty, the user is asked
// first (install, open the check, or start anyway): nobody stays stuck on the first steps.
async function demarrerPilote(b) {
  const v = etat.vue || {}, projet = etat.projet; // the project clicked on, even if another one is chosen during the checks
  // Several computers: the request comes with the others' work, the pilot brings it in
  if (v.demande_vide && !(v.github && v.github.equipe)) {
    const c = await choisir(t("The project has no request yet: Claude would wait for one. Write what you want first."), [
      { id: "demande", texte: t("Write the request"), primaire: true }, { id: "", texte: t("Cancel") }]);
    if (c === "demande") location.hash = "#demandes";
    return;
  }
  if (!v.kit_installe) {
    const mode = !v.windows ? t("the tooling (Claude Code and the system sandbox)") : v.natif ? t("the tooling of native Windows (Git for Windows, Node.js, Claude Code)") : t("the tooling of WSL (WSL2, Claude Code, the system sandbox)");
    const c = await choisir(t("Athanor has not seen {0} installed yet. Did you install it?", [mode]), [
      { id: "installer", texte: t("Install it now") }, { id: "sante", texte: t("Open the check") }, { id: "demarrer", texte: t("Start anyway"), primaire: true }],
      { titre: t("Before starting") });
    if (c === "installer") { location.hash = "#sante"; return action(api("sante/installer", "POST", { mode: v.windows ? (v.natif ? "natif" : "wsl") : "" })); }
    if (c === "sante") { location.hash = "#sante"; return; }
    if (c !== "demarrer") return;
  }
  if (b) b.disabled = true;
  const avant = b ? b.textContent : "";
  if (b) b.textContent = t("Checking GitHub…");
  const ok = await avantDemarrageGitHub(projet);
  if (b) { b.textContent = avant; b.disabled = ok; }
  if (!ok) return;
  etat.demarrage[projet] = Date.now() + 25000;
  const r = await api("pilote/demarrer", "POST", undefined, projet).catch((e) => e);
  if (!(r instanceof Error)) { const m = messageDe(r); if (m) toast(m, "ok"); }
  else { delete etat.demarrage[projet]; if (r.data?.erreur_key === SANS_CLAUDE) proposerClaude(r.message); else if (r.message !== t("Locked")) toast(r.message, "erreur"); }
  setTimeout(rafraichir, 800);
}
// the pilot cannot start without a connection to Claude (api_projets.go): say why, with the way to fix it
const SANS_CLAUDE = "Claude is not connected yet: connect it in Settings › Claude, then start the pilot.";
async function proposerClaude(message) {
  if (await choisir(message, [{ id: "", texte: t("Cancel") }, { id: "claude", texte: t("Open Settings › Claude"), primaire: true }]) === "claude") location.hash = "#claude";
}

// ----------------------------------------------------------------------------- confirmation dialog
// The app's own dialog: the browser's confirm()/alert() would show the page address and look like a web page.
// confirmer(message, { ok, annuler, danger, mdp }) → Promise<boolean> (mdp: a password field, the password or false)
function confirmer(message, options = {}) {
  const fond = $("#dialogue"), ok = $("#dialogue-ok"), annuler = $("#dialogue-annuler"), champ = $("#dialogue-mdp");
  $("#dialogue-texte").textContent = message;
  champ.hidden = !options.mdp; champ.value = ""; champ.setAttribute("aria-label", t("Athanor's password"));
  $("#dialogue-titre").textContent = options.titre || "";
  $("#dialogue-titre").hidden = !options.titre;
  ok.textContent = options.ok || t("OK");
  annuler.textContent = options.annuler || t("Cancel");
  ok.className = "btn " + (options.danger ? "btn-danger" : "btn-primaire");
  const avant = document.activeElement;
  fond.hidden = false;
  (options.mdp ? champ : annuler).focus(); // the safe action first; a password field takes the typing
  const garde = gardePopup();
  return new Promise((resoudre) => {
    const fin = (valeur) => {
      if (options.mdp && valeur) valeur = champ.value; // mdp: the password typed, or false
      champ.value = "";
      fond.hidden = true;
      ok.onclick = annuler.onclick = fond.onclick = null;
      document.removeEventListener("keydown", clavier, true);
      if (avant && avant.focus) avant.focus();
      resoudre(valeur);
    };
    const clavier = (e) => {
      if (garde.touche(e)) { e.preventDefault(); e.stopPropagation(); }
      else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); fin(false); }
      else if (e.key === "Enter") { // only the focused button (or the password field, which validates)
        e.preventDefault(); e.stopPropagation();
        const a = document.activeElement;
        if (a === ok || a === champ) fin(true); else if (a === annuler) fin(false);
      }
      else if (e.key === "Tab") { e.preventDefault(); const l = options.mdp ? [champ, annuler, ok] : [annuler, ok]; l[(l.indexOf(document.activeElement) + (e.shiftKey ? l.length - 1 : 1)) % l.length].focus(); }
    };
    ok.onclick = (e) => { if (!garde.clic(e)) fin(true); };
    annuler.onclick = (e) => { if (!garde.clic(e)) fin(false); };
    fond.onclick = (e) => { if (e.target === fond) fin(false); };
    document.addEventListener("keydown", clavier, true);
  });
}

// Desktop app, not a web page: the context menu (copy, paste…) only on text fields, logs and selected text.
document.addEventListener("contextmenu", (e) => {
  const selection = String(window.getSelection ? window.getSelection() : "").trim();
  if (!e.target.closest("input, textarea, [contenteditable], .journal, pre, code") && !selection) e.preventDefault();
});
// Progress chart: a bubble over a milestone point, its details on click (rendreAvancement).
function bulleAvancement() {
  let b = $("#av-bulle");
  if (!b) { b = document.createElement("div"); b.id = "av-bulle"; b.className = "av-bulle"; document.body.appendChild(b); }
  return b;
}
// the milestone points under the pointer (16 px around it), nearest first: points close together on the
// time axis stay reachable (a click on several opens a list of them)
const RAYON_AV = 16;
function pointsAvancement(e) {
  const svg = e.target.closest && e.target.closest("svg.avancement");
  const infos = etat.avInfos || [];
  if (!svg || !infos.length || !svg.getScreenCTM) return [];
  const m = svg.getScreenCTM();
  if (!m) return [];
  const pt = svg.createSVGPoint(); pt.x = e.clientX; pt.y = e.clientY;
  const q = pt.matrixTransform(m.inverse()), k = Math.abs(m.a || 1);
  return infos.map((p, i) => [i, Math.hypot(p.cx - q.x, p.cy - q.y) * k]).filter(([, d]) => d <= RAYON_AV).sort((a, b) => a[1] - b[1]).map(([i]) => i);
}
function pointAvancement(e) { const l = pointsAvancement(e); return l.length ? l[0] : -1; }
function fermerListeAvancement() { const l = $("#av-liste"); if (l) l.remove(); }
function listeAvancement(indices, e) {
  fermerListeAvancement();
  const infos = etat.avInfos || [];
  const d = document.createElement("div");
  d.id = "av-liste"; d.className = "av-liste";
  d.innerHTML = `<div class="muet petit">${h(t("{0} milestones here", [indices.length]))}</div>` + indices.slice().sort((a, b) => a - b)
    .map((i) => `<button type="button" data-av-liste="${i}"><b>${md(infos[i].titre)}</b> <span class="muet petit">${h(infos[i].quand)}</span></button>`).join("");
  document.body.appendChild(d);
  const l = d.offsetWidth, hl = d.offsetHeight;
  d.style.left = Math.max(8, Math.min(window.innerWidth - l - 8, e.clientX - l / 2)) + "px";
  d.style.top = (e.clientY + hl + 20 < window.innerHeight ? e.clientY + 14 : Math.max(8, e.clientY - hl - 14)) + "px";
}
function marquerSurvol(i) {
  document.querySelectorAll("svg.avancement .av-point").forEach((c) => c.classList.toggle("survol", Number(c.dataset.av) === i));
  const svg = $("svg.avancement"); if (svg) svg.style.cursor = i >= 0 ? "pointer" : "";
}
document.addEventListener("mousemove", (e) => {
  const sous = pointsAvancement(e), i = sous.length ? sous[0] : -1;
  const p = i >= 0 ? (etat.avInfos || [])[i] : null;
  const b = $("#av-bulle");
  if ($("svg.avancement")) marquerSurvol(i);
  if (!p || $("#av-liste")) { if (b) b.style.display = "none"; return; }
  const bulle = bulleAvancement();
  bulle.innerHTML = sous.length > 1 ? `<b>${h(t("{0} milestones here", [sous.length]))}</b><div class="muet petit">${h(t("Click to choose one"))}</div>`
    : `<b>${md(p.titre)}</b><div class="muet petit">${h(p.quand)} · ${p.cout.toFixed(2)} $</div>`;
  bulle.style.display = "block";
  const l = bulle.offsetWidth, hb = bulle.offsetHeight;
  bulle.style.left = Math.max(8, Math.min(window.innerWidth - l - 8, e.clientX - l / 2)) + "px";
  bulle.style.top = Math.max(8, e.clientY - hb - 14) + "px";
});
document.addEventListener("click", (e) => {
  const f = e.target.closest("[data-av-fermer]"), pas = e.target.closest("[data-av-pas]"), dansListe = e.target.closest("[data-av-liste]");
  if (!dansListe && !e.target.closest("#av-liste")) fermerListeAvancement();
  const sous = f || pas || dansListe ? [] : pointsAvancement(e);
  if (sous.length > 1) { const b = $("#av-bulle"); if (b) b.style.display = "none"; listeAvancement(sous, e); return; }
  const i = dansListe ? Number(dansListe.dataset.avListe) : sous.length ? sous[0] : -1;
  if (!f && !pas && i < 0) return;
  fermerListeAvancement();
  const infos = etat.avInfos || [];
  if (dansListe) etat.avChoix = infos[i] ? infos[i].cle : null;
  else if (pas) {
    // previous or next milestone: the way through points too close together to aim at
    const j = infos.findIndex((p) => p.cle === etat.avChoix) + Number(pas.dataset.avPas);
    if (j < 0 || j >= infos.length) return;
    etat.avChoix = infos[j].cle;
  } else if (!dansListe) {
    const p = infos[i];
    etat.avChoix = f || !p || etat.avChoix === p.cle ? null : p.cle;
  }
  const b = $("#av-bulle"); if (b) b.style.display = "none";
  rendrePage();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && $("#av-liste")) { fermerListeAvancement(); return; }
  if (!etat.avChoix || !["ArrowLeft", "ArrowRight", "Escape"].includes(e.key) || e.target.closest("input, textarea, select, [contenteditable]")) return;
  const infos = etat.avInfos || [];
  const j = e.key === "Escape" ? -2 : infos.findIndex((p) => p.cle === etat.avChoix) + (e.key === "ArrowLeft" ? -1 : 1);
  if (j === -2) etat.avChoix = null; else if (j >= 0 && j < infos.length) etat.avChoix = infos[j].cle; else return;
  e.preventDefault();
  rendrePage();
});

// …and none of the browser's own shortcuts (reload, print, find, view source, developer tools, downloads, new window).
document.addEventListener("keydown", (e) => {
  const k = e.key.toLowerCase(), ctrl = e.ctrlKey || e.metaKey;
  if (["f3", "f5", "f7", "f12"].includes(k) || (ctrl && ["r", "p", "f", "g", "h", "j", "u", "o", "s", "n", "t"].includes(k)) || (ctrl && e.shiftKey && ["i", "j", "c"].includes(k))) e.preventDefault();
}, true);
// One window only: Ctrl, Shift or middle click on a link would open a browser-like window; it acts as a
// plain click instead. Dragging a link or dropping a file on the window does not navigate either.
document.addEventListener("click", (e) => {
  const a = e.target.closest("a[href]");
  if (!a || !(e.ctrlKey || e.shiftKey || e.metaKey || e.altKey)) return;
  e.preventDefault();
  const cible = a.getAttribute("href");
  if (cible.startsWith("#") && location.hash !== cible) location.hash = cible;
}, true);
document.addEventListener("auxclick", (e) => { if (e.target.closest("a[href], a[data-href]")) e.preventDefault(); }, true);
// Internal links carry their target in data-href, not href: a link under the mouse is never previewed at
// the bottom of the window (which would show a web page), whatever window shows the app (WebView2, Edge…).
function sansHref(racine) {
  const liens = racine.matches && racine.matches('a[href^="#"]') ? [racine] : [...(racine.querySelectorAll ? racine.querySelectorAll('a[href^="#"]') : [])];
  for (const a of liens) { a.dataset.href = a.getAttribute("href"); a.removeAttribute("href"); if (!a.hasAttribute("tabindex")) a.tabIndex = 0; }
}
new MutationObserver((ms) => { for (const m of ms) for (const n of m.addedNodes) if (n.nodeType === 1) sansHref(n); }).observe(document.documentElement, { childList: true, subtree: true });
sansHref(document);
document.addEventListener("click", (e) => {
  const a = e.target.closest("a[data-href]");
  if (!a || e.defaultPrevented || a.getAttribute("aria-disabled") === "true") return;
  e.preventDefault();
  if (location.hash !== a.dataset.href) location.hash = a.dataset.href;
});
document.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target.matches && e.target.matches("a[data-href]")) e.target.click(); });
document.addEventListener("mousedown", (e) => { if (e.button === 1) e.preventDefault(); }, true);
document.addEventListener("dragstart", (e) => { if (e.target.closest && e.target.closest("a, img")) e.preventDefault(); });
const fichiersGlisses = (e) => e.dataTransfer && [...(e.dataTransfer.types || [])].includes("Files");
document.addEventListener("dragover", (e) => { if (fichiersGlisses(e) || !e.target.closest("input, textarea")) e.preventDefault(); });
document.addEventListener("drop", (e) => { if (fichiersGlisses(e) || !e.target.closest("input, textarea")) e.preventDefault(); });
window.open = () => null;
document.addEventListener("focusin", (e) => { if (e.target.matches && e.target.matches("input, textarea") && !e.target.hasAttribute("autocomplete")) e.target.setAttribute("autocomplete", "off"); });

// A pilot that ended on its own (delivery, maximum duration…) is announced once, inside the app, for
// every project in the list; the end stays announced until the user has seen it (even after a restart).
const finsAnnoncees = new Set();
// a new task for the user in the current project: a short notice (once per task and round), unless already on the page
async function annoncerTaches(v) {
  if (v.verrouille || !v.projet || !$("#dialogue").hidden || !$("#assistant").hidden) return;
  const n = v.pour_vous || 0, cle = v.projet.nom;
  const avant = etat.pvAnnonces[cle];
  etat.pvAnnonces[cle] = n;
  if (avant === undefined || n <= avant || etat.page === "pourvous") return;
  toast(t("“{0}”: a task for you", [cle]) + " — " + t("For you")); // a short notice, never a window that takes the screen: the bell and the For you page keep it
}
async function annoncerFins(v) {
  if (v.verrouille || document.hidden || !$("#assistant").hidden || !$("#toast").hidden) return; // said when someone can read it, one at a time
  const p = (v.projets || []).find((x) => x.fin && !finsAnnoncees.has(x.nom + "|" + x.fin.cle));
  if (!p) return;
  finsAnnoncees.add(p.nom + "|" + p.fin.cle);
  const livre = p.fin.livre || /^DONE/.test(p.fin.message || "");
  const texte = livre ? t("The deliverable and the final report are in the project folder.")
    : /^Maximum duration reached/.test(p.fin.message || "") ? t("It reached its work time limit (in Settings, or in Manage › Working mode for this project). The work in progress is in the project folder: raise the limit or choose Unlimited, then start it again.")
    : t(p.fin.message || "");
  toast((livre ? t("“{0}” is finished", [p.nom]) : t("The pilot of “{0}” has stopped", [p.nom])) + ". " + texte, livre ? "ok" : "", 15000);
  await api("fin-vue?p=" + encodeURIComponent(p.nom), "POST", { cle: p.fin.cle }).catch(() => {});
}

// ----------------------------------------------------------------------------- "Improve with Claude"
// Under a request text area: Claude rewrites the request (clearer, richer, same intent); the user's
// version is kept and both can be swapped at will. Edits made to either version are kept too.
const versionsDemande = new WeakMap(); // textarea → { mienne, claude, vue: "mienne" | "claude" }
function barreAmeliorer(id, genre = "") {
  const aide = genre === "agent" ? t("Claude rewrites these instructions: clearer, more complete, same intent. You can go back to yours.") : genre === "serveurs" ? t("Claude rewrites your servers' plan: clearer, more complete, same intent. You can go back to yours.") : t("Claude rewrites your request: clearer, more complete, same intent. You can go back to yours.");
  return `<div class="ameliorer" data-pour="${id}">
    <button type="button" class="btn btn-petit" data-ameliorer="${id}" data-genre="${genre}" title="${h(aide)}">${t("Improve with Claude")}</button>
    <button type="button" class="btn btn-petit" data-version="${id}" hidden></button>
    <span class="muet petit" data-etat-ameliorer="${id}"></span>
  </div>`;
}
function majBarreAmeliorer(id) {
  const zone = document.getElementById(id), v = zone && versionsDemande.get(zone);
  const bascule = document.querySelector(`[data-version="${id}"]`), etiquette = document.querySelector(`[data-etat-ameliorer="${id}"]`);
  if (!bascule || !etiquette) return;
  bascule.hidden = !v;
  if (!v) { etiquette.textContent = ""; return; }
  bascule.innerHTML = v.vue === "claude" ? ic("retour") + " " + h(t("Back to my version")) : h(t("Use Claude's version"));
  etiquette.textContent = v.vue === "claude" ? t("Claude's version") : t("Your version");
}
document.addEventListener("input", (ev) => {
  const v = versionsDemande.get(ev.target);
  if (v) v[v.vue] = ev.target.value;
});
document.addEventListener("click", async (ev) => {
  const bAm = ev.target.closest("[data-ameliorer]"), bVe = ev.target.closest("[data-version]");
  if (bVe) {
    const zone = document.getElementById(bVe.dataset.version), v = versionsDemande.get(zone);
    if (!v) return;
    v.vue = v.vue === "claude" ? "mienne" : "claude";
    zone.value = v[v.vue];
    majBarreAmeliorer(zone.id);
    return;
  }
  if (!bAm) return;
  const zone = document.getElementById(bAm.dataset.ameliorer);
  if (!zone) return;
  const agent = bAm.dataset.genre === "agent";
  if (!zone.value.trim()) { toast(agent ? t("Write its instructions first") : t("Write your request first"), "erreur"); zone.focus(); return; }
  const avant = versionsDemande.get(zone);
  const mienne = avant ? avant.mienne : zone.value; // always rewrite from the user's own text
  const etiquette = document.querySelector(`[data-etat-ameliorer="${zone.id}"]`);
  const libelleBouton = bAm.innerHTML;
  bAm.disabled = true; zone.readOnly = true; zone.classList.add("en-attente");
  bAm.textContent = agent ? t("Claude is rewriting the instructions…") : t("Claude is rewriting your request…");
  if (etiquette) etiquette.textContent = t("about 30 seconds");
  try {
    // a sub-agent's name and description: its card in the chat, or the Team page's form
    const carte = bAm.closest("[data-chat-agent-carte]"), champ = (n, id) => (carte ? carte.querySelector(`[data-ca="${n}"]`) : $(id)) || {};
    const r = await api("ameliorer", "POST", agent ? { texte: mienne, genre: "agent", nom: champ("nom", "#ag-nom").value || "", description: champ("description", "#ag-description").value || "" } : { texte: mienne, genre: bAm.dataset.genre === "serveurs" ? "serveurs" : "" });
    versionsDemande.set(zone, { mienne, claude: r.texte, vue: "claude" });
    zone.value = r.texte; zone.dispatchEvent(new Event("input", { bubbles: true })); // a form that keeps what is typed (New mission) keeps it too
    toast(agent ? t("Instructions improved: check them, edit them, or go back to yours.") : t("Request improved: check it, edit it, or go back to yours."), "ok");
  } catch (e) {
    if (e.message !== t("Locked")) toast(e.message, "erreur");
  } finally {
    bAm.disabled = false; zone.readOnly = false; zone.classList.remove("en-attente");
    bAm.innerHTML = libelleBouton;
    majBarreAmeliorer(zone.id);
  }
});

// ----------------------------------------------------------------------------- helpers
function fmtTokens(n) { n = Number(n) || 0; return n >= 1e6 ? (n / 1e6).toFixed(1) + " M" : n >= 1000 ? Math.round(n / 1000) + " k" : String(n); }
// "2026-10-16T19:21:07" → "19:21:07" today, or the local date and time otherwise.
// the same commit, from its short ids ("abc1234 subject": two repositories may shorten them differently)
function memeCommit(a, b) {
  const x = String(a || "").split(" ")[0], y = String(b || "").split(" ")[0], n = Math.min(x.length, y.length);
  return n >= 7 && x.slice(0, n) === y.slice(0, n);
}

// the Overview's GitHub line: the last commit GitHub has, under the local one; why a push did not go
function ligneGitHubSuivi(g, local) {
  if (!g) return "";
  if (!g.lie) return `<dt>${t("Last commit on GitHub")}</dt><dd class="muet">${t("not linked to GitHub")}</dd>`;
  const env = g.envoye, d = g.dernier;
  let txt = env ? `${h(env.commit)} <span class="petit">· ${h(heureMaj(env.quand))}</span>` : t("nothing pushed yet");
  const echec = d && d.resultat !== "ok" && d.resultat !== "attente" && (!env || d.quand > env.quand);
  if (env && memeCommit(env.commit, local)) txt += ` <span class="petit">${ic("ok")} ${t("up to date")}</span>`;
  else if (local && !echec) txt += ` <span class="petit">· ${t("the local one is not pushed yet")}</span>`;
  if (!g.auto) txt += ` <span class="petit">· ${t("automatic push off")}</span>`;
  const msg = echec ? `<div class="quota petit">${h(t(d.modele || "", d.args || []))}</div>` : "";
  return `<dt>${t("Last commit on GitHub")}</dt><dd class="muet">${txt}${msg}</dd>`;
}

function heureMaj(iso) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (isNaN(d)) return iso;
  const lang = document.documentElement.lang || "en";
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString(lang) : d.toLocaleString(lang);
}

function depuis(iso) {
  if (!iso) return "";
  const d = new Date(iso.replace(" ", "T")); if (isNaN(d)) return "";
  const s = Math.max(0, (Date.now() - d.getTime()) / 1000);
  return s < 3600 ? t("{0} min", [Math.floor(s / 60)]) : t("{0} h {1} min", [Math.floor(s / 3600), String(Math.floor((s % 3600) / 60)).padStart(2, "0")]);
}
// M315: a stop asked for the end of the milestone shows in the header while Claude finishes it
function phraseEtat(v) {
  const p = phraseEtatSeule(v);
  if (v.actif && v.arret_demande === "arret") p.sous = [t("Stops at the end of the milestone."), p.sous].filter(Boolean).join(" · ");
  return p;
}
const TITRES_ARRET = { pause: "Paused", arret: "Project stopped", jalon: "Stopped at the end of the milestone" };
// why the pilot waits (3.3.4: the pilot's own words, raison) before what follows it
const avecRaison = (e, ...suite) => [e.raison ? texteMessage(e.raison) : "", ...suite].filter(Boolean).join(" · ");
function phraseEtatSeule(v) {
  const e = v.etat || {};
  const reprise = e.reprise_prevue ? t("Resumes {0}", [e.reprise_prevue]) : "";
  // no saved work yet: the project was never started, so "resume" would mislead a newcomer
  // paused or stopped now (relais.pause): the deployment is held too, and the screen says so
  const termine = { classe: "", titre: t("Project finished"), sous: t("The deliverable and the final report are in the project folder. To go on, add a request or a note, then Start.") };
  // M315: which stop it was (the owner's choice, api_projets.go), a finished project never "stopped", and a click on Start shows at once
  const arrete = () => {
    const a = (v.projet || {}).arret;
    if ((etat.demarrage[(v.projet || {}).nom] || 0) > Date.now()) return { classe: "", titre: t("Starting…"), sous: t("Claude takes a few seconds to show up.") };
    // gone without a stop (the PC off, a crash): what it said last, and that Start goes on
    if ((v.projet || {}).imprevu) return { classe: "erreur", titre: t("The pilot stopped unexpectedly"), sous: [v.projet.derniere_ligne && lignePilote(v.projet.derniere_ligne), t("Start picks it up where it stopped.")].filter(Boolean).join(" · ") };
    if (e.phase === "termine") return termine;
    if (!e.dernier_commit) return { classe: "", titre: t("Ready to start"), sous: t("Click Start: Claude begins with your request.") };
    return { classe: "", titre: t(TITRES_ARRET[a] || "Pilot stopped"), sous: [t("Last saved work: {0}", [e.dernier_commit]), a === "pause" && t("Start picks it up where it stopped."), v.relais && v.relais.pause && t("Its deployment waits for Start.")].filter(Boolean).join(" · ") };
  };
  if (!v.kit_valide) return { classe: "", titre: t("Tool folder not found"), sous: t("Set it in Options.") };
  if (!v.projet) return { classe: "", titre: v.kit_installe ? t("No project yet") : t("Ready to install"), sous: v.kit_installe ? t("Add a project: its development folder, and what you want.") : t("Follow the steps below: everything happens in this window.") };
  if (!v.actif) {
    if (!v.kit_installe) return { classe: "", titre: t("Ready to install"), sous: t("Follow the steps below: everything happens in this window.") };
    if (v.demande_vide) return { classe: "", titre: t("Waiting for your first request"), sous: t("Describe what you want in Requests, then start.") };
    return arrete();
  }
  switch (e.phase) {
    // the pilot has just stopped (its last heartbeat is still recent): same wording as a stopped pilot
    case "arrete": return arrete();
    case "travail": return { classe: "travaille", titre: e.ouvriers ? t("{0} workers in parallel: {1}", [e.ouvriers.split(/\s+/).length, e.ouvriers.split(/\s+/).join(", ")]) : /^Merging/.test(e.etat || "") ? t("The lead merges the workers' branches") : e.jalon_en_cours ? t("Claude is working on {0}", [titreJalon(e.jalon_en_cours)]) : t("Claude is working"), sous: [e.debut_cycle && t("for {0}", [depuis(e.debut_cycle)]), t("cycle {0}", [e.cycle]), e.template, v.eco && t("eco mode"), v.rapide && t("fast mode"), v.contexte && t("context {0} tokens", [fmtTokens(v.contexte)])].filter(Boolean).join(" · ") };
    // the seconds of preparation before its first cycle (its tools, the connection): it is starting, not stopped
    case "demarrage": return { classe: "travaille", titre: t("Starting"), sous: t("Athanor prepares the cycle: Claude's tools, the connection, the plan.") };
    case "quota": return { classe: "quota", titre: t("Usage limit reached, Claude is waiting"), sous: avecRaison(e, t("Resumes {0} · cycle {1}", [e.reprise_prevue || t("as soon as possible"), e.cycle])) };
    case "budget": return { classe: "quota", titre: t("API budget or credit used up, Claude is waiting"), sous: e.raison ? avecRaison(e) : t("Raise the budget, count again (API spend, below) or put another API key in Settings: the pilot resumes at once.") };
    case "attente_vous": return { classe: "quota", titre: t("Claude is waiting for you"), sous: tn(v.pour_vous || 0, "1 task on the For you page: the pilot resumes as soon as you answer it.", "{0} tasks on the For you page: the pilot resumes as soon as you answer one.", [v.pour_vous || 0]) };
    case "entre_cycles": return { classe: "entre_cycles", titre: t("Between two cycles"), sous: t("Cycle {0} is done, the next one starts with a fresh context.", [e.cycle]) };
    case "erreur": return { classe: "erreur", titre: t("Error, retry scheduled"), sous: e.raison ? avecRaison(e, reprise) : e.etat };
    case "connexion": return { classe: "connexion", titre: t("Connection problem"), sous: e.raison ? avecRaison(e, reprise) : t("Check the token or the API key in Settings, or go through Setup & health: a new one is used at once.") };
    case "termine": return termine;
    default: return { classe: "", titre: e.etat ? t(e.etat) : t("Pilot started"), sous: t("cycle {0}", [e.cycle || 0]) };
  }
}

// ----------------------------------------------------------------------------- the window's own title bar
// In Athanor's Windows window only (Go says so with window.__athanorCadre, see cadre_windows.go): the page
// draws the bar, Windows moves, resizes and snaps the window. The three buttons are under invisible
// windows of Go's that answer Windows (snap layouts on "maximize"): Go sends their hover and pressed
// states. Elsewhere (a browser), nothing changes.
const cadre = { actif: false, etat: {} };
const CLIC_BARRE = "button, a, input, select, textarea";

function rendreBarre(v) {
  if (!cadre.actif) return;
  const p = v.projet;
  const projet = p ? `<span class="dot ${classePhase(p)}"></span><span>${h(p.nom)}</span>` : "";
  const b = v.bureau || {}, act = [boutonDistance(v, "fb-action"), boutonCloche(v, "fb-action"), boutonGuide("fb-action")];
  if (b.disponible && b.ecran) act.push(`<button type="button" class="fb-action" data-ecran title="${h(t("Go and see what Claude is showing (windows on the “Claude” desktop)"))}">${t("View Claude's screen")}</button>`);
  else {
    if (b.disponible) act.push(`<button type="button" class="fb-action" data-bureau="voir" title="${h(t("Go and see what Claude is showing (windows on the “Claude” desktop)"))}">${t("See the windows Claude opened")}</button>`);
    if (b.isole && !v.natif) act.push(`<button type="button" class="fb-action" data-ecran title="${h(t("The Linux windows Claude opens (a game under test, Godot, a browser) go to a private screen: never on yours, never taking the focus."))}">${t("Claude's Linux screen")}</button>`);
  }
  const html = act.join("");
  if ($("#fb-projet").innerHTML !== projet) $("#fb-projet").innerHTML = projet;
  if ($("#fb-actions").dataset.html !== html) { $("#fb-actions").dataset.html = html; $("#fb-actions").innerHTML = html; }
}

function peindreCadre() {
  const e = cadre.etat;
  document.documentElement.classList.toggle("fenetre-inactive", e.actif === false);
  const max = $('[data-fenetre="agrandir"]');
  max.textContent = e.max ? "\uE923" : "\uE922";
  const noms = { reduire: t("Minimize"), agrandir: e.max ? t("Restore") : t("Maximize"), fermer: t("Close") };
  document.querySelectorAll("[data-fenetre]").forEach((b) => {
    const n = b.dataset.fenetre;
    b.classList.toggle("survol", e.survol === n);
    b.classList.toggle("appui", e.appui === n);
    b.setAttribute("aria-label", noms[n]); b.title = noms[n];
  });
}

// Go's state: hover, pressed, maximized, focus; {cadre: false} gives the bar back to Windows
window.athanorCadre = (e) => {
  if (!e) return;
  if (e.cadre === false) { cadre.actif = false; document.documentElement.classList.remove("cadre"); $("#fenetre-barre").hidden = true; if (etat.vue) rendreBandeau(etat.vue); return; }
  cadre.etat = e; peindreCadre();
};

function envoyerZones() {
  if (!cadre.actif) return;
  const z = (n) => { const r = $(`[data-fenetre="${n}"]`).getBoundingClientRect(); return [window.innerWidth - r.left, r.top, r.width, r.height]; };
  window.athanorZones({ largeur: window.innerWidth, min: z("reduire"), max: z("agrandir"), fermer: z("fermer") }).catch(() => {}); // Go answers with athanorCadre
}

function initCadre() {
  if (!window.__athanorCadre || typeof window.athanorFenetre !== "function" || typeof window.athanorZones !== "function") return;
  cadre.actif = true;
  document.documentElement.classList.add("cadre");
  const barre = $("#fenetre-barre");
  barre.hidden = false;
  peindreCadre();
  envoyerZones();
  let attente = 0;
  window.addEventListener("resize", () => { cancelAnimationFrame(attente); attente = requestAnimationFrame(envoyerZones); });
  // dragging the bar moves the window (from 3 pixels on, so that a double click still maximizes)
  let depart = null;
  barre.addEventListener("mousedown", (e) => {
    const libre = !e.target.closest(CLIC_BARRE);
    if (libre) e.preventDefault(); // like Windows' bar: the field being typed in keeps the focus
    depart = e.button === 0 && e.detail === 1 && libre ? [e.screenX, e.screenY] : null;
  });
  barre.addEventListener("dragstart", (e) => e.preventDefault());
  window.addEventListener("mousemove", (e) => {
    if (!depart) return;
    if (!(e.buttons & 1)) { depart = null; return; }
    if (Math.abs(e.screenX - depart[0]) + Math.abs(e.screenY - depart[1]) < 3) return;
    depart = null; window.athanorFenetre("deplacer");
  });
  window.addEventListener("mouseup", () => { depart = null; });
  barre.addEventListener("dblclick", (e) => { if (!e.target.closest(CLIC_BARRE)) window.athanorFenetre("agrandir"); });
  barre.addEventListener("contextmenu", (e) => { e.preventDefault(); if (!e.target.closest(CLIC_BARRE)) window.athanorFenetre("menu"); });
  barre.addEventListener("click", async (e) => {
    const b = e.target.closest("button"); if (!b) return;
    if (b.dataset.fenetre) return window.athanorFenetre(b.dataset.fenetre); // the keyboard (the mouse goes through Go)
    if (b.dataset.bureau) return action(api("bureau/" + b.dataset.bureau, "POST"));
    if (b.hasAttribute("data-ecran")) return ouvrirEcran();
  });
}
initCadre();

// Closing Athanor's window while native pilots run (fermeture_windows.go): the question in our own dialog.
// Go waits for the answer: they go on in the background, they stop, or the window stays open.
window.athanorFermeture = (noms) => {
  if (typeof window.athanorFermer !== "function") return;
  const fond = $("#fermeture");
  const liste = Array.isArray(noms) ? noms.map(String) : [];
  $("#fermeture-titre").textContent = t("Pilots are still running");
  // locked: no project name (nothing of the projects shows while locked)
  $("#fermeture-texte").textContent = etat.verrouille || !liste.length ? t("Pilots are running in native Windows mode.") : t("Pilots are running in native Windows mode: {0}.", [liste.join(", ")]);
  $("#fermeture-aide").textContent = t("In the background, they go on without the window: reopen Athanor to follow them or stop them. Stopping them interrupts the cycle under way.");
  const libelles = { annuler: t("Cancel"), arreter: t("Stop them"), continuer: t("Keep them running") };
  fond.querySelectorAll("[data-fermer]").forEach((b) => { b.textContent = libelles[b.dataset.fermer]; });
  const fin = (choix) => {
    fond.hidden = true;
    fond.onclick = null;
    document.removeEventListener("keydown", clavier, true);
    window.athanorFermer(choix);
  };
  const garde = gardePopup(); // Enter activates only the focused button (Cancel at first)
  const clavier = (e) => {
    if (garde.touche(e)) { e.preventDefault(); e.stopPropagation(); }
    else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); fin("annuler"); }
  };
  document.removeEventListener("keydown", fond._clavier || (() => {}), true);
  fond._clavier = clavier;
  document.addEventListener("keydown", clavier, true);
  fond.onclick = (e) => { const b = e.target.closest("[data-fermer]"); if (b && !garde.clic(e)) fin(b.dataset.fermer); };
  fond.hidden = false;
  $('#fermeture [data-fermer="annuler"]').focus();
  window.athanorFermer("affiche");
};

// ----------------------------------------------------------------------------- every project at once: the bell, the All projects page
// what a project waits for from the user (null: nothing): its For you tasks, a connection to fix, the API budget
function besoinProjet(x) {
  // the rule lives in Go (besoinProjet, hub_dev.go): only its text and its page here
  switch (x.besoin) {
    case "pour_vous": return { texte: tn(x.pour_vous, "1 task on the For you page", "{0} tasks on the For you page", [x.pour_vous]), page: "pourvous" };
    case "attente_vous": return { texte: t("Claude is waiting for you"), page: "pourvous" };
    case "connexion": return { texte: t("Connection problem"), page: "suivi" };
    case "budget": return { texte: t("API budget or credit used up, Claude is waiting"), page: "suivi" };
    case "imprevu": return { texte: t("The pilot stopped unexpectedly"), page: "suivi" };
  }
  return null;
}
function phraseProjet(x) {
  if (x.imprevu) return t("The pilot stopped unexpectedly");
  if (!x.actif) return x.phase === "termine" ? t("Project finished") : t(TITRES_ARRET[x.arret] || "Pilot stopped");
  const base = { demarrage: t("Starting"), travail: t("Claude is working"), quota: t("Usage limit reached, Claude is waiting"), budget: t("API budget or credit used up, Claude is waiting"), attente_vous: t("Claude is waiting for you"), entre_cycles: t("Between two cycles"), erreur: t("Error, retry scheduled"), connexion: t("Connection problem") }[x.phase] || t("Pilot started");
  return [base, x.raison ? texteMessage(x.raison) : "", x.reprise ? t("Resumes {0}", [x.reprise]) : ""].filter(Boolean).join(" · ");
}
const projetsVisibles = (v) => (v.projets || []).filter((x) => !x.archive);
// the bell: in Athanor's title bar (Windows), else at the end of the header; the alerts of every module (/api/hub)
const alertesHub = () => (etat.hub && etat.hub.alertes) || [];
// M319: an information (a project's old site) counts on the bell and the menu until it has been seen (the bell
// opened, or its project's Deployment tab), remembered on this computer; it stays listed in the bell
const infosVues = () => { try { return JSON.parse(localStorage.getItem("athanor.infosVues") || "[]"); } catch (e) { return []; } };
const alertesComptees = () => { const vues = infosVues(); return alertesHub().filter((a) => !a.info || !vues.includes(a.empreinte)); };
function marquerInfosVues(projet) {
  const infos = alertesHub().filter((a) => a.info), vues = infosVues();
  const neuves = infos.filter((a) => (!projet || a.element === projet) && !vues.includes(a.empreinte)).map((a) => a.empreinte);
  if (!neuves.length) return;
  // the ones that are gone are forgotten: the list never grows
  try { localStorage.setItem("athanor.infosVues", JSON.stringify([...vues.filter((x) => infos.some((a) => a.empreinte === x)), ...neuves])); } catch (e) { /* storage off */ }
}
function boutonCloche(v, classe) {
  const n = alertesComptees().length;
  if (!n && !projetsVisibles(v).length && !((etat.hub || {}).ignorees || []).length) return "";
  const titre = etat.coupe ? t("Athanor no longer answers.") : n ? alertesVous(n) : t("Nothing needs you right now.");
  return `<button type="button" class="${classe} cloche${n ? " sonne" : ""}" data-notifs aria-haspopup="true" aria-expanded="${etat.notifsOuvert ? "true" : "false"}" aria-label="${h(titre)}" title="${h(titre)}"><svg width="15" height="15" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>${n ? `<span class="cloche-n">${n}</span>` : ""}</button>`;
}
// beside the bell, on the computer only and while a device is connected from afar: how many; a click lists them,
// and a device opens the Remote page on its line (rename it, remove it)
function boutonDistance(v, classe) {
  const n = !v.distant && v.distance_active ? v.connectes || 0 : 0;
  if (!n) return "";
  const titre = tn(n, "1 device connected remotely", "{0} devices connected remotely", [n]);
  return `<button type="button" class="${classe} cloche btn-distants" data-distants aria-haspopup="true" aria-expanded="${etat.distantsOuvert ? "true" : "false"}" aria-label="${h(titre)}" title="${h(titre)}">${ic("appareil")}<span class="cloche-n">${n}</span></button>`;
}
async function rendreDistants() {
  const m = $("#distants"), b = document.querySelector("[data-distants]");
  m.hidden = !etat.distantsOuvert || !b;
  if (m.hidden) return;
  const d = await api("distance").catch(() => null);
  if (!etat.distantsOuvert) return;
  const l = ((d || {}).appareils || []).filter((a) => a.en_ligne);
  m.innerHTML = `<div class="notifs-titre" id="distants-titre">${t("Connected remotely")}</div>
    <div class="alertes">${l.map((a) => `<a class="alerte distants-ligne" href="#distance" data-appareil="${h(a.id)}"><span class="point-appareil en-ligne" aria-hidden="true"></span><span class="alerte-texte"><b>${h(a.nom)}</b>${a.lieu ? `<span class="muet petit"> · ${h(a.lieu)}</span>` : ""}</span>${ic("droite")}</a>`).join("")
      || `<div class="muet petit notifs-vide">${t("No device is connected now.")}</div>`}</div>
    <a href="#distance" class="menu-nouveau">${t("Remote")} →</a>`;
  const r = b.getBoundingClientRect();
  m.style.top = r.bottom + 6 + "px";
  m.style.right = Math.max(8, Math.min(window.innerWidth - r.right, window.innerWidth - m.offsetWidth - 8)) + "px";
}
function fermerDistants(clavier) {
  etat.distantsOuvert = false; $("#distants").hidden = true;
  const b = document.querySelector("[data-distants]"); b?.setAttribute("aria-expanded", "false"); if (clavier) b?.focus();
}
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-distants]");
  if (b) { etat.distantsOuvert = !etat.distantsOuvert; b.setAttribute("aria-expanded", String(etat.distantsOuvert)); return rendreDistants(); }
  if (!etat.distantsOuvert) return;
  const a = ev.target.closest("#distants [data-appareil]");
  if (a) etat.appareilVise = a.dataset.appareil;
  if (a || !ev.target.closest("#distants")) fermerDistants();
});
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && etat.distantsOuvert) fermerDistants(true); });
// the Guide: a "?" beside the bell (it is no menu entry any more)
const boutonGuide = (classe) => `<a href="#guide" class="${classe} btn-guide"${etat.page === "guide" ? ' aria-current="page"' : ""} >${t("Guide")}</a>`;
// one alert on one line, "Dev, ma-boutique: why", and its actions as the server gives them: a page (View, through
// allerProjet for a Dev project) or a POST (Ignore, Reopen, an approval's decision). From a paired device only the
// actions marked distance stay active (the server refuses the others: 403).
function ligneAlerte(a, ignoree) {
  const m = ((etat.hub || {}).modules || []).find((x) => x.id === a.module) || { nom: a.module };
  const texte = t("{0}, {1}: {2}", [t(m.nom), a.titre, t(a.raison, (a.args || []).map(texteMessage))]);
  const distant = (etat.vue || {}).distant;
  const actions = (a.actions || []).map((x, i) => x.page ? `<a class="btn btn-petit" href="${h(x.page)}"${x.projet ? ` data-projet="${h(x.projet)}" data-cible="${h(x.page.slice(1))}"` : ""}>${h(t(x.libelle))}</a>`
    : `<button type="button" class="btn btn-petit${x.id === "accepter" ? " btn-primaire" : ""}" data-alerte="${h(x.id)}" data-empreinte="${h(a.empreinte)}" data-i="${i}"${distant && !x.distance ? ` disabled title="${h(t("On the computer only"))}"` : ""}>${h(t(x.libelle))}</button>`).join("");
  return `<div class="alerte${ignoree ? " ignoree" : ""}${a.approbation ? " alerte-appr" : ""}" data-module="${h(a.module)}"><span class="dot${ignoree || a.info ? "" : " quota"}" aria-hidden="true"></span><span class="alerte-texte">${h(texte)}</span><span class="alerte-actions">${actions}</span></div>`;
}
function rendreNotifs(v) {
  const m = $("#notifs"), bouton = document.querySelector("[data-notifs]");
  m.hidden = !etat.notifsOuvert || !bouton;
  if (m.hidden) return;
  const liste = alertesHub(), cachees = (etat.hub || {}).ignorees || [];
  const html = `<div class="notifs-titre" id="notifs-titre">${t("Alerts")}</div>
    <div class="alertes">${liste.map((a) => ligneAlerte(a, false)).join("") || `<div class="muet petit notifs-vide">${etat.coupe ? t("Athanor no longer answers.") : t("Nothing needs you right now.")}</div>`}</div>
    ${cachees.length ? `<details class="alertes-ignorees"${etat.ignoreesOuvert ? " open" : ""}><summary>${t("Ignored alerts ({0})", [cachees.length])}</summary><div class="alertes">${cachees.map((a) => ligneAlerte(a, true)).join("")}</div></details>` : ""}
    <a href="#global" class="menu-nouveau">${t("Projects")} →</a>`;
  if (m.dataset.html !== html) { m.dataset.html = html; m.innerHTML = html; }
  const r = bouton.getBoundingClientRect();
  m.style.top = r.bottom + 6 + "px";
  m.style.right = Math.max(8, Math.min(window.innerWidth - r.right, window.innerWidth - m.offsetWidth - 8)) + "px"; // never past the left edge (phone)
}
function fermerNotifs(clavier) { etat.notifsOuvert = false; if (etat.vue) rendreBandeau(etat.vue); if (clavier) document.querySelector("[data-notifs]")?.focus(); }
document.addEventListener("click", (ev) => {
  if (ev.target.closest("[data-notifs]")) {
    etat.notifsOuvert = !etat.notifsOuvert; if (etat.notifsOuvert) marquerInfosVues(); if (etat.vue) rendreBandeau(etat.vue);
    // opened from the keyboard (no pointer: detail 0): the list sits at the end of the page, so the focus goes into it
    if (etat.notifsOuvert && ev.detail === 0) $("#notifs").querySelector("a, button, summary")?.focus();
  }
  else if (etat.notifsOuvert && !ev.target.closest("#notifs")) fermerNotifs();
});
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && etat.notifsOuvert) fermerNotifs(true); });
// a project of the bell or of the All projects page: chosen, then the page it needs shown
async function allerProjet(nom, page) {
  etat.projet = nom; etat.evenements = []; etat.dernierJournal = 0; etat.ouverts.clear();
  await action(api("projets/choisir", "POST", { nom }));
  await rafraichir(true); // the page first: the bell's /api/hub comes with the next tick
  if (etat.page !== page) location.hash = "#" + page; else rendrePage();
}
function cliqueProjet(ev) {
  const a = ev.target.closest("a[data-cible]"); if (!a) return;
  ev.preventDefault(); fermerNotifs();
  allerProjet(a.dataset.projet, a.dataset.cible);
}
$("#notifs").addEventListener("click", async (ev) => {
  if (ev.target.closest("summary")) { etat.ignoreesOuvert = !ev.target.closest("details").open; return; }
  const b = ev.target.closest("button[data-alerte]");
  if (b) { // the alert's action as the server describes it; the focus goes to the bell's first action left
    const a = [...alertesHub(), ...((etat.hub || {}).ignorees || [])].find((x) => x.empreinte === b.dataset.empreinte);
    const x = a && (a.actions || [])[b.dataset.i];
    if (!x) return;
    b.disabled = true;
    if (a.approbation) return deciderDepuisCloche(a.approbation, x, b);
    const r = await agirAlerte(x, b);
    if (r && r.page) { fermerNotifs(); return allerProjet(r.projet, r.page.slice(1)); } // I take over: the server's sheet
    etat.hub = await api("hub").catch(() => etat.hub);
    if (etat.vue) rendreBandeau(etat.vue);
    const suite = $("#notifs .alerte-actions .btn") || document.querySelector("[data-notifs]"); if (suite) suite.focus();
    return;
  }
  if (ev.target.closest("a") && !ev.target.closest("a[data-cible]")) fermerNotifs(); else cliqueProjet(ev);
});
// an alert's POST action (b its button, disabled by the caller), from the bell or a mission's incident card: the
// answer, null when cancelled or refused (the button is back)
async function agirAlerte(x, b) {
  // M137: a prod incident's Retry and Go back ask for the owner's accord first
  const preuve = x.accord ? await preuveMdp(t("{0} in production: retype Athanor's password.", [t(x.libelle)]), { ok: t(x.libelle) }, t("{0} in production?", [t(x.libelle)])) : {};
  if (preuve === false) { b.disabled = false; return null; }
  if (x.route.endsWith("/incident") && x.corps.action !== "main") { b.textContent = t("Working…"); toast(t("Working… the site is checked from this PC right after.")); }
  const r = await action(api(x.route, "POST", { ...x.corps, ...preuve }));
  if (r && r.deploiement) toast(r.deploiement.etat === "ok" ? t("Done: the site answers again.") : t(r.deploiement.erreur || "Failed"), r.deploiement.etat === "ok" ? "ok" : "erreur");
  if (!r) { b.disabled = false; b.textContent = t(x.libelle); }
  return r || null;
}
$("#page").addEventListener("click", cliqueProjet);
// an approval decided from the bell: an access needs its vault entry and the window a password, so those open
// the approval's card on For you; the others are sent at once
async function deciderDepuisCloche(ap, x, b) {
  const r = await api("hub/approbations").catch(() => ({}));
  if (((ap.action === "demander_acces" || (ap.details || {}).seule_cle === "oui") && x.id !== "refuser") || r.mot_de_passe_requis || r.appareil_requis) {
    fermerNotifs(); etat.apprCible = ap.id;
    // a project removed since (owner's note, 2026-11-17): its card on Approvals, outside any project, never a dead end
    if (!((etat.vue || {}).projets || []).some((p) => p.nom === ap.projet)) { location.hash = "#approbations"; return; }
    return allerProjet(ap.projet, "pourvous");
  }
  if (x.id === "toujours" && !(await confirmerToujours(ap))) { b.disabled = false; return; }
  if (!(await deciderApprobation(x.corps))) b.disabled = false;
}
const confirmerToujours = (ap) => confirmer(ap.action === "plan_serveur" ? t("Accepted, and the next plans of {0} on {1} that only change things (nothing destructive) are accepted without asking you.", [ap.projet, (ap.details || {}).nom || (ap.details || {}).serveur])
  : t("Accepted, and the next “{0}” requests of {1} are accepted without asking you.", [ap.action, ap.projet]), { ok: t("Never ask again"), annuler: t("Cancel") });
// POST /api/hub/approbations, then the bell, the header and the page read again
async function deciderApprobation(corps) {
  const r = await action(api("hub/approbations", "POST", corps));
  if (!r) return null;
  toast(r.etat === "refusee" ? t("Refused: the agent is told and does without it.") : t("Accepted: the agent is told and carries on."), "ok");
  etat.hub = await api("hub").catch(() => etat.hub);
  if (etat.vue) rendreBandeau(etat.vue);
  if (["pourvous", "accueil", "approbations"].includes(etat.page)) rendrePage();
  return r;
}

// the header of a page outside a project: the module's name, and what runs and waits in every module (as the bell counts)
function phraseGlobale(m) {
  const n = alertesComptees().length, actifs = ((etat.hub || {}).elements || []).filter((e) => e.etat === "actif").length;
  const page = m && m.id === "hub" ? m.pages.find((x) => x.hash === "#" + pageParente(etat.page)) : null; // Home, Projects
  return { classe: n ? "quota" : actifs ? "travaille" : "", titre: page ? t(page.libelle) : m ? t(m.nom) : etat.page === "guide" ? t("Guide") : "Athanor Hub", sous: [actifs ? t("{0} in progress", [actifs]) : t("idle"), n && alertesVous(n)].filter(Boolean).join(" · ") };
}
// the pages of a module that works on the selector's project (Studio): Start, access, the project's line
const avecProjet = (m) => !!m && !!m.projet;
// a rebuild keeps the keyboard focus on the same element (same identifying attributes), else the focus fell to the page
function cleFocus(x) {
  const s = ["id", "data-href", "data-page", "data-filtre", "data-act", "data-notifs", "data-guide", "data-projet", "data-cible", "data-theme", "href"].filter((a) => x.hasAttribute(a)).map((a) => `[${a}="${CSS.escape(x.getAttribute(a))}"]`).join("");
  return s && x.tagName.toLowerCase() + s;
}
const FOCALISABLES = "a[href], a[data-href], button, input, select, textarea, summary, [tabindex]";
function garderFocus(zone, rendre, parRang = true) {
  const a = document.activeElement, dedans = a && a !== zone && zone.contains(a), cle = dedans ? cleFocus(a) : "";
  // no identifying attribute (a button of Settings…): the same rank among the zone's focusable elements
  const rang = parRang && dedans && !cle ? [...zone.querySelectorAll(FOCALISABLES)].indexOf(a) : -1;
  rendre();
  const b = cle ? zone.querySelector(cle) : rang >= 0 ? zone.querySelectorAll(FOCALISABLES)[rang] : null;
  if (b && b !== document.activeElement) b.focus({ preventScroll: true });
}

// ----------------------------------------------------------------------------- shell: header, sidebar, project picker
// what the pilot receives from the vault, next to Start (summary computed by the server)
const pl = (n) => new Intl.PluralRules(document.documentElement.lang || "en").select(n) !== "one"; // plural in the page's language (0 is singular in French)
function blocAccesDemarrer(ac) {
  const recu = [ac.secrets && (pl(ac.secrets) ? t("{0} keys", [ac.secrets]) : t("{0} key", [ac.secrets])),
    ac.variables && (pl(ac.variables) ? t("{0} variables", [ac.variables]) : t("{0} variable", [ac.variables]))].filter(Boolean);
  // C-M218-2: the badge also counts the server keys Athanor keeps, so the sentence says them
  const phrase = (recu.length ? t("The pilot will have access to: {0}.", [recu.join(", ")]) : t("The pilot receives nothing from the vault."))
    + (ac.infra ? " " + t(pl(ac.infra) ? "{0} server keys kept by Athanor" : "{0} server key kept by Athanor", [ac.infra]) + "." : "");
  const verrou = ac.etat === "verrouille" ? `<span class="badge badge-infra" title="${h(t("The vault is locked: the pilot's file is not updated until you unlock it."))}">${t("vault locked")}</span>` : "";
  return `<span class="acces-demarrer"><a class="badge" href="#acces" title="${h(t("Open the Access panel"))}">${pl(ac.total) ? t("{0} accesses", [ac.total]) : t("{0} access", [ac.total])}</a>${verrou}<span class="muet petit">${h(phrase)}</span></span>`;
}

// the button that unblocks what the pilot waits for (3.3.4): the page where it is done
function boutonDeblocage(v) {
  const e = v.etat || {}, lien = (href, lib, cl = "") => `<a class="btn${cl}" href="${href}">${t(lib)}</a>`;
  if (!v.actif) return (v.projet || {}).imprevu ? lien("#journal", "View the log") : "";
  switch (e.phase) {
    case "attente_vous": return lien("#pourvous", "Answer", " btn-primaire");
    case "quota": return lien("#projet", "Connections and limits");
    case "budget": case "connexion": return lien("#claude", "Settings › Claude");
    case "erreur": return lien("#journal", "View the log");
  }
  return "";
}
function rendreBandeau(v) {
  const mp = moduleDePage(pageParente(etat.page)), global = !avecProjet(mp);
  const p = global ? phraseGlobale(mp) : phraseEtat(v);
  const boutons = [];
  // what the pilot goes on despite (an MCP server, the GitHub push): never a stop, said in yellow
  const soucis = !global && v.actif ? ((v.etat || {}).soucis || []).map(texteMessage) : [];
  if (v.projet && !global && v.projet.acces && (v.projet.acces.total || v.projet.acces.etat === "verrouille")) boutons.push(blocAccesDemarrer(v.projet.acces));
  if (v.kit_valide && v.projet && !global) {
    const deblocage = boutonDeblocage(v);
    if (deblocage) boutons.push(deblocage);
    if (v.actif) {
      // what was changed while this pilot runs and that it has not taken yet (en_attente, from what the pilot
      // itself says it read): the working mode at its next cycle, the settings when it restarts (asked by
      // the app for the end of the cycle; cancelled, a button asks it again)
      const attente = v.en_attente || [];
      if (attente.includes("modes")) boutons.push(`<span class="btn btn-attente inerte" title="${h(t("The pilot reads the working mode when a cycle starts: the cycle under way keeps the one it started with."))}">${t("New working mode: taken at the end of this cycle")}</span>`);
      if (attente.includes("reglages") && !v.arret_demande) boutons.push(`<button class="btn btn-attente" data-act="redemarrer-apres-cycle" title="${h(t("The pilot runs with the settings it started with. Click to restart it at the end of this cycle."))}">${ic("actualiser")} ${t("New settings: restart after cycle")}</button>`);
      // a stop asked for the end of the cycle: the button says it, and a click withdraws it
      if (v.arret_demande) boutons.push(`<button class="btn btn-attente" data-arret="annuler" title="${h(t("Click to cancel: the pilot then goes on after this cycle."))}">${v.arret_demande === "relance" ? t(attente.includes("reglages") ? "Restart at the end of the cycle: new settings" : "Restart requested: end of cycle") : t("Stop requested: end of cycle")}</button>`);
      boutons.push(`<button class="btn${v.arret_demande ? " btn-danger" : ""}" data-act="arreter">${t(v.arret_demande ? "Stop now" : "Stop")}</button>`);
    } else {
      // right after a click, the pilot takes a few seconds to show up: no second start
      const enDemarrage = (etat.demarrage[v.projet.nom] || 0) > Date.now();
      boutons.push(`<button class="btn btn-primaire" data-act="demarrer" ${enDemarrage ? "disabled" : ""}>${enDemarrage ? t("Starting…") : t("Start")}</button>`);
    }
    if (v.bureau && v.bureau.disponible && !cadre.actif) boutons.push(v.bureau.ecran
      ? `<button class="btn" data-ecran title="${h(t("Go and see what Claude is showing (windows on the “Claude” desktop)"))}">${t("See the windows Claude opened")}</button>`
      : `<button class="btn" data-bureau="voir" title="${h(t("Go and see what Claude is showing (windows on the “Claude” desktop)"))}">${t("See the windows Claude opened")}</button>`);
  }
  const maj = v.maj || {};
  if (maj.en_cours === "telechargement") boutons.unshift(`<button class="btn btn-maj" disabled>${t("Downloading the update… {0} %", [maj.avancement || 0])}</button>`);
  else if (maj.en_cours === "redemarrage") boutons.unshift(`<button class="btn btn-maj" disabled>${t("Athanor restarts…")}</button>`);
  else if (maj.disponible) boutons.unshift(`<button class="btn btn-maj" data-maj="voir" title="${h(t("Athanor {0} is available (you have {1})", [maj.derniere, v.version]))}">${ic("maj")} ${t("Update to {0}", [h(maj.derniere)])}</button>`);
  if (!cadre.actif) boutons.push(boutonDistance(v, "btn"), boutonCloche(v, "btn"), boutonGuide("btn"));
  rendreBarre(v);
  const nbActifs = (v.projets || []).filter((x) => x.actif).length;
  const html = `<div class="etat-phrase"><h1 title="${h(p.titre)}"><span class="point ${p.classe}"></span><span>${h(p.titre)}</span></h1><div class="sous" title="${h(p.sous)}">${h(p.sous)}</div>${soucis.length ? `<div class="soucis petit" title="${h(soucis.join(" · "))}"><span class="badge badge-souci">${t("non-blocking")}</span> ${h(soucis.join(" · "))}</div>` : ""}</div><div class="actions">${boutons.join("")}</div>`;
  // rebuilt only when it changed, keeping the focus (the bell, the "?" under the keyboard)
  $("#bandeau").classList.toggle("bandeau-global", global); // C-M218-12: on a phone its title is already in the bar above
  if ($("#bandeau").dataset.html !== html) garderFocus($("#bandeau"), () => { $("#bandeau").innerHTML = html; $("#bandeau").dataset.html = html; });
  if (etat.distantsOuvert && !document.querySelector("[data-distants]")) fermerDistants(); // the last device left
  // only what changed: a refresh with the same data sends no mutation to the menu
  const ecrire = (el, x, attr = "textContent") => { if (el[attr] !== x) el[attr] = x; };
  ecrire($("#nav-sous"), nbActifs ? (nbActifs === 1 ? t("1 project running") : t("{0} projects running", [nbActifs])) : t("idle"));
  ecrire($("#bm-titre"), v.projet && !global ? v.projet.nom : p.titre);
  const nv = $("#nav-version");
  ecrire(nv, v.version ? "v" + v.version : "");
  nv.classList.toggle("maj-dispo", !!maj.disponible);
  ecrire(nv, maj.disponible ? t("Athanor {0} is available (you have {1})", [maj.derniere, v.version]) : t("Version of Athanor: click to look for an update"), "title");
  const sel = $("#sel-projet");
  sel.setAttribute("aria-expanded", etat.selecteurOuvert ? "true" : "false");
  sel.innerHTML = v.projet ? `<span class="dot ${classePhase(v.projet)}"></span><span class="nom" title="${h(v.projet.nom)}">${h(v.projet.nom)}</span><span class="chevron">${ic("bas")}</span>` : `<span class="nom muet">${t("Choose a project")}</span><span class="chevron">${ic("bas")}</span>`;
  marquerNav(v);
  ecrire($("#btn-verrou"), !v.mot_de_passe, "hidden");
  if (v.projet && etat.projet !== v.projet.nom) etat.projet = v.projet.nom;
  rendreSelecteur(v);
  rendreNotifs(v);
}

function rendreSelecteur(v) {
  const m = $("#menu-projets"); if (!m) return;
  m.hidden = !etat.selecteurOuvert;
  if (!etat.selecteurOuvert) { m.dataset.html = ""; return; }
  const q = (etat.rechercheProjet || "").toLowerCase();
  const liste = (v.projets || []).filter((x) => !x.archive && (!q || x.nom.toLowerCase().includes(q) || x.dossier.toLowerCase().includes(q)));
  const archives = (v.projets || []).filter((x) => x.archive).length;
  const avaitFocus = document.activeElement && document.activeElement.id === "sel-recherche";
  const pos = avaitFocus ? document.activeElement.selectionStart : 0;
  const html = `<input type="text" id="sel-recherche" placeholder="${h(t("Search a project…"))}" value="${h(etat.rechercheProjet || "")}">
    <div class="menu-liste">${liste.map((x) => `<a href="#suivi" data-projet="${h(x.nom)}" title="${h(x.nom)}" class="${x.courant ? "actif" : ""}"><span class="dot ${classePhase(x)}"></span><span class="nom">${h(x.nom)}</span><span class="muet petit">${x.actif ? t(x.phase === "quota" || x.phase === "budget" || x.phase === "attente_vous" ? "waiting" : "running") : t("stopped")}${x.attente ? " · " + t("{0} queued", [x.attente]) : ""}${x.pour_vous ? " · " + t("{0} for you", [x.pour_vous]) : ""}</span></a>`).join("") || `<div class="vide">${t("No project.")}</div>`}</div>
    ${v.projet ? `<a href="#projet" class="menu-nouveau menu-gerer">${t("Manage this project")}</a>` : ""}
    <a href="#nouveau" class="menu-nouveau">+ ${t("New project")}</a>
    <a href="#rejoindre" class="menu-nouveau">${ic("echange")} ${t("Join a project")}</a>
    ${archives ? `<a href="#archives" class="menu-nouveau menu-archives">${t("Archived projects ({0})", [archives])}</a>` : ""}`;
  // rebuilt only when it changes: the list keeps its scroll and the keyboard focus between refreshes
  if (m.dataset.html === html) return;
  const ouverture = !m.dataset.html;
  m.dataset.html = html; m.innerHTML = html;
  const r = $("#sel-recherche"); if (r && (avaitFocus || ouverture)) { r.focus(); r.setSelectionRange(pos, pos); }
}

// Stop now cuts the cycle: asked first, with Stop after cycle offered instead. A stop asked for the end of
// the cycle shows on its button at once (then from the state), and can be withdrawn from it.
async function arreterPilote(b) {
  if ((etat.vue || {}).arret_demande) {
    const c = await choisir(t("The current cycle is cut off: what Claude has not saved yet is lost, and will be done again at the next start.\n\nA stop at the end of this cycle is already asked: waiting for it loses nothing."), [
      { id: "", texte: t("Wait for the end of the cycle"), primaire: true }, { id: "maintenant", texte: t("Stop now"), danger: true }],
      { titre: t("Stop the pilot now?"), large: true });
    if (c === "maintenant") { b.disabled = true; await action(api("pilote/arreter", "POST")); setTimeout(rafraichir, 800); }
    return;
  }
  // M298: three ways, as the request asks: the pause keeps the server tasks of the project's deployment, a stop cancels them
  const c = await choisirArret(t("Stop the pilot?"), ["jalon", "pause", "immediat"], {
    jalon: "Finish the current milestone: Claude completes it and saves it, then the pilot stops. Nothing is lost. A deployment set after each milestone still puts this milestone online.",
    pause: "Put on pause: the pilot stops now and the project's deployment waits. Its server tasks stay and change nothing until Start.",
    immediat: "Stop immediately: the current cycle is cut off and the server tasks of the project's deployment are cancelled. Start does again what was not saved." });
  if (c === "immediat" || c === "pause") { b.disabled = true; await action(api(c === "pause" ? "pilote/pause" : "pilote/arreter", "POST")); setTimeout(rafraichir, 800); }
  if (c === "jalon") return arreterApresCycle(b);
}
// M251: the ways to stop offered (jalon, pause, immediat), each said in one paragraph; the choice, or null
const LIBELLES_ARRET = { jalon: "Finish the current milestone", pause: "Put on pause", immediat: "Stop immediately" }; // M258: the request's words
function choisirArret(titre, modes, textes) {
  return choisir(modes.map((x) => t(textes[x])).join("\n\n"), [{ id: "", texte: t("Cancel") },
    ...modes.map((x) => ({ id: x, texte: t(LIBELLES_ARRET[x]), primaire: x === "jalon", danger: x === "immediat" }))], { titre, large: true });
}
async function arreterApresCycle(b) {
  if (b) { b.disabled = true; b.textContent = t("Stop requested: end of cycle"); }
  await action(api("pilote/arreter-apres-cycle", "POST"));
  await rafraichir();
}
async function annulerArret(b) {
  const c = await choisir(t("The pilot will stop at the end of this cycle. Cancel this stop and let it go on?"), [
    { id: "", texte: t("Keep the stop") }, { id: "annuler", texte: t("Let it go on"), primaire: true }]);
  if (c !== "annuler") return;
  b.disabled = true;
  await action(api("pilote/annuler-arret", "POST"));
  await rafraichir();
}

$("#bandeau").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button"); if (!b) return;
  if (b.dataset.act === "demarrer") return demarrerPilote(b);
  if (b.dataset.act === "arreter") return arreterPilote(b);
  if (b.dataset.act === "arreter-apres-cycle") return arreterApresCycle(b);
  if (b.dataset.arret === "annuler") return annulerArret(b);
  if (b.dataset.act) { b.disabled = true; await action(api("pilote/" + b.dataset.act, "POST")); setTimeout(rafraichir, 800); }
  if (b.dataset.bureau) await action(api("bureau/" + b.dataset.bureau, "POST"));
  if (b.hasAttribute("data-ecran")) ouvrirEcran();
});

// Claude's screen on the Linux side (Linux, or Linux programs under WSL): a picture refreshed every 2 s
// while the window is open.
let minuterieEcran = null;
// one picture at a time: the next one is asked 2 s after the previous one arrived (a capture can take longer)
async function majEcran() {
  minuterieEcran = null;
  if ($("#ecran").hidden) return;
  try {
    const r = await api("ecran");
    if ($("#ecran").hidden) return;
    $("#ecran-img").src = "data:image/png;base64," + r.png;
    $("#ecran-img").hidden = false; $("#ecran-msg").hidden = true;
  } catch (e) {
    $("#ecran-img").hidden = true; $("#ecran-msg").hidden = false; $("#ecran-msg").textContent = e.message;
  }
  if (!$("#ecran").hidden && !minuterieEcran) minuterieEcran = setTimeout(majEcran, 2000);
}
function ouvrirEcran() {
  $("#ecran-titre").textContent = t("Claude's screen");
  $("#ecran-fermer").textContent = t("Close");
  $("#ecran-msg").textContent = t("Loading…"); $("#ecran-msg").hidden = false; $("#ecran-img").hidden = true;
  $("#ecran").hidden = false;
  clearTimeout(minuterieEcran); majEcran();
}
function fermerEcran() { $("#ecran").hidden = true; clearTimeout(minuterieEcran); minuterieEcran = null; }
$("#ecran-fermer").addEventListener("click", fermerEcran);
$("#ecran").addEventListener("click", (ev) => { if (ev.target.id === "ecran") fermerEcran(); });
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && !$("#ecran").hidden) fermerEcran(); });
function fermerSelecteur() { etat.selecteurOuvert = false; $("#menu-projets").hidden = true; $("#sel-projet").setAttribute("aria-expanded", "false"); }
$("#sel-projet").addEventListener("click", () => { etat.selecteurOuvert = !etat.selecteurOuvert; etat.rechercheProjet = ""; $("#sel-projet").setAttribute("aria-expanded", etat.selecteurOuvert ? "true" : "false"); if (etat.vue) rendreSelecteur(etat.vue); });
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && etat.selecteurOuvert) fermerSelecteur(); });
$("#menu-projets").addEventListener("input", (ev) => { if (ev.target.id === "sel-recherche") { etat.rechercheProjet = ev.target.value; rendreSelecteur(etat.vue); } });
$("#menu-projets").addEventListener("click", async (ev) => {
  const a = ev.target.closest("a"); if (!a) return;
  fermerSelecteur();
  if (!a.dataset.projet) return; // "+ New project": normal navigation
  ev.preventDefault();
  await allerProjet(a.dataset.projet, avecProjet(moduleDePage(etat.page)) ? etat.page : "suivi"); // outside a project module: its first page
});
document.addEventListener("click", (ev) => { if (etat.selecteurOuvert && !ev.target.closest("#sel-projet, #menu-projets")) fermerSelecteur(); });

// the sidebar's "Remote": how many devices are connected now (a device sees its own notifications there, never the pairing)
function marquerDistance(v) {
  const a = document.querySelector('#onglets-module a[data-page="distance"]'); if (!a) return;
  const n = v.distance_active ? v.connectes || 0 : 0;
  a.dataset.connectes = n ? String(n) : ""; a.title = v.distance_active ? tn(n, "Remote access on: 1 device connected", "Remote access on: {0} devices connected", [n]) : "";
  a.classList.toggle("distance-active", !!v.distance_active);
}
// phones: the sidebar is a drawer (Menu button), closed again by a choice or a tap beside it
// open: the page under the veil is inert (the keyboard stays in the drawer), Escape closes it back to the Menu button
// closed on a phone, the drawer is inert too: the keyboard never enters it off-screen
const TEL = matchMedia("(max-width: 700px)"); // the one phone threshold (the CSS has the same)
// M227c: the height of the content area, for a chat that fills it on a phone (app.css: --h-page)
if (window.ResizeObserver && document.getElementById("page")) new ResizeObserver(([e]) => document.documentElement.style.setProperty("--h-page", Math.floor(e.contentRect.height) + "px")).observe(document.getElementById("page"));
function menuMobile(ouvert) { document.body.classList.toggle("menu-ouvert", ouvert); $("#btn-menu").setAttribute("aria-expanded", String(ouvert)); $("main.principal").inert = ouvert; $("#nav-tiroir").inert = TEL.matches && !ouvert; }
menuMobile(false);
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && document.body.classList.contains("menu-ouvert")) { menuMobile(false); $("#btn-menu").focus(); } });
TEL.addEventListener("change", () => menuMobile(false)); // a drawer left open never freezes the desktop page
$("#btn-menu").addEventListener("click", () => menuMobile(!document.body.classList.contains("menu-ouvert")));
$("#voile-menu").addEventListener("click", () => menuMobile(false));
$("#nav-tiroir").addEventListener("click", (ev) => { if (ev.target.closest("nav a")) menuMobile(false); });

// The one-level menu (Home, Projects, one entry per module with pages, Settings at the bottom) and the
// tabs of the module shown: both from /api/hub, never a list of pages here.
// New project and the archives open from the Projects page: its entry stays lit there
// pageParente: the page whose menu entry stays lit for this one (PageModule.Fils), else itself
const pageParente = (page) => { for (const m of etat.hubModules || []) for (const p of m.pages || []) if ((p.fils || []).includes("#" + page)) return p.hash.slice(1); return page; };
etat.pagesModules = (() => { try { return JSON.parse(localStorage.getItem("athanor.pagesModules") || "{}"); } catch (e) { return {}; } })();
function moduleDePage(page) {
  const ms = etat.hubModules || [];
  return ms.find((m) => (m.pages || []).some((p) => p.hash === "#" + page)) || null;
}
// a module's entry opens the page last seen in it, else its first page
const entreeModule = (m) => (m.pages.some((p) => p.hash === etat.pagesModules[m.id]) ? etat.pagesModules[m.id] : m.pages[0].hash);
function rendreMenu(modules) {
  etat.hubModules = modules;
  const lien = (cible, attrs, icone, libelle) => `<a data-href="${h(cible)}" tabindex="0" ${attrs}><span class="ico ico-${h(icone)}" aria-hidden="true"></span><span class="nav-lib">${h(t(libelle))}</span><span class="nb"></span></a>`;
  let haut = "", bas = "", autres = "";
  for (const m of modules) {
    if (!(m.pages || []).length) continue;
    // the hub's pages of order 90 and up (the audit log) sit at the bottom, above Settings; My Athanors apart
    if (m.id === "hub") for (const p of m.pages) { const l = lien(p.hash, `data-module="hub" data-page="${h(p.hash.slice(1))}"`, p.icone, p.libelle); if (p.hash === "#athanors") autres = l; else if (p.ordre >= 90) bas += l; else haut += l; }
    else if (m.id === "reglages") bas += lien(entreeModule(m), `data-module="${h(m.id)}"`, m.id, m.nom);
    else haut += lien(entreeModule(m), `data-module="${h(m.id)}"`, m.id, m.nom);
  }
  if (autres) haut += `<div class="nav-separation" role="separator"></div>${autres}`; // the other Athanors, after this one's own parts
  if (haut + bas !== etat.menuHtml) { etat.menuHtml = haut + bas; garderFocus($("#nav-tiroir"), () => { $("#nav-menu").innerHTML = haut; $("#nav-bas").innerHTML = bas; }); }
  marquerMenu();
  if (etat.vue) rendreBandeau(etat.vue); // the header knows the page's module now
}
// the entry of the page shown lit (aria-current), and its module's tabs
function marquerMenu() {
  const page = pageParente(etat.page), m = moduleDePage(page);
  document.querySelectorAll("#nav-tiroir nav a").forEach((a) => {
    const actif = a.dataset.page ? a.dataset.page === page : !!m && a.dataset.module === m.id;
    a.classList.toggle("actif", actif);
    if (actif !== a.hasAttribute("aria-current")) { if (actif) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current"); }
  });
  rendreOnglets(m);
  if (etat.vue) marquerNav(etat.vue);
}
// one line of tabs at the top of the module's area (Dev: with its project selector); none for one page
function rendreOnglets(m) {
  const dev = avecProjet(m), pages = m && m.id !== "hub" ? m.pages : [];
  const html = pages.length > 1 || dev ? pages.map((p) => `<a data-href="${h(p.hash)}" tabindex="0" data-page="${h(p.hash.slice(1))}"${p.hash === "#" + etat.page ? ' class="actif" aria-current="page"' : ""}>${h(t(p.libelle))}<span class="nb"></span></a>`).join("") : "";
  $("#selecteur").hidden = !dev;
  $("#barre-onglets").hidden = !html;
  const nav = $("#onglets-module");
  if (nav.dataset.html === html + etat.langue) return;
  nav.dataset.html = html + etat.langue; nav.innerHTML = html;
  if (m) nav.setAttribute("aria-label", t(m.nom));
  // the active tab centred in the line (phones scroll it sideways), once laid out
  requestAnimationFrame(() => { const a = nav.querySelector(".actif"); if (!a) return; const x = a.getBoundingClientRect(), n = nav.getBoundingClientRect(); nav.scrollLeft += x.left - n.left - (n.width - x.width) / 2; });
}
// the counters on the menu and the tabs: Requests queued, For you, the projects that need the user, Remote
function marquerNav(v) {
  const nb = (sel, n, alerte, titre) => {
    const b = document.querySelector(sel + " .nb"); if (!b) return;
    const c = "nb" + (n ? " pastille" + (alerte ? " pastille-alerte" : "") : ""), txt = String(n || ""), ti = (n && titre) || "";
    if (b.className !== c) b.className = c; // only what changed: an unchanged menu sends no mutation
    if (b.textContent !== txt) b.textContent = txt;
    if (b.title !== ti) b.title = ti;
  };
  const besoins = etat.hub ? alertesComptees().length : projetsVisibles(v).filter(besoinProjet).length; // every module, as the bell counts
  nb('#nav-menu a[data-page="global"]', besoins, true, alertesVous(besoins));
  nb('#onglets-module a[data-page="demandes"]', v.attente);
  nb('#onglets-module a[data-page="livraison"]', v.livraisons); // a count, not an alert: neutral (app.css)
  nb('#onglets-module a[data-page="pourvous"]', v.pour_vous, true);
  marquerDistance(v);
}
// the menu keeps the HTML's entries if it fails (locked: loaded again once unlocked)
// C3: one /api/hub per load or refresh tick: the menu and the pages reuse the answer the tick read less than a second ago
const lireHub = () => (etat.hub && Date.now() - (etat.hubLu || 0) < 1000 ? Promise.resolve(etat.hub) : api("hub"));
const chargerMenu = () => etat.verrouille ? Promise.resolve() : lireHub().then((d) => rendreMenu(d.modules || [])).catch(() => {});
function traduireNav() {
  if (etat.hubModules) rendreMenu(etat.hubModules);
  else document.querySelectorAll("#nav-tiroir [data-libelle]").forEach((x) => { x.textContent = t(x.dataset.libelle); });
  $("#nav-bas").setAttribute("aria-label", t("Settings"));
  $("#btn-verrou").textContent = t("Lock");
  $("#btn-verrou").title = t("Lock now");
  $("#btn-urgence").textContent = t("Emergency stop");
  $("#verrou-titre").textContent = t("Application locked");
  $("#verrou-mdp").placeholder = t("Password");
  $("#verrou-bouton").textContent = t("Unlock");
}

// a count in words, singular or plural (never "task(s)"): the key for 1, else the plural key
function tn(n, un, plusieurs, args) { return t(Number(n) === 1 ? un : plusieurs, args); }
// the bell's count in words, singular or plural (never "alert(s)")
function alertesVous(n) { return n === 1 ? t("1 alert needs you") : t("{0} alerts need you", [n]); }
function naviguer() {
  if (document.body.classList.contains("menu-ouvert")) menuMobile(false);
  let page = (location.hash || "#accueil").slice(1);
  // "#page@block": the page, then that block of it shown (the Guide's buttons: Settings › Options › GitHub…)
  let ancre = "";
  if (page.includes("@")) { [page, ancre] = page.split("@", 2); history.replaceState(null, "", "#" + page); }
  if (ancre === "bloc-pcs") { ouvertIci("pcs-repli"); etat.ouvertsIci.pcsOuvert = true; } // a folded block the link points at: shown open
  if (ancre) montrerAncre(ancre);
  // the application's options are a tab of the settings now (older links, and the texts that say "Options")
  if (page === "options") { etat.ongletReglages = "options"; history.replaceState(null, "", "#reglages"); page = "reglages"; }
  if (page === "claude") { etat.ongletReglages = etat.ongletDemande = "claude"; history.replaceState(null, "", "#reglages"); page = "reglages"; }
  // joining a project: the second tab of the new project page
  if (page === "rejoindre") { etat.npRejoindre = true; history.replaceState(null, "", "#nouveau"); page = "nouveau"; } else if (page === "nouveau" && etat.page !== "nouveau") etat.npRejoindre = false;
  // the settings always open on Options (or on the tab asked for, the guided tour)
  if (page === "reglages" && etat.page !== "reglages") { etat.ongletReglages = etat.ongletDemande || "options"; etat.ongletDemande = null; }
  if (page.startsWith("missions/")) { etat.missionId = decodeURIComponent(page.slice(9)); page = "mission"; } // one mission, its id in the hash
  if (page.startsWith("serveur/")) { srv.id = decodeURIComponent(page.slice(8)); page = "serveur"; } // one server's sheet, its id in the hash
  const termAvant = etat.page === "terminal" ? term.id : null;
  if (page.startsWith("terminal/")) { term.id = decodeURIComponent(page.slice(9)); page = "terminal"; if (term.id !== termAvant) ia.autorisation = ""; } // a server's terminal; its mode read again (M244k2)
  if (termAvant !== null && (page !== "terminal" || term.id !== termAvant)) quitterTerminal();
  if (!pages[page]) { page = "accueil"; history.replaceState(null, "", "#accueil"); } // an unknown hash: Home
  const pageAvant = etat.page;
  etat.page = page;
  // T-M218-1: a tour stays on its own pages; another page opened from the menu ends it
  if (etat.visite >= 0 && (etapesVisite()[etat.visite] || {}).page !== page) finirVisite();
  // the page remembered for its module's entry
  const m = moduleDePage(page);
  if (m && m.id !== "hub" && etat.pagesModules[m.id] !== "#" + page) {
    etat.pagesModules[m.id] = "#" + page;
    try { localStorage.setItem("athanor.pagesModules", JSON.stringify(etat.pagesModules)); } catch (e) { /* this device only */ }
    const e = document.querySelector(`#nav-tiroir nav a[data-module="${CSS.escape(m.id)}"]`); if (e) e.dataset.href = "#" + page;
  }
  marquerMenu();
  if (etat.vue) rendreBandeau(etat.vue); // the All projects page has its own header
  rendrePage();
  if (page !== pageAvant && !ancre) $("#page").scrollTop = 0; // another page opens at its top
}
window.addEventListener("hashchange", naviguer);
// montrerAncre: once the page has it (some blocks come a moment later), the block scrolled to and lit up
function montrerAncre(id, essais = 40) {
  const x = document.getElementById(id);
  if (!x) { if (essais > 0) setTimeout(() => montrerAncre(id, essais - 1), 150); return; }
  const repli = x.querySelector(":scope > details"); // a folded block (Overview › Other computers): opened
  if (repli && !repli.open) repli.open = true;
  const parent = x.closest("details:not([open])"); if (parent) parent.open = true; // a block folded under More options: shown
  x.scrollIntoView({ behavior: "smooth", block: "center" });
  if (x.matches("input, textarea")) x.focus({ preventScroll: true }); // a field the link points at: ready to type in
  x.classList.remove("surligne"); void x.offsetWidth; x.classList.add("surligne");
  setTimeout(() => x.classList.remove("surligne"), 2600);
}

// ----------------------------------------------------------------------------- pages
const pages = {};

// --- first launch: a four-step wizard (language, a shortcut, appearance, what comes next) in an overlay
const ETAPES_ASSISTANT = 4;
function rendreAssistant() {
  const el = $("#assistant"); const n = etat.assistant;
  el.hidden = n < 0; if (n < 0) return;
  const barre = Array.from({ length: ETAPES_ASSISTANT }, (_, i) => `<i class="${i <= n ? "faite" : ""}"></i>`).join("");
  let corps = "", titre = "";
  if (n === 0) { titre = t("Welcome"); corps = `<p class="muet">${t("Athanor builds whole projects with Claude Code while you do something else. First, pick your language.")}</p>${rendreLangues()}`; }
  if (n === 1) { // the shortcut to the installed Athanor, offered at once (skipping it: Continue)
    const r = raccourciConnu();
    titre = t("A shortcut to Athanor");
    corps = `<p class="muet">${t("Athanor is installed in its own folder and updates itself there. A shortcut opens it directly: choose where to put it, or skip this step (Settings → Options → Shortcut, later).")}</p>
      <div class="assistant-raccourci">${r ? blocRaccourci(r, false, "", "rc-dossier-assistant") : attenteRaccourci()}</div>`;
  }
  if (n === 2) { titre = t("Make it yours"); corps = `<p class="muet">${t("Pick a palette and an accent color. You can change them any time in Options.")}</p>${rendreApparence()}
    <label class="champ mt-3" for="assistant-nom-app"><span>${t("Name of the app")}</span></label>
    <input type="text" id="assistant-nom-app" maxlength="30" value="${h(etat.nomAppSaisi ?? ((etat.vue || {}).nom_app || ""))}" placeholder="Athanor Hub">
    <p class="muet petit mt-1">${t("The name a phone shows under the app's icon (Add to Home screen): set it before adding the app. The icon takes the palette and the accent above, so two Athanors on one phone are told apart at a glance.")}</p>
    <p class="attention petit">${t("Visible to anyone who has Athanor's address, even without a paired device: put nothing sensitive in it.")}</p>`; }
  if (n === 3) { titre = t("What comes next"); corps = `<p class="muet">${t("Five steps, all from this window. Then you can let it run for days, on several projects at once.")}</p>
    <div class="recap">${[t("Install the tooling"), t("Check and connect"), t("Add a project"), t("Say what you want"), t("Start")].map((x, i) => `<div><b>${i + 1}</b><span>${x}</span></div>`).join("")}</div>
    <p class="muet petit">${t("The overview page keeps these steps until the first project runs.")}</p>`; }
  el.innerHTML = `<div class="assistant-carte">
    <div class="assistant-tete"><svg width="30" height="30" viewBox="0 0 28 28" aria-hidden="true"><circle cx="14" cy="14" r="12" fill="none" stroke="currentColor" stroke-width="2"/><path d="M9 14l3.5 3.5L19 11" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg><h1>${titre}</h1></div>
    <div class="assistant-etapes">${barre}</div>
    <div>${corps}</div>
    <div class="assistant-pied">${n > 0 ? `<button class="btn" data-assistant="retour">${t("Back")}</button>` : ""}<span class="espace"></span><span class="muet petit">${t("Step {0} of {1}", [n + 1, ETAPES_ASSISTANT])}</span>
      <button class="btn btn-primaire" data-assistant="${n === ETAPES_ASSISTANT - 1 ? "fin" : "suite"}">${n === ETAPES_ASSISTANT - 1 ? t("Let's go") : t("Continue")}</button></div>
  </div>`;
}
function rendreLangues() { return `<div class="langues">${LANGUES.map((l) => `<button class="btn" aria-pressed="${etat.langue === l.code}" data-langue="${l.code}">${l.nom}</button>`).join("")}</div>`; }
function rendreApparence() {
  return `<div class="palettes">${THEMES.map((th) => `<button class="palette ${(etat.theme || "ardoise") === th.code ? "actif" : ""}" data-theme="${th.code}" style="--ap-bg:${th.ap[0]};--ap-panel:${th.ap[1]};--ap-line:${th.ap[2]};--ap-ink:${th.ap[3]};--ap-muted:${th.ap[4]}"><span class="apercu"><i class="ap-nav"></i><span class="ap-page"><i></i><i></i></span></span><span class="nom">${t(th.nom)}</span></button>`).join("")}</div>
  <div class="accents mt-3">${ACCENTS.map((a) => `<button class="accent ${(etat.accent || "sarcelle") === a.code ? "actif" : ""}" data-accent="${a.code}" style="--c:${a.c}" title="${t(a.nom)}" aria-label="${t(a.nom)}"></button>`).join("")}</div>`;
}
// the app's name on the phones (pwa.go), saved when its field is left: a palette's click or Continue blurs it first
$("#assistant").addEventListener("change", (ev) => {
  if (ev.target.id !== "assistant-nom-app") return;
  const nom = ev.target.value.trim();
  etat.nomAppSaisi = nom; // kept by the re-render that follows (a refresh may bring the state of before the save)
  action(api("preferences", "POST", { nom_app: nom }));
});
$("#assistant").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button"); if (!b || b.dataset.raccourci || b.dataset.parcourir) return; // the document's handlers
  if (b.dataset.langue) { await changerLangue(b.dataset.langue); return rendreAssistant(); }
  if (b.dataset.theme) { await changerApparence(b.dataset.theme, etat.accent); return rendreAssistant(); }
  if (b.dataset.accent) { await changerApparence(etat.theme, b.dataset.accent); return rendreAssistant(); }
  if (b.dataset.assistant === "retour") { etat.assistant--; return rendreAssistant(); }
  if (b.dataset.assistant === "suite") {
    if (etat.assistant === 1 && !((etat.raccourci || {}).raccourcis || []).length) etat.raccourciPlusTard = true; // skipped: not offered again this time
    etat.assistant++; return rendreAssistant();
  }
  if (b.dataset.assistant === "fin") { // then the Home, with its tour (proposerTutoriel): never a third help on top
    await action(api("preferences", "POST", { bienvenue_vue: true })); etat.assistant = -1; if (etat.vue) etat.vue.bienvenue = false; rendreAssistant();
    if (location.hash !== "#accueil") location.hash = "#accueil"; else await rendrePage();
  }
});

// --- the tours: each module declares its own (Module.Tutoriel in /api/hub), shown once at the first visit of
// one of its pages (its "seen" state: config tours, /api/preferences), replayed from the Guide (the "?").
// A bubble over the place explained; the veil dims without blocking anything; Skip or Escape at any time.
function lancerTutoriel(m) {
  const premiere = ((m.pages || [])[0] || {}).hash || "#accueil";
  etat.etapesVisite = (m.tutoriel || []).map((e) => ({ page: (e.page || premiere).slice(1), cibles: e.cible ? [e.cible] : [], titre: e.titre, texte: e.texte }));
  demarrerVisite();
}
// after each render: the tour of the page's module, if never shown here and nothing else is open
function proposerTutoriel() {
  // a project's Access panel is explained by the vault's tour (keys, scopes, grants, badge)
  const v = etat.vue, pg = ((moduleDePage(etat.page) || {}).pages || []).find((p) => p.hash === "#" + etat.page); // a page may borrow another module's tour
  const m = pg && pg.tour ? (etat.hubModules || []).find((x) => x.id === pg.tour) : moduleDePage(etat.page);
  if (!v || v.verrouille || v.bienvenue || etat.assistant >= 0 || etat.visite >= 0 || !m || !(m.tutoriel || []).length) return;
  etat.toursVus ||= new Set(); // a paired device may not write the preference: shown once per session there
  const vu = (id) => (v.tours || {})[id] || etat.toursVus.has(id);
  // M200: the Home's tour seen before the conversation existed: the conversation's own steps, once
  if (m.id === "hub" && etat.page === "accueil" && vu("hub") && !vu(TOUR_CHAT)) {
    etat.toursVus.add(TOUR_CHAT); (v.tours ||= {})[TOUR_CHAT] = true;
    api("preferences", "POST", { tours: { [TOUR_CHAT]: true } }).catch(() => {});
    return lancerTourChat();
  }
  if (vu(m.id)) return;
  // a module in use (Dev: a milestone done; the vault: a key stored; the Home: an earlier version's user, with a
  // tour seen or a milestone done)
  const ancien = Object.keys(v.tours || {}).length > 0 || (v.projets || []).some((p) => p.faits > 0);
  const connu = !(m.id in (v.tours || {})) && (m.id === "dev" ? (v.projets || []).some((p) => p.faits > 0) : m.id === "hub" ? ancien : (m.resume || {}).etat === "ok");
  const ids = m.id === "hub" ? [m.id, TOUR_CHAT] : [m.id]; // the Home's tour holds the conversation's steps
  ids.forEach((id) => { etat.toursVus.add(id); (v.tours ||= {})[id] = true; });
  api("preferences", "POST", { tours: Object.fromEntries(ids.map((id) => [id, true])) }).catch(() => {});
  // someone who already uses the module (never this tour, never reset): a reminder, not the tour
  if (connu) return toast(t("New: the tutorial is in the Guide."));
  lancerTutoriel(m);
}
const TOUR_CHAT = "hub-chat";
// the home conversation's tour: the steps of the Home's tour that point into the conversation (hub_modules.go)
function lancerTourChat() {
  const m = (etat.hubModules || []).find((x) => x.id === "hub"); if (!m) return;
  lancerTutoriel({ ...m, tutoriel: (m.tutoriel || []).filter((e) => /^#(accueil-form|hub-)/.test(e.cible || "")) });
}
function etapesVisite() { return etat.etapesVisite || []; }
function demarrerVisite() { const a = document.activeElement; etat.focusVisite = a && a !== document.body ? cleFocus(a) : ""; etat.pageVisite = location.hash; etat.visite = 0; montrerVisite(); }
// Skip, Escape or Finish: back to the page the tour started from (a project's Access borrows the vault's tour, which opens the Vault)
function quitterVisite() { const p = etat.pageVisite; finirVisite(); if (p && location.hash !== p) location.hash = p; }
function finirVisite() {
  // the focus goes back to what had it before the tour, else to the “?”, never to the top of the page
  const perdu = $("#visite").contains(document.activeElement) || document.activeElement === document.body;
  etat.visite = -1; $("#visite").hidden = true; $("#visite-voile").hidden = true; etat.visiteCible = null;
  document.querySelectorAll(".visite-cible").forEach((x) => x.classList.remove("visite-cible"));
  const retour = perdu && ((etat.focusVisite && document.querySelector(etat.focusVisite)) || document.querySelector(".btn-guide"));
  if (retour) retour.focus({ preventScroll: true });
}
// the veil: everything dimmed but the place explained (a hole the size of the target, or none at all)
function cibleVisite() {
  // the page may have been rebuilt since (the header is, every refresh): the same place, found again
  if (etat.visiteCible && etat.visiteCible.isConnected) return etat.visiteCible;
  for (const c of etat.visiteSelecteurs || []) { const x = document.querySelector(c); if (x && x.offsetParent !== null) { etat.visiteCible = x; x.classList.add("visite-cible"); return x; } }
  return null;
}
function placerVoile() {
  const voile = $("#visite-voile"), c = cibleVisite();
  if (etat.visite < 0) { voile.hidden = true; return; }
  voile.hidden = false;
  if (!c || !c.isConnected || c.offsetParent === null) { voile.classList.add("sans-cible"); Object.assign(voile.style, { top: "50%", left: "50%", width: "0px", height: "0px" }); return; }
  voile.classList.remove("sans-cible");
  const z = c.getBoundingClientRect(), m = 6;
  Object.assign(voile.style, { top: z.top - m + "px", left: z.left - m + "px", width: z.width + 2 * m + "px", height: z.height + 2 * m + "px" });
}
window.addEventListener("resize", () => { if (etat.visite >= 0) { placerVoile(); placerBulle(); } });
document.addEventListener("scroll", () => { if (etat.visite >= 0) { placerVoile(); placerBulle(); } }, true);
function placerBulle() {
  const bulle = $("#visite"), cible = cibleVisite();
  if (cible && cible.isConnected && cible.offsetParent !== null) {
    const z = cible.getBoundingClientRect(), l = bulle.offsetWidth, hb = bulle.offsetHeight;
    let haut = z.bottom + 14; if (haut + hb > window.innerHeight - 8) haut = Math.max(8, z.top - hb - 14);
    bulle.style.top = haut + "px";
    bulle.style.left = Math.max(8, Math.min(z.left, window.innerWidth - l - 8)) + "px";
  } else if ((etat.visiteSelecteurs || []).length) { // its target gone (a form opened over it): aside, bottom right, never over the form
    bulle.style.top = Math.max(8, window.innerHeight - bulle.offsetHeight - 16) + "px"; bulle.style.left = Math.max(8, window.innerWidth - bulle.offsetWidth - 16) + "px";
  } else { bulle.style.top = Math.max(8, (window.innerHeight - bulle.offsetHeight) / 2) + "px"; bulle.style.left = Math.max(8, (window.innerWidth - bulle.offsetWidth) / 2) + "px"; }
}
async function montrerVisite() {
  const etapes = etapesVisite(), n = etat.visite;
  if (n < 0 || n >= etapes.length) return quitterVisite();
  const e = etapes[n];
  if (location.hash !== "#" + e.page) location.hash = "#" + e.page; else await rendrePage();
  let cible = null;
  for (let i = 0; i < 40 && !cible; i++) { // the page renders asynchronously; once rendered without the target, the bubble is centred
    await new Promise((r) => setTimeout(r, 100));
    for (const c of e.cibles) {
      const x = document.querySelector(c), repli = x && x.closest("details:not([open])"); if (repli) repli.open = true; // a target folded under More options: shown
      if (x && x.offsetParent !== null) { cible = x; break; }
    }
    if (!cible && i > 0 && etat.pageRendue === e.page) break;
  }
  if (n !== etat.visite) return;
  document.querySelectorAll(".visite-cible").forEach((x) => x.classList.remove("visite-cible"));
  const bulle = $("#visite");
  bulle.innerHTML = `<div class="visite-titre" id="visite-titre"></div><p></p>
    <div class="visite-pied"><span class="muet petit">${t("Step {0} of {1}", [n + 1, etapes.length])}</span><span class="espace"></span>
      <button class="btn btn-petit" data-visite="passer">${t("Skip the tutorial")}</button>
      ${n > 0 ? `<button class="btn btn-petit" data-visite="retour">${t("Back")}</button>` : ""}
      <button class="btn btn-petit btn-primaire" data-visite="suite">${n === etapes.length - 1 ? t("Finish") : t("Next")}</button></div>`;
  bulle.querySelector(".visite-titre").textContent = t(e.titre); bulle.querySelector("p").textContent = t(e.texte); // module texts: never HTML
  bulle.hidden = false;
  etat.visiteCible = cible; etat.visiteSelecteurs = e.cibles;
  if (cible) {
    cible.classList.add("visite-cible");
    cible.scrollIntoView({ block: "center", behavior: "smooth" });
    await new Promise((r) => setTimeout(r, 350));
  }
  placerVoile();
  placerBulle();
  bulle.querySelector('[data-visite="suite"]').focus();
}
$("#visite").addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-visite]"); if (!b) return;
  if (b.dataset.visite === "passer") return quitterVisite();
  etat.visite += b.dataset.visite === "retour" ? -1 : 1;
  montrerVisite();
});
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape" && etat.visite >= 0 && !$("#visite").hidden) quitterVisite(); });

// --- working mode of the project: the parallel, eco and fast modes (independent switches), the framing time
// box and the work time limit. The same block serves Manage and New project (there on etat.npMode, sent once
// the project exists).
async function rendreMode() {
  const m = await api("mode").catch(() => null);
  return m ? blocMode(m) : "";
}
// the "i" of a mode: what it does (the line beside its switch stays short)
const NOMS_MODES = { GENRE: "Development or automation", PARALLEL: "Parallel mode", ECO: "Eco mode", FAST: "Fast mode" };
const DETAILS_MODES = {
  GENRE: ["Development (the usual): Claude builds a game, a site, an application or a tool, or changes one, milestone by milestone, and fixes what it finds on the way or at the end.", "Automation: Claude carries out tasks on what already exists (use a site as its customers and its team would, test it, analyse, fill in or move data, run a routine…) and writes everything that is wrong in a report. It fixes nothing: no code, no configuration, no data changed to repair, unless your request asks for that change.", "The report is what you get: the one your request names, or REPORT.md at the root of the project, completed after every task. Each task ends with a commit of the report.", "With the fast mode: the final verification fixes nothing either, it completes the report. The eco and parallel modes work as usual.", "To put everything back as it was at the end (test accounts, orders, data), say so in your request: Claude saves what it will change before the first task and restores it at the end. Applies from the next cycle."],
  PARALLEL: ["The lead writes a fine-grained plan with dependencies. Workers build independent milestones at the same time, each in its own git working copy; the pilot merges each one as soon as it finishes and starts the next.", "Much faster on a project that splits well; it uses more quota (one session per worker). It starts with 2 workers and adds one each time a worker delivers, up to the maximum you choose.", "With the eco mode, every worker reads and prints less. With the fast mode, only quick checks follow the merges. Applies from the next cycle."],
  ECO: ["Every lever but the model and the effort is set for the quota: the lead does the work itself instead of handing it to sub-agents (they use most of the quota), at most 4 images per cycle, shorter command outputs.", "The critic and the tester run once, at the delivery. Slower to polish, much lighter on the quota.", "With the parallel mode, the workers follow the same rules. Applies from the next cycle."],
  FAST: ["Speed first: at each milestone, Claude runs only the quick check on what it just built, then moves on. No full check, no tester and no critic on the way.", "While the project is being built, it may be buggy, unpolished or badly finished: the defects seen on the way are noted, and fixed at once only when they block what comes next.", "At the end of the project, everything is verified again and fixed: the full check, the tester and the critic on the whole project, then every defect found, until nothing is left. The delivery is as finished as without this mode.", "The last milestone is therefore longer: it carries the verification of the whole project. The pilot refuses a delivery made without it.", "With automation (Development or automation, above), nothing is fixed: the final verification completes the report.", "Switched off on the way: what was built in the fast mode is verified as a whole first. Applies from the next cycle."],
};
const boutonMode = (cle) => `<button type="button" class="chat-info" data-detail-mode="${cle}" title="${h(t("What this mode does"))}" aria-label="${h(t("What this mode does"))}">i</button>`;
function detailMode(cle) {
  return choisir((DETAILS_MODES[cle] || []).map((l) => "• " + t(l)).join("\n"), [{ id: "ok", texte: t("OK"), primaire: true }], { titre: t(NOMS_MODES[cle] || cle) });
}
// carte (M258): the mission card's version, the three modes with one fixed line each, no framing nor time limit
function blocMode(m, carte) {
  etat.modeMax = m.parallele_max;
  const auto = !!m.automatisation;
  const ligne = (id, cle, actif, court) => `<div class="ligne m0 mode-suite">
    <label class="interrupteur m0"><input type="checkbox" id="${id}" ${actif ? "checked" : ""}><span><b>${t(NOMS_MODES[cle])}</b></span></label>${boutonMode(cle)}
    <span class="muet petit">${court}</span>`;
  return `<div class="bloc mode-ligne"><div class="mode-grille">
    <h2 class="m0">${t("Working mode")}</h2>
    <div class="ligne m0 mode-suite">
    <span class="petit"><b>${t(NOMS_MODES.GENRE)}</b>${boutonMode("GENRE")}</span>
    <span class="muet petit">${auto ? t("tasks on what exists and a report of everything wrong; nothing is fixed") : t("Claude builds or changes the project and fixes what it finds")}</span>
    <span class="espace"></span><div class="choix m0">${[["dev", "Development"], ["auto", "Automation"]].map(([g, l]) => `<button type="button" data-type-projet="${g}" class="${(g === "auto") === auto ? "actif" : ""}" aria-pressed="${(g === "auto") === auto}">${t(l)}</button>`).join("")}</div>
    </div>
    ${ligne("md-parallele", "PARALLEL", m.parallele, m.parallele || carte ? t("several workers at once: faster, uses more quota") : t("one milestone at a time; parallel: several workers at once, faster, more quota"))}
    ${m.parallele ? `<span class="espace"></span><span class="petit" title="${h(t("Starts with 2, adds one each time a worker delivers, and starts no more once the quota is met. Applies from the next cycle."))}">${t("Workers at most")}</span><div class="choix m0">${[2, 3, 4, 6, 8, 10].map((n) => `<button type="button" data-max="${n}" class="${m.parallele_max === n ? "actif" : ""}">${n}</button>`).join("")}</div>` : ""}
    </div>
    ${ligne("md-eco", "ECO", m.eco, m.eco && !carte ? t("the quota first: the lead works alone, one review at delivery, few images, short outputs") : t("spends as little quota as possible"))}
    </div>
    ${m.eco && !carte ? `<p class="muet petit m0 mode-suite">${t("To save even more: a smaller model for the lead (Sonnet) and a lower thinking effort (medium or low), in Settings.")}</p>` : ""}
    ${ligne("md-rapide", "FAST", m.rapide, auto ? t("as fast as possible; the report is completed at the end, nothing is fixed") : m.rapide && !carte ? t("speed first: quick checks at each milestone, everything verified and fixed at the end") : t("builds as fast as possible; everything is verified and fixed at the end"))}
    </div>
    ${m.rapide && !auto ? `<p class="attention petit m0 mode-suite">${t("Until the end, the project may be buggy or badly finished. The last milestone is longer: it verifies and fixes the whole project.")}</p>` : ""}
    ${carte ? "" : `<p class="muet petit m0 mode-suite">${t("The three modes add up: switch on the ones you want.")}</p>
    <div class="ligne m0 mode-suite">
    <span class="petit"><b>${t("Longest framing")}</b>${boutonDetail("FRAMING_MAX_MIN")}</span>
    <span class="muet petit">${t("the first cycle, which writes the plan")}</span>
    <span class="espace"></span><div class="choix m0">${[0, 25, 45, 60, 90].map((n) => `<button type="button" data-cadrage="${n}" class="${(m.cadrage_max || 0) === n ? "actif" : ""}">${n ? t("{0} min", [n]) : m.cadrage_global ? t("Like Settings ({0} min)", [m.cadrage_global]) : t("Like Settings (no limit)")}</button>`).join("")}</div>
    <input type="number" id="md-cadrage" class="cadrage-autre" min="10" max="240" inputmode="numeric" value="${m.cadrage_max && ![25, 45, 60, 90].includes(m.cadrage_max) ? m.cadrage_max : ""}" placeholder="${h(t("Other (min)"))}" aria-label="${h(t("Other (min)"))}" title="${h(t("Other (min)"))}">
    </div>
    <div class="ligne m0 mode-suite">
    <span class="petit"><b>${t("Work time limit")}</b>${boutonDetail("MAX_HOURS")}</span>
    <span class="muet petit">${t("only the time the pilot works counts")}</span>
    <span class="espace"></span><div class="choix m0">${[-1, 72, 168, 336, 720, 0].map((n) => `<button type="button" data-duree-max="${n}" class="${(m.duree_max ?? -1) === n ? "actif" : ""}">${n >= 0 ? libelleDuree(n) : m.duree_max_global ? t("Like Settings ({0} h)", [m.duree_max_global]) : t("Like Settings (unlimited)")}</button>`).join("")}</div>
    <input type="number" id="md-duree-max" class="cadrage-autre" min="1" max="87600" inputmode="numeric" value="${m.duree_max > 0 && ![72, 168, 336, 720].includes(m.duree_max) ? m.duree_max : ""}" placeholder="${h(t("Other (h)"))}" aria-label="${h(t("Other (h)"))}" title="${h(t("Other (h)"))}">
    </div>`}
    <div class="mode-suite modeles-projet">
    <span class="petit"><b>${t("Models")}</b> <span class="muet">${t("this project's own; Like Settings follows Settings › Claude. Applies from the next cycle.")}</span></span>
    <div class="modeles-grille">${CLES_MODELES_PROJET.map((cle) => choixModeleProjet(m, cle)).join("")}</div>
    </div>
  </div></div>`;
}
// the project's own models (modeles_projet.go): each one "Like Settings" (Settings' value shown in it) or a
// model; the names proposed are the ones of Settings › Claude (the aliases, then the models this PC used)
const CLES_MODELES_PROJET = ["MODEL", "FALLBACK_MODEL", "FRAMING_MODEL", "WORKER_MODEL", "SUBAGENT_MODEL", "CHEAP_MODEL"];
function nomModeleGlobal(m, cle) {
  const g = m.modeles_globaux || {};
  // a setting absent from Settings' file: the pilot's own default
  const v = cle in g ? g[cle] : { WORKER_MODEL: "sonnet", CHEAP_MODEL: "haiku" }[cle] || "";
  if (v.toLowerCase() === "auto") return t("chosen by the lead");
  if (v) return v;
  return t({ MODEL: "account default", FALLBACK_MODEL: "no fallback", CHEAP_MODEL: "same as the sub-agents" }[cle] || "same as the lead");
}
function choixModeleProjet(m, cle) {
  const propre = (m.modeles || {})[cle] || "";
  const valeurs = [...new Set([...(m.modeles_proposes || []), ...(cle === "SUBAGENT_MODEL" ? ["auto"] : []), ...(propre ? [propre] : [])])];
  return `<label class="modele-projet m0"><span class="petit muet">${t((REGLAGES[cle] || [])[1] || cle)}</span><select data-modele-projet="${cle}" class="${propre ? "actif" : ""}">
    <option value="">${h(t("Like Settings ({0})", [nomModeleGlobal(m, cle)]))}</option>${valeurs.map((v) => `<option value="${h(v)}" ${v === propre ? "selected" : ""}>${h(v === "auto" ? t("chosen by the lead") : v)}</option>`).join("")}</select></label>`;
}
// changerMode: the block as it is on the page, with one change. changement: { parallele, parallele_max, eco,
// rapide, cadrage_max (0: back to Settings), duree_max (0: unlimited, -1: back to Settings), modeles ({ key:
// model }, "": back to Settings) }; what is left
// out stays as it is. On New project nothing is sent yet: the choice waits in etat.npMode for the creation.
async function changerMode(changement, de) {
  const z = (de && de.closest(".mode-ligne")) || $("#page"), coche = (id) => z.querySelector("#md-" + id).checked;
  const corps = { parallele: coche("parallele"), parallele_max: maxModeActif(z), eco: coche("eco"), rapide: coche("rapide"), automatisation: !!z.querySelector(".mode-ligne button.actif[data-type-projet='auto']"), ...changement };
  if (z.closest("#nm-mode") && nm.f) { // the New mission form: kept with the form, sent at Launch
    nm.f.modes = { ...nm.f.modes, ...corps };
    z.closest("#nm-mode").innerHTML = blocMode({ cadrage_global: 25, duree_max_global: 0, ...etat.modeDefaut, parallele_max: 3, ...nm.f.modes }, true);
    return;
  }
  if (etat.page === "nouveau") {
    if (changement.modeles) corps.modeles = { ...(etat.npMode.modeles || {}), ...changement.modeles };
    Object.assign(etat.npMode, corps);
    const zone = $("#np-mode"); if (zone) zone.innerHTML = blocMode(etat.npMode);
    return;
  }
  const r = await action(api("mode", "POST", corps));
  if (r) rendrePage();
}
function maxModeActif(z = $("#page")) { const actif = z.querySelector(".mode-ligne .choix button.actif[data-max]"); return actif ? Number(actif.dataset.max) : etat.modeMax || 3; }

// --- chat with Claude about the project (api_chat.go): by default Claude reads and answers, a change becomes
// a note for the pilot; with "change the files" ticked, Claude changes them (Athanor commits them), after the
// pilot's cycle when it runs (it pauses, then starts again)
const chat = { modele: (() => { try { return localStorage.getItem("chatModele") ?? "sonnet"; } catch (e) { return "sonnet"; } })(), modif: false, piloteActif: false, signature: "", modeles: null, envoi: false,
  // Internet: Claude may search and read the web, only when the message needs it (remembered on this device)
  internet: (() => { try { return localStorage.getItem("chatInternet") === "1"; } catch (e) { return false; } })() };

// M227b: emojis and pictograms out of the assistant's text, on display only (the conversation keeps them), never in
// inline code; a space is kept only between two words. ©, ® and ™ stay.
const RE_EMOJI = /([ \t]?)(?:(?![©®™])\p{Extended_Pictographic}|[\u{1F1E6}-\u{1F1FF}\u{1F3FB}-\u{1F3FF}\uFE0F\u200D\u20E3])+([ \t]?)/gu;
const sansEmoji = (s) => s.split(/(`[^`\n]+`)/).map((x, i) => i % 2 ? x : x.replace(RE_EMOJI, (m, a, b, o, t) => a && b || b && o && !/\s/.test(t[o - 1]) ? " " : "")).join("");

// sobre: the assistant's text (sansEmoji outside code blocks); the user's text is shown as written
// M227c: a Markdown table (header, |---| line, rows) becomes a table in its own sideways-scrolling block
const tableauChat = (s) => s.replace(/(^|\n)(\|[^\n]*\|[ \t]*\n\|[ \t:|-]*-[ \t:|-]*\|[ \t]*(?:\n\|[^\n]*\|[ \t]*)*)\n?/g, (_, a, b) => {
  const l = b.split("\n").map((x) => x.trim().slice(1, -1).split("|").map((c) => c.trim()));
  return a + `<div class="chat-tableau"><table><thead><tr>${l[0].map((c) => `<th>${c}</th>`).join("")}</tr></thead><tbody>${l.slice(2).map((r) => `<tr>${r.map((c) => `<td>${c}</td>`).join("")}</tr>`).join("")}</tbody></table></div>`;
});
function mdChat(s, sobre) {
  return String(s || "").split(/```/).map((bloc, i) => {
    if (i % 2) return `<pre class="chat-code">${h(bloc.replace(/^[a-zA-Z0-9_+-]*\n/, ""))}</pre>`;
    return tableauChat(h(sobre ? sansEmoji(bloc) : bloc)).replace(/`([^`\n]+)`/g, "<code>$1</code>").replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>")
      .replace(/^(\s*)[-*] (.*)$/gm, "$1• $2").replace(/^#{1,4} (.*)$/gm, "<b>$1</b>")
      .replace(/(^|[^\w*])\*(\S(?:[^*\n]*\S)?)\*(?![\w*])/gm, "$1<i>$2</i>").replace(/\n/g, "<br>"); // M195: *italic*, never a*b*c
  }).join("");
}

function messageChat(m, i) {
  const quand = m.quand ? new Date(m.quand).toLocaleTimeString(document.documentElement.lang || "en", { hour: "2-digit", minute: "2-digit" }) : "";
  const pieces = (m.pieces || []).length ? `<div class="petit muet">${m.pieces.map((x) => h(x.split("/").pop())).join("<br>")}</div>` : "";
  if (m.role === "vous") return `<div class="chat-msg chat-vous"><div class="chat-bulle">${mdChat(m.texte)}${pieces}</div><div class="chat-meta">${h(quand)}${m.mode === "modif" ? " · " + (m.pause ? t("changes the files after the pilot's cycle") : t("may change the files")) : ""}${m.internet ? " · " + t("Internet") : ""}</div></div>`;
  const relance = m.pilote ? `<div class="chat-meta">${m.pilote === "relance" ? `<span class="ok">${ic("lecture")} ${t("The pilot started again.")}</span>` : `<span class="attention">${t("The pilot did not start again: {0}", [h(t(m.pilote))])}</span>`}</div>` : "";
  if (m.role === "erreur") return `<div class="chat-msg chat-claude"><div class="chat-bulle chat-erreur">${h(t(m.texte))}</div>${relance}</div>`;
  const note = (m.texte.match(/<note>([\s\S]*?)<\/note>/) || [])[1];
  const agent = (m.texte.match(/<agent>([\s\S]*?)<\/agent>/) || [])[1];
  const mcp = (m.texte.match(/<mcp>([\s\S]*?)<\/mcp>/) || [])[1];
  const pourServeurs = (m.texte.match(/<serveurs>([\s\S]*?)<\/serveurs>/) || [])[1];
  const texte = m.texte.replace(/<(note|agent|mcp|serveurs)>[\s\S]*?<\/\1>/g, "").trim();
  const actions = (m.outils || []).length ? `<details class="chat-actions"><summary>${t("{0} action(s)", [m.outils.length])}</summary>${m.outils.map((o) => `<div>${h(t(o))}</div>`).join("")}</details>` : "";
  return `<div class="chat-msg chat-claude"><div class="chat-bulle">${mdChat(texte, true)}
    ${note ? `<div class="chat-note"><div class="muet petit">${t("Note for the pilot")}</div><div>${mdChat(note.trim())}</div>
      <div class="ligne m0 mt-1">${m.note ? `<span class="ok petit">${ic("ok")} ${t("Sent to the pilot")}</span>` : `<button type="button" class="btn btn-petit btn-primaire" data-chat-note="${i}">${t("Send to the pilot")}</button>`}</div></div>` : ""}
    ${pourServeurs ? `<div class="chat-note"><div class="muet petit">${t("For the servers")}</div><div>${mdChat(pourServeurs.trim())}</div>
      <div class="ligne m0 mt-1">${m.serveurs ? `<span class="ok petit">${ic("ok")} ${t("Added to the plan for the servers")}</span>` : `<button type="button" class="btn btn-petit btn-primaire" data-chat-serveurs="${i}">${t("Add to the plan for the servers")}</button>`}</div></div>` : ""}
    ${agent !== undefined ? carteAgentChat(agent, m, i) : ""}
    ${mcp !== undefined ? carteMCPChat(mcp, m, i) : ""}
    ${actions}</div>
    <div class="chat-meta">${h(quand)}${m.modele ? " · " + h(m.modele) : ""}${m.cout ? " · " + Number(m.cout).toFixed(3) + " $" : ""}${m.commit ? ` · <span class="ok">${t("committed {0}", [h(m.commit)])}</span>` : ""}</div>${relance}</div>`;
}

// The MCP server Claude found or wrote (between <mcp> and </mcp>): a card the user still checks, then adds
// to the library, switched on in this project (api_chat.go: apiChatMCP).
function carteMCPChat(json, m, i) {
  let a;
  try { a = JSON.parse(json.trim().replace(/^```(json)?|```$/g, "")); } catch (e) { a = null; }
  if (!a || typeof a !== "object" || !a.config || typeof a.config !== "object") return `<div class="chat-note"><div class="muet petit">${t("Claude's proposal could not be read: ask it to write it again.")}</div><pre class="chat-code">${h(json.trim())}</pre></div>`;
  if (m.mcp) return `<div class="chat-note"><span class="ok petit">${ic("ok")} ${t("Added to the library and switched on: {0}", [h(m.mcp)])}</span> <a href="#extensions" class="petit">${t("Skills & MCP")}</a></div>`;
  const v = (x) => h(String(x || ""));
  const fichiers = a.fichiers && typeof a.fichiers === "object" ? Object.entries(a.fichiers) : [];
  return `<div class="chat-note chat-agent" data-chat-mcp-carte="${i}"><div class="muet petit">${fichiers.length ? t("MCP server written by Claude") : t("MCP server proposed")}</div>
    <input type="hidden" data-cm="source" value="${v(a.source)}">
    <label class="champ"><span>${t("Name")}</span><input type="text" data-cm="nom" value="${v(a.nom)}"></label>
    <label class="champ"><span>${t("What it lets the pilot do")}</span><input type="text" data-cm="description" value="${v(a.description)}"></label>
    <label class="champ"><span>${t("Configuration")}</span><textarea data-cm="config" rows="5" spellcheck="false">${h(JSON.stringify(a.config, null, 2))}</textarea></label>
    ${a.source ? `<div class="petit muet">${t("Source: {0}", [h(a.source)])}</div>` : ""}
    ${fichiers.map(([n, c]) => `<details class="chat-actions"><summary>${h(n)}</summary><pre class="chat-code">${h(String(c))}</pre></details>`).join("")}
    <label class="interrupteur"><input type="checkbox" data-cm="windows" ${a.windows ? "checked" : ""}><span>${t("Windows program: runs on Windows, outside the cage, with your rights")}</span></label>
    <div class="ligne m0 mt-1"><button type="button" class="btn btn-petit btn-primaire" data-chat-mcp="${i}">${t("Add to the library")}</button>
      <span class="petit muet">${t("Its keys, if it needs any, are filled in on the Skills & MCP page.")}</span></div></div>`;
}
async function ajouterMCPChat(b) {
  const carte = b.closest("[data-chat-mcp-carte]"); if (!carte) return;
  const champ = (n) => carte.querySelector(`[data-cm="${n}"]`);
  const windows = champ("windows").checked;
  if (windows && !(await confirmer(t("Confirm that this server may run outside the cage, with your rights."), { ok: t("Add to the library"), danger: true }))) return;
  b.disabled = true;
  const r = await action(api("chat/mcp", "POST", { index: Number(b.dataset.chatMcp), nom: champ("nom").value.trim(), description: champ("description").value, source: champ("source").value, config: champ("config").value, windows, confirme_windows: windows }));
  b.disabled = false;
  if (r) majChat(true);
}

// The sub-agent Claude proposes (between <agent> and </agent>): a card the user still edits, then adds to
// the team with one click (api_chat.go: apiChatAgent).
function carteAgentChat(json, m, i) {
  let a;
  try { a = JSON.parse(json.trim().replace(/^```(json)?|```$/g, "")); } catch (e) { a = null; }
  if (!a || typeof a !== "object") return `<div class="chat-note"><div class="muet petit">${t("Claude's proposal could not be read: ask it to write it again.")}</div><pre class="chat-code">${h(json.trim())}</pre></div>`;
  if (m.agent) return `<div class="chat-note"><span class="ok petit">${ic("ok")} ${t("Added to the team: {0}", [h(m.agent)])}</span> <a href="#equipe" class="petit">${t("Team")}</a></div>`;
  const v = (x) => h(String(x || ""));
  return `<div class="chat-note chat-agent" data-chat-agent-carte="${i}"><div class="muet petit">${a.ancien ? t("Changes to the sub-agent {0}", [v(a.ancien)]) : t("Sub-agent proposed")}</div>
    <input type="hidden" data-ca="ancien" value="${v(a.ancien)}">
    <div class="grille grille-2">
      <label class="champ"><span>${t("Name")}</span><input type="text" data-ca="nom" value="${v(a.nom)}"></label>
      <label class="champ"><span>${t("Model")}</span><select data-ca="modele">
        <option value="" ${!a.modele ? "selected" : ""}>${t("Like the other sub-agents")}</option>
        <option value="eco" ${a.modele === "eco" ? "selected" : ""}>${t("Cheap model (mechanical work)")}</option>
        <option value="fort" ${a.modele === "fort" ? "selected" : ""}>${t("Most capable model (hard reasoning)")}</option></select></label>
    </div>
    <label class="champ"><span>${t("When the lead should call it")}</span><input type="text" data-ca="description" value="${v(a.description)}"></label>
    <label class="champ"><span>${t("Its instructions")}</span><textarea data-ca="consignes" id="ca-consignes-${i}" rows="8">${v(a.consignes)}</textarea></label>
    ${barreAmeliorer("ca-consignes-" + i, "agent")}
    <label class="interrupteur"><input type="checkbox" data-ca="lecture_seule" ${a.lecture_seule ? "checked" : ""}><span>${t("Read only: it reads and reports, never writes a file")}</span></label>
    <div class="ligne m0 mt-1"><button type="button" class="btn btn-petit btn-primaire" data-chat-agent="${i}">${a.ancien ? t("Save the changes") : t("Add to the team")}</button></div></div>`;
}
async function ajouterAgentChat(b) {
  const carte = b.closest("[data-chat-agent-carte]"); if (!carte) return;
  const champ = (n) => carte.querySelector(`[data-ca="${n}"]`);
  const agent = { nom: champ("nom").value.trim().toLowerCase(), description: champ("description").value, consignes: champ("consignes").value, modele: champ("modele").value, lecture_seule: champ("lecture_seule").checked };
  b.disabled = true;
  const r = await action(api("chat/agent", "POST", { index: Number(b.dataset.chatAgent), ancien: champ("ancien").value.trim(), agent }));
  b.disabled = false;
  if (r) majChat(true);
}

// an empty project chat: the project (not Athanor's mark, which is the home assistant's), and ways to start
const EXEMPLES_CHAT = ["Where does the project stand?", "How is the project organised?", "Why did the last milestone fail?"];
function videChat() {
  const nom = ((etat.vue || {}).projet || {}).nom || "";
  return `<div class="chat-accueil-vide">
    <div class="chat-projet-icone" aria-hidden="true">${ic("projet")}</div>
    <h2 class="m0">${h(t("Chat about {0}", [nom]))}</h2>
    <p class="muet m0">${t("Ask anything about the project: how a part works, where something is, what the pilot did, why a milestone failed. A change you ask for becomes a note for the pilot; tick “Change the files” for Claude to make it itself. The i at the top shows everything the chat can do.")}</p>
    <div class="ligne m0 chat-vide-actions">${EXEMPLES_CHAT.map((x) => `<button type="button" class="btn btn-petit puce-sugg" data-exemple="${h(t(x))}">${h(t(x))}</button>`).join("")}</div>
  </div>`;
}
function filChat(d) {
  const msgs = d.messages || [];
  let html = msgs.length ? msgs.map(messageChat).join("") : d.en_cours ? "" : videChat();
  if (d.en_cours && (d.partiel || {}).mode === "attente") {
    html += `<div class="chat-msg chat-claude"><div class="chat-bulle chat-attente"><div class="muet petit"><span class="chat-points"><i></i><i></i><i></i></span> ${t("Waiting for the end of the pilot's cycle: Claude then changes the files, and the pilot starts again. Stop cancels it (the pilot goes on).")}</div></div></div>`;
  } else if (d.en_cours) {
    const p = d.partiel || {};
    const textes = p.textes || [], outils = p.outils || [];
    html += `<div class="chat-msg chat-claude"><div class="chat-bulle chat-attente">${textes.length ? mdChat(textes[textes.length - 1].replace(/<(note|agent|mcp)>[\s\S]*$/, ""), true) : ""}
      <div class="muet petit"><span class="chat-points"><i></i><i></i><i></i></span> ${outils.length ? h(t(outils[outils.length - 1])) : t("Claude is thinking…")}</div></div></div>`;
  }
  return html;
}

let minuterieChat;
async function majChat(force) {
  if (etat.page !== "chat") return;
  const d = await api("chat").catch(() => null); if (!d || etat.page !== "chat") return;
  // a turn under way is followed on its own, as the home's (majHubChat): the page's refresh loop may wait on slower calls
  clearTimeout(minuterieChat);
  if (d.en_cours) minuterieChat = setTimeout(() => majChat(false), 1500);
  const sig = JSON.stringify([d.messages.length, d.en_cours, d.partiel, d.pilote_actif, d.messages.map((m) => (m.agent || "") + (m.mcp || "")).join(","), (d.messages[d.messages.length - 1] || {}).note]);
  chat.piloteActif = !!d.pilote_actif;
  const fil = $("#chat-fil"); if (!fil) return; // the thread not in the page yet: the signature is stored only once it is drawn
  if (!force && sig === chat.signature) return;
  chat.signature = sig;
  const enBas = auBas(fil);
  fil.innerHTML = filChat(d);
  if (enBas || force) filAuBout(fil);
  majBoutonBas(fil);
  const b = $("#chat-envoyer"), s = $("#chat-stop"), m = $("#chat-mode"), nv = $("#chat-nouveau");
  if (b) b.hidden = d.en_cours;
  if (nv) nv.hidden = !d.messages.length;
  if (s) s.hidden = !d.en_cours;
  if (m) m.innerHTML = modeChat();
  defautCapacites("ct", d.messages.length);
}

// what Claude may do with the next message: the pilot's state, and the "change the files" switch (at the bottom)
function modeChat() { // and the web, when Internet is on
  return modeChatFichiers() + (chat.internet ? " " + t("Searches the web.") : "");
}
function modeChatFichiers() {
  const point = chat.piloteActif ? `<span class="attention">${ic("point")}</span>` : `<span class="ok">${ic("point")}</span>`;
  if (!chat.modif) return `${point} ${t("Claude reads and answers: a change you ask for becomes a note for the pilot, sent with one click.")}`;
  if (chat.piloteActif) return `${point} ${t("The pilot stops at the end of its current cycle, Claude changes the files, Athanor commits them, then the pilot starts again on its own with a note of the change.")}`;
  return `${point} ${t("The pilot is stopped: Claude can change the project's files (no commands), and Athanor commits them.")}`;
}

// the info button of the chat: what it can do
function aideChat() {
  return choisir([
    t("• Questions: how a part works, where something is, what the pilot did, why a milestone failed. Claude reads the project's files to answer."),
    t("• Notes for the pilot: by default Claude changes nothing. A change you ask for becomes a note with a “Send to the pilot” button; the pilot reads it at its next cycle."),
    t("• Change the files: switched on, Claude makes the change you ask for itself (no commands), and Athanor commits it. If the pilot runs, it pauses at the end of its cycle, then starts again."),
    t("• Files: attach or paste images, PDF, documents; Claude reads them, and a note sent to the pilot names them."),
    t("• Internet: Claude may search the web, only when a message needs it."),
    t("• Sub-agents: describe a specialist for the team; Claude shapes it with you, then a card adds it with one click."),
    t("• MCP servers: name a program or a service the pilot should drive; Claude finds a server (or writes one), then a card adds it to the library."),
  ].join("\n"), [{ id: "ok", texte: t("OK"), primaire: true }], { titre: t("What the chat can do"), large: true });
}

// M227c: a thread follows its bottom only when the reader is there; scrolled up, "Go to the latest message" brings them back
const auBas = (f) => f.scrollHeight - f.scrollTop - f.clientHeight < 80;
// never hidden while it holds the keyboard focus (the focus would fall to the page): it goes when the focus leaves it
function majBoutonBas(f) { const b = document.getElementById(f.id + "-bas"); if (b) b.hidden = (auBas(f) || !!f.querySelector(".carte-action-champs:not([hidden])")) && document.activeElement !== b; }
document.addEventListener("focusout", (ev) => { const f = ev.target.classList && ev.target.classList.contains("chat-bas") && document.getElementById(ev.target.id.slice(0, -4)); if (f) setTimeout(() => majBoutonBas(f)); });
const boutonBas = (id) => `<button type="button" class="btn btn-petit chat-bas" id="${id}-bas" hidden>${t("Go to the latest message")}</button>`;
document.addEventListener("scroll", (ev) => { if (ev.target.classList && ev.target.classList.contains("chat-fil")) majBoutonBas(ev.target); }, true);
document.addEventListener("click", (ev) => {
  const b = ev.target.closest(".chat-bas");
  if (b) { const f = document.getElementById(b.id.slice(0, -4)); if (f) { f.scrollTop = f.scrollHeight; b.hidden = true; } }
});
// tactile: a phone or a tablet (a finger, no mouse)
const tactile = () => matchMedia("(pointer: coarse)").matches;
// the chat fields grow with what is written through CSS field-sizing; without it, the same by hand (max-height in app.css)
document.addEventListener("input", (ev) => {
  const z = ev.target; if (!z.matches?.(".composeur textarea, textarea.composeur-champ") || CSS.supports("field-sizing", "content")) return;
  z.style.height = "auto"; z.style.height = z.scrollHeight + 2 + "px";
});
pages.chat = async () => {
  const [d, mod] = await Promise.all([api("chat"), chat.modeles ? Promise.resolve({ modeles: chat.modeles }) : api("modeles").catch(() => ({ modeles: [] }))]);
  chat.modeles = mod.modeles || [];
  chat.signature = ""; chat.piloteActif = !!d.pilote_actif;
  const modeles = ["", ...chat.modeles];
  if (!modeles.includes(chat.modele)) modeles.push(chat.modele);
  chat.choixModeles = modeles;
  setTimeout(() => majChat(true), 0);
  // the chat of one project (the Studio's), as a conversation like the home one but its own: it names the project
  // and the folder Claude reads; the home's assistant, one click away, is the one for Athanor as a whole
  const p = (etat.vue || {}).projet || {};
  return `<div class="bloc chat chat-projet${enPlein("ct") ? " plein" : ""}" data-pieces="ct">
    <div class="ligne m0 chat-tete"><div class="croit chat-titre"><h2 class="m0">${h(t("Chat about {0}", [p.nom || ""]))} <button type="button" class="chat-info" id="chat-info" title="${h(t("What the chat can do"))}" aria-label="${h(t("What the chat can do"))}">i</button></h2>
        ${p.dossier ? `<p class="muet petit m0 chat-dossier" title="${h(p.dossier)}">${ic("dossier")} ${h(t("Claude reads this project's folder: {0}", [p.dossier]))}</p>` : ""}</div>
      <a class="btn btn-petit" href="#accueil" title="${h(t("For Athanor as a whole: several projects, your servers, a new mission"))}">${t("General assistant")}</a>
      <button type="button" class="btn btn-petit" id="chat-nouveau" title="${h(t("New conversation"))}" aria-label="${h(t("New conversation"))}" hidden><span class="ic-tel">${ic("actualiser")}</span><span class="lib-ordi">${t("New conversation")}</span></button>
      ${boutonPlein("ct")}</div>
    <div class="chat-fil" id="chat-fil" role="log" aria-live="polite" aria-label="${h(t("Conversation"))}"></div>${boutonBas("chat-fil")}
    <div class="composeur">
      <textarea id="chat-texte" class="composeur-champ" rows="2" aria-label="${h(t("Your question or the change you want…"))}" aria-describedby="chat-mode" placeholder="${h(tactile() ? t("Your question or the change you want…") : t("Your question or the change you want… (Enter sends, Shift+Enter: new line)"))}"></textarea>
      <input type="file" multiple hidden id="ct-fichiers">
      <ul class="pieces-liste" id="ct-liste">${listePieces("ct")}</ul>
      <div class="composeur-barre" role="group" aria-label="${h(t("What the chat can do"))}">
        <button type="button" class="option-chat" data-choisir-pieces="ct" title="${h(t("or drop them here: images, PDF, text, documents, data (50 MB at most each)"))}">${ic("trombone")}<span>${t("Files")}</span></button>
        <label class="option-chat" title="${h(t("Claude may search and read the web for your messages, only when one needs it (look online, compare with what exists elsewhere, a current fact). A question about the project is answered from its files."))}"><input type="checkbox" id="chat-internet" ${chat.internet ? "checked" : ""}>${ic("globe")}<span>${t("Internet")}</span></label>
        <label class="option-chat" title="${h(t("Off: Claude changes nothing, a change becomes a note for the pilot. On: Claude changes the files you ask it to change, and Athanor commits them (a running pilot pauses at the end of its cycle)."))}"><input type="checkbox" id="chat-modif" ${chat.modif ? "checked" : ""}>${ic("crayon")}<span>${t("Change the files")}</span></label>
        <button type="button" class="option-chat option-modele" id="chat-modele" aria-haspopup="listbox" aria-expanded="false" title="${h(t("Model"))}" aria-label="${h(t("Model"))}">${ic("etoile")}<span>${h(chat.modele || t("account default"))}</span>${ic("bas")}</button>
        ${boutonCapacites("ct")}
        <span class="espace"></span>
        <button type="button" class="btn" id="chat-stop" hidden>${t("Stop")}</button>
        <button type="button" class="btn btn-primaire" id="chat-envoyer">${t("Send")} ${ic("droite")}</button>
      </div>
      <p class="petit muet m0 hub-capacites${capRepliee("ct") ? " repliee" : ""}" id="chat-mode">${modeChat()}</p>
    </div>
  </div>`;
};

async function action_quota(fenetre, seuil, quoi, connexion) {
  document.activeElement.blur();
  const r = await action(api("quota/arret", "POST", { fenetre, seuil, action: quoi, connexion: connexion || "" }));
  if (r) { await rafraichir(); rendrePage(); }
}

async function envoyerChat() {
  const zone = $("#chat-texte"); if (!zone || chat.envoi) return;
  const message = zone.value.trim(), fichiers = etat.pieces.ct || [];
  if (!message && !fichiers.length) return;
  const mode = chat.modif ? "modif" : "";
  if (mode && chat.piloteActif && !(await confirmer(t("The pilot is running. It stops at the end of its current cycle (you see it at the top), then Claude changes the files, Athanor commits them, and the pilot starts again on its own with a note of the change."), { ok: t("Change the files") }))) return;
  chat.envoi = true;
  // the files first (into the workshop), then the message that lists them; one that fails stops the sending
  const pieces = [];
  for (const f of fichiers) {
    try { pieces.push((await envoyerPiece(f, "chat", etat.projet)).chemin); } catch (e) { toast(t("{0} could not be attached: {1}", [f.name, e.message]), "erreur"); chat.envoi = false; return; }
  }
  const r = await action(api("chat", "POST", { message, modele: chat.modele, mode, internet: chat.internet, pieces }));
  chat.envoi = false;
  if (r) {
    zone.value = ""; zone.style.height = ""; etat.pieces.ct = [];
    const ul = $("#ct-liste"); if (ul) ul.innerHTML = "";
    replierCapacites("ct", true);
    await majChat(true);
  }
}

// --- the subscription's quota, as Claude Code last reported it (rate_limit_event of the newest cycle log)
function quandLisible(sec) {
  const d = new Date(sec * 1000), lang = document.documentElement.lang || "en";
  const heure = d.toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" });
  const jours = Math.round((new Date(d.toDateString()) - new Date(new Date().toDateString())) / 86400000);
  if (jours === 0) return heure;
  if (jours === 1) return t("tomorrow {0}", [heure]);
  return d.toLocaleDateString(lang, { weekday: "long" }) + " " + heure;
}
function dans(sec) {
  const m = Math.max(0, Math.round((sec * 1000 - Date.now()) / 60000));
  return m < 60 ? t("in {0} min", [m]) : m < 48 * 60 ? t("in {0} h {1}", [Math.floor(m / 60), String(m % 60).padStart(2, "0")]) : t("in {0} days", [Math.round(m / 1440)]);
}
function nomFenetre(n) {
  if (n === "five_hour") return t("Current session (5 h)");
  if (n === "seven_day") return t("This week, all models");
  const m = n.match(/^seven_day_(.+)$/);
  if (m) return t("This week, {0}", [m[1].replace(/_/g, " ").replace(/^./, (c) => c.toUpperCase())]);
  return n.replace(/_/g, " ");
}
// automatic stop of a window: the rule key ("modele" = every model's own week) and its two lists
const SEUILS_QUOTA = [10, 20, 25, 30, 40, 50, 60, 70, 75, 80, 85, 90, 95, 100];
const ACTIONS_QUOTA = () => [["apres", t("stop after the cycle")], ["maintenant", t("stop now")], ["pause", t("pause until the reset")], ["bascule", t("switch to the next connection")]];
function regleFenetre(n) { return n === "five_hour" || n === "seven_day" ? n : "modele"; }
// cx: the connection whose limits these are (Settings' own), "" for every connection's
function arretAuto(nom, regles, cx) {
  const cle = regleFenetre(nom), r = (regles || {})[cle] || { seuil: 0, action: "apres" };
  const seuils = [0, ...SEUILS_QUOTA], actions = ACTIONS_QUOTA();
  if (r.seuil && !seuils.includes(r.seuil)) seuils.push(r.seuil);
  return `<div class="quota-arret petit" data-quota-cx="${h(cx || "")}"><span class="muet">${t("Auto stop")}</span>
    <select data-quota-seuil="${cle}">${seuils.sort((a, b) => a - b).map((s) => `<option value="${s}" ${r.seuil === s ? "selected" : ""}>${s ? t("at {0} %", [s]) : t("off")}</option>`).join("")}</select>
    ${r.seuil ? `<select data-quota-action="${cle}">${actions.map(([v, l]) => `<option value="${v}" ${r.action === v ? "selected" : ""}>${h(l)}</option>`).join("")}</select>` : ""}</div>`;
}
// the smart quota's forecast (quota_intelligent.go): at the window's pace so far (its share used since it opened), when
// it would be full; nothing in its first 15 minutes (too soon to tell)
function prevision(f, maintenant) {
  const u = f.utilisation, debut = f.reinit - (f.nom === "five_hour" ? 5 * 3600 : 7 * 86400), ecoule = maintenant - debut;
  if (!u || u >= 1 || !f.reinit || f.reinit <= maintenant || ecoule < 15 * 60) return "";
  const plein = debut + ecoule / u;
  return plein < f.reinit ? t("At this pace: full around {0}", [quandLisible(plein)]) : t("At this pace: not full before it starts again");
}
// entete: what goes under the title (the smart quota's order)
function rendreQuota(q, regles, titre = t("Subscription quota"), cx = "", entete = "") {
  if (!q || !(q.fenetres || []).length) return ""; // shown once a cycle has run (M318)
  const maintenant = Date.now() / 1000, avecPrevision = (etat.vue || {}).prevision_quota;
  const lignes = q.fenetres.map((f) => {
    const passe = f.reinit && f.reinit < maintenant;
    const u = passe ? 0 : f.utilisation;
    const pct = u == null ? null : Math.round(u * 100);
    const classe = pct == null ? "" : pct >= 90 ? "plein" : pct >= 70 ? "haut" : "";
    const r = (regles || {})[regleFenetre(f.nom)];
    return `<div class="quota-ligne ${classe}">
      <div class="ligne m0"><b>${h(nomFenetre(f.nom))}</b><span class="espace"></span><span>${pct == null ? "—" : pct + " %"}</span></div>
      <div class="barre m0 quota-barre"><i style="width:${Math.min(100, pct || 0)}%"></i>${r ? `<b class="quota-seuil" style="left:${Math.min(100, r.seuil)}%" title="${h(t("Auto stop"))} ${r.seuil} %"></b>` : ""}</div>
      <div class="ligne m0 quota-pied"><span class="muet petit">${passe ? t("started again") : f.reinit ? t("Resets: {0} ({1})", [quandLisible(f.reinit), dans(f.reinit)]) : ""}</span><span class="espace"></span>${arretAuto(f.nom, regles, cx)}</div>
      ${avecPrevision && !passe && prevision(f, maintenant) ? `<div class="muet petit quota-prevision">${h(prevision(f, maintenant))}</div>` : ""}
    </div>`;
  }).join("");
  const age = Math.round(maintenant - (q.lu || maintenant));
  const vieux = age > 15 * 60;
  return `<div class="bloc quota-bloc"><h2>${h(titre)}</h2>${entete}${lignes}
    <div class="muet petit mt-1">${q.statut === "rejected" ? `<span class="attention">${t("Limit reached: the pilot waits for it to start again.")}</span> ` : ""}${vieux ? t("As of the last cycle, {0} ago: it may have changed since.", [age < 7200 ? t("{0} min", [Math.round(age / 60)]) : t("{0} h", [Math.round(age / 3600)])]) : t("As Claude Code reported it a moment ago.")}</div></div>`;
}

// several subscriptions (Settings › Claude › Connections): each one's own quota, the one in use first said so
// with the smart quota on (c.ordre), in its order: the first one says what it would lose at its week's reset
function rendreQuotasConnexions(l) {
  return [...l].sort((a, b) => (a.ordre || 99) - (b.ordre || 99)).map((c) => {
    const titre = [t("Subscription quota"), c.nom || t("Claude subscription (token)"), c.utilisee ? t("in use") : ""].filter(Boolean).join(" · ");
    return rendreQuota(c.quota, c.regles, titre, c.id, ligneOrdre(c)) || `<div class="bloc quota-bloc"><h2>${h(titre)}</h2>${ligneOrdre(c)}<p class="muet petit m0">${t("No quota reported yet: it shows once a cycle has run on this connection.")}</p></div>`;
  }).join("");
}
function ligneOrdre(c) {
  if (!c.ordre) return "";
  if (c.ordre > 1) return `<p class="petit m0 quota-ordre"><span class="badge">${t("in reserve")}</span></p>`;
  const f = ((c.quota || {}).fenetres || []).find((x) => x.nom === "seven_day"), m = Date.now() / 1000;
  const perdu = f && f.reinit > m && f.utilisation != null ? Math.max(0, 100 - Math.round(f.utilisation * 100)) : null;
  return `<p class="petit m0 quota-ordre"><span class="badge ok">${t("used first")}</span> ${perdu == null ? "" : h(t("Its week starts again {0}: {1} % left would be lost then.", [quandLisible(f.reinit), perdu]))}</p>`;
}

// rendreDepense: API mode (connexion_claude.go): what Claude cost since the count started, against the
// budget when one is set, in place of the subscription's quota
function rendreDepense(d) {
  const dol = (x) => (x || 0).toFixed(2) + " $";
  const depuis = d.depuis ? t("since {0}", [quandLisible(d.depuis)]) : t("since Athanor 2.49");
  const pied = [d.deja ? t("of which {0} before the count", [dol(d.deja)]) : "", depuis, t("{0} runs of Claude", [d.runs || 0])].filter(Boolean).map(h).join(" · ");
  // the bar: against the budget (the account's credit), else against the automatic stop
  const plafond = d.budget || d.arret || 0;
  let corps;
  if (plafond) {
    const pct = Math.min(100, Math.round((d.depense / plafond) * 100));
    const classe = d.atteint || d.arret_atteint || pct >= 90 ? "plein" : pct >= 70 ? "haut" : "";
    const marque = d.budget && d.arret ? `<b class="quota-seuil" style="left:${Math.min(100, (d.arret / d.budget) * 100)}%" title="${h(t("Auto stop"))} ${h(dol(d.arret))}"></b>` : "";
    corps = `<div class="quota-ligne ${classe}">
      <div class="ligne m0"><b>${h(d.budget ? t("{0} of {1}", [dol(d.depense), dol(d.budget)]) : dol(d.depense))}</b><span class="espace"></span><span>${pct} %</span></div>
      <div class="barre m0 quota-barre"><i style="width:${pct}%"></i>${marque}</div>
      <div class="ligne m0 quota-pied"><span class="muet petit">${d.budget ? h(t("{0} left", [dol(Math.max(0, d.budget - d.depense))])) + " · " : ""}${pied}</span></div></div>`;
  } else {
    corps = `<div class="quota-ligne"><div class="ligne m0"><b>${h(dol(d.depense))}</b><span class="espace"></span><span class="muet petit">${pied}</span></div></div>
      <p class="muet petit">${t("No budget: the pilot never stops for the spend. Set one in Settings › Claude › API budget (the credit left on the API account).")}</p>`;
  }
  const etat = d.arret_atteint ? `<p class="petit"><span class="attention">${t("Automatic stop reached: the pilot starts no other cycle. Raise it or switch it off (Auto stop), then Start.")}</span></p>`
    : d.atteint ? `<p class="petit"><span class="attention">${t("Budget spent: the pilot waits. Raise it in Settings, count again from now, or put another API key: it resumes at once.")}</span></p>` : "";
  const arret = `<div class="quota-arret petit"><span class="muet">${t("Auto stop")}</span>
    <input type="text" inputmode="decimal" id="depense-arret" value="${d.arret || ""}" placeholder="${h(t("off"))}" title="${h(t("The dollars spent at which the pilot stops, after the cycle that reaches them (the cost of a cycle is known at its end). Empty: no automatic stop."))}"> $
    <span class="muet">${t("after the cycle")}</span></div>`;
  return `<div class="bloc quota-bloc"><h2>${t("API spend")}</h2>${!d.cle ? `<p class="petit"><span class="attention">${t("API mode is chosen, but no API key is set: Settings › Claude.")}</span></p>` : ""}${corps}${etat}
    <div class="ligne m0 quota-pied"><span class="espace"></span>${arret}</div>
    <div class="ligne mt-1"><span class="muet petit croit">${t("Counted by Athanor from what Claude Code reports at the end of each run (list price): the API account's own balance is on console.anthropic.com.")}</span><button class="btn btn-petit" type="button" id="depense-zero" title="${h(t("Credit added, or a new count: the spend starts again from 0 now."))}">${t("Count again from now")}</button></div></div>`;
}

// --- progress: the milestones done over time, the projection to the last one (time and cost), the cost of
// each cycle. A cycle that ends with a new commit is a milestone done (one milestone per cycle); the curve
// is anchored on the true count of the plan.
const PAUSE_AV = 20 * 60000; // Progress: a gap between two cycles longer than this is a pause, not work
function rendreAvancement(stats, plan, faits, actif) {
  const total = plan.length;
  const lignes = stats.map((s) => ({ ...s, fin: new Date(s.horodatage).getTime() })).filter((s) => !isNaN(s.fin)).sort((a, b) => a.fin - b.fin);
  if (lignes.length < 2 || !total) return "";
  let precedent = "";
  lignes.forEach((s) => { s.jalon = s.etat === "ok" && s.commit && s.commit !== precedent; if (s.commit) precedent = s.commit; });
  let n = faits;
  for (let i = lignes.length - 1; i >= 0; i--) { lignes[i].faits = Math.max(0, n); if (lignes[i].jalon) n--; }
  const dernier = lignes[lignes.length - 1];
  // the working time only: a gap between two cycles longer than PAUSE_AV (Athanor closed, the pilot stopped
  // for days) is a pause: left out of the pace and drawn as a short break on the time axis (the dates under
  // it go on from the day work resumed), never a long line across it. s.tc: the cycle's end on that axis.
  const debutCycle = (s) => s.fin - (Number(s.minutes) || 0) * 60000;
  const actif0 = lignes.reduce((a, s, i) => a + (s.fin - (i ? Math.max(lignes[i - 1].fin, debutCycle(s)) : debutCycle(s))), 0);
  const blanc = Math.max(60000, Math.min(PAUSE_AV, actif0 * 0.03)); // the break's width on the axis
  const coupures = [];
  let decale = 0;
  lignes.forEach((s, i) => {
    const trou = i ? debutCycle(s) - lignes[i - 1].fin : 0;
    if (trou > PAUSE_AV) {
      const tcAvant = lignes[i - 1].tc;
      decale += trou - blanc;
      coupures.push({ tcAvant, tcApres: tcAvant + blanc, avant: lignes[i - 1].fin, apres: debutCycle(s), decale });
    }
    s.tc = s.fin - decale;
  });
  const debut = lignes[0].tc - (Number(lignes[0].minutes) || 0) * 60000;
  const reel = (tc) => { let o = 0; coupures.forEach((c) => { if (tc >= c.tcApres) o = c.decale; }); return tc + o; };
  // pace: over the last 8 milestones (their cycles' working time, the pauses left out), and their cost
  const jalons = lignes.filter((s) => s.jalon).slice(-8);
  let eta = null, coutReste = null, heuresReste = null, finTc = null;
  const reste = total - faits;
  // a stage still to plan (an "S3: Stage 3/5" line) becomes several milestones when it comes up: counted as many as the
  // stages planned so far gave on average (stage 1, the framing's, has no line)
  const etapes = plan.filter((j) => j.etape), aPlanifier = etapes.filter((j) => !j.fait).length;
  const parEtape = aPlanifier ? (plan.length - etapes.length) / (etapes.length - aPlanifier + 1) : 0;
  const resteEstime = reste + aPlanifier * parEtape;
  if (reste > 0 && jalons.length >= 2) {
    const i0 = lignes.indexOf(jalons[0]);
    const t0 = i0 > 0 ? lignes[i0 - 1].tc : jalons[0].tc - (Number(jalons[0].minutes) || 0) * 60000;
    const parJalon = (jalons[jalons.length - 1].tc - t0) / jalons.length;
    const cout = lignes.slice(i0).reduce((a, s) => a + (Number(s.cout_usd) || 0), 0) / jalons.length;
    eta = Math.max(Date.now(), dernier.fin) + parJalon * resteEstime; // from now: a pause since the last cycle is left out too
    finTc = dernier.tc + parJalon * resteEstime;
    heuresReste = (parJalon * resteEstime) / 3600000;
    coutReste = cout * resteEstime;
  }
  const largeur = ($("#page") || {}).clientWidth || 1000;
  const fin = finTc || dernier.tc, L = Math.round(Math.max(520, Math.min(1800, largeur - 110))), H = 210, g = 34, d = 40, hautB = 168, basB = 186;
  const x = (tm) => g + ((tm - debut) / Math.max(1, fin - debut)) * (L - g - d);
  const y = (k) => hautB - (k / total) * (hautB - 12);
  const maxCout = Math.max(...lignes.map((s) => Number(s.cout_usd) || 0), 0.01);
  const lang = document.documentElement.lang || "en";
  const plusieursJours = new Date(reel(debut)).toDateString() !== new Date(eta || dernier.fin).toDateString();
  const etiquette = (tm) => { const dt = new Date(tm); const hm = dt.toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" }); return plusieursJours ? dt.toLocaleDateString(lang, { weekday: "short" }) + " " + hm : hm; };
  const points = [[debut, 0], ...lignes.map((s) => [s.tc, s.faits])];
  const chemin = points.map(([tm, k], i) => `${i ? "L" : "M"}${x(tm).toFixed(1)},${y(k).toFixed(1)}`).join(" ");
  const aire = `${chemin} L${x(dernier.tc).toFixed(1)},${hautB} L${x(debut).toFixed(1)},${hautB} Z`;
  const barres = lignes.map((s) => { const hb = ((Number(s.cout_usd) || 0) / maxCout) * 46; return `<rect class="av-cout" x="${(x(s.tc) - 3).toFixed(1)}" y="${(hautB - hb).toFixed(1)}" width="6" height="${hb.toFixed(1)}" rx="1.5"><title>${h(t("Cycle {0}", [s.cycle]))} · ${h(etiquette(s.fin))} · ${Number(s.cout_usd).toFixed(2)} $ · ${Math.round(s.minutes)} min${s.jalon ? " · " + h(t("milestone done")) : ""}</title></rect>`; }).join("");
  const grilles = [0.25, 0.5, 0.75, 1].map((f) => `<line class="av-grille" x1="${g}" x2="${L - d}" y1="${y(total * f).toFixed(1)}" y2="${y(total * f).toFixed(1)}"/><text class="av-txt" x="${g - 6}" y="${(y(total * f) + 4).toFixed(1)}" text-anchor="end">${Math.round(total * f)}</text>`).join("");
  // the dates under the axis: the start, each restart after a pause, the end (with evenly spaced ones while
  // there is no pause); a pause is a dashed break, its dates in a bubble
  const reperes = [[debut, reel(debut), "start"]];
  if (coupures.length) coupures.forEach((c) => reperes.push([c.tcApres, c.apres, "middle"]));
  else [0.25, 0.5, 0.75].forEach((f) => { const tc = debut + f * (fin - debut); reperes.push([tc, reel(tc), "middle"]); });
  reperes.push([fin, finTc ? eta : dernier.fin, "end"]);
  let dernierX = -1e9;
  const gardes = reperes.filter(([tc], i) => { const px = x(tc); if (i === reperes.length - 1) return true; if (px - dernierX < 95 || x(fin) - px < 95) return false; dernierX = px; return true; });
  const ticks = gardes.map(([tc, tm, ancre]) => `<text class="av-txt" x="${x(tc).toFixed(1)}" y="${basB + 14}" text-anchor="${ancre}">${h(etiquette(tm))}</text>`).join("");
  const breaks = coupures.map((c) => { const cx = x((c.tcAvant + c.tcApres) / 2).toFixed(1); return `<g class="av-coupure"><line x1="${cx}" x2="${cx}" y1="8" y2="${hautB + 6}"/><line class="av-coupure-zone" x1="${cx}" x2="${cx}" y1="8" y2="${hautB + 6}"/><title>${h(t("Pause: {0} → {1}", [etiquette(c.avant), etiquette(c.apres)]))}</title></g>`; }).join("");
  const projection = eta ? `<line class="av-projection" x1="${x(dernier.tc).toFixed(1)}" y1="${y(faits).toFixed(1)}" x2="${x(finTc).toFixed(1)}" y2="${y(total).toFixed(1)}"/><circle class="av-but" cx="${x(finTc).toFixed(1)}" cy="${y(total).toFixed(1)}" r="4"><title>${h(t("Estimated end: {0}", [quandLisible(eta / 1000)]))}</title></circle>` : "";
  // each milestone point: what it delivered, and the cycles it took since the previous one (hover: a
  // bubble; click: the details under the chart, kept across the live refreshes by its commit)
  const infos = [];
  let depuis = 0;
  lignes.forEach((s, i) => {
    if (!s.jalon) return;
    const tranche = lignes.slice(depuis, i + 1); depuis = i + 1;
    const id = (s.titre || "").split(":")[0].trim();
    const prevu = id ? plan.find((j) => j.id === id || (j.titre || "").split(":")[0].trim() === id) : null;
    infos.push({ s, cle: s.commit + "·" + s.cycle, titre: s.titre || t("{0} / {1} milestones done", [s.faits, total]), detail: prevu && [prevu.detail, ...(prevu.notes || [])].filter(Boolean).join(" · "),
      cycles: tranche.map((r) => r.cycle), minutes: tranche.reduce((a, r) => a + (Number(r.minutes) || 0), 0),
      cout: tranche.reduce((a, r) => a + (Number(r.cout_usd) || 0), 0), quand: etiquette(s.fin) });
  });
  infos.forEach((p) => { p.cx = x(p.s.tc); p.cy = y(p.s.faits); });
  etat.avInfos = infos;
  const choisi = infos.find((p) => p.cle === etat.avChoix);
  const rang = infos.indexOf(choisi);
  // the chosen point drawn last: never hidden under its neighbours
  const pts = infos.map((p, i) => [p, i]).sort((a, b) => (a[0] === choisi) - (b[0] === choisi)).map(([p, i]) => `<circle class="av-point${p === choisi ? " actif" : ""}" data-av="${i}" cx="${p.cx.toFixed(1)}" cy="${p.cy.toFixed(1)}" r="${p === choisi ? 5 : 3.5}"/>`).join("");
  const duree = (m) => m >= 90 ? t("{0} h {1} min", [Math.floor(m / 60), Math.round(m % 60)]) : t("{0} min", [Math.round(m)]);
  const detail = choisi ? `<div class="av-detail"><div class="ligne m0"><b class="croit">${md(choisi.titre)}</b>
      <span class="muet petit">${rang + 1} / ${infos.length}</span>
      <button class="btn btn-petit" data-av-pas="-1" ${rang <= 0 ? "disabled" : ""} title="${h(t("Previous milestone (←)"))}">‹</button><button class="btn btn-petit" data-av-pas="1" ${rang >= infos.length - 1 ? "disabled" : ""} title="${h(t("Next milestone (→)"))}">›</button>
      <button class="btn btn-petit" data-av-fermer title="${h(t("Close"))}">${ic("croix")}</button></div>
      ${choisi.detail ? `<div class="muet petit mt-1">${md(choisi.detail)}</div>` : ""}
      <dl class="fiche mt-2"><dt>${t("Finished")}</dt><dd>${h(choisi.quand)} · ${h(t("{0} / {1} milestones done", [choisi.s.faits, total]))}</dd>
      <dt>${t("Cycles")}</dt><dd>${h(choisi.cycles.join(", "))}</dd>
      <dt>${t("Working time")}</dt><dd>${h(duree(choisi.minutes))}</dd>
      <dt>${t("Cost")}</dt><dd>${choisi.cout.toFixed(2)} $</dd>
      ${choisi.s.commit ? `<dt>${t("Commit")}</dt><dd><code>${h(choisi.s.commit)}</code></dd>` : ""}
      ${choisi.s.template ? `<dt>${t("Model")}</dt><dd>${h(choisi.s.template)}</dd>` : ""}</dl></div>`
    : infos.length ? `<p class="muet petit mt-1">${t("Click a point to see its milestone; then ‹ › (or the arrow keys) go from one milestone to the next.")}</p>` : "";
  const resume = reste <= 0 ? t("Every milestone of the plan is done.")
    : eta ? t("At this pace, the last milestone around {0}: about {1} h of work and ≈ {2} $ more at list price.", [quandLisible(eta / 1000), heuresReste.toLocaleString(lang, { maximumFractionDigits: heuresReste < 10 ? 1 : 0 }), Math.round(coutReste)])
      + (aPlanifier ? " " + t("Each stage still to plan counted as about {0} milestones, as the stages planned so far.", [Math.round(parEtape)]) : "")
    : t("The estimate appears after two milestones.");
  return `<div class="bloc"><div class="ligne m0"><h2 class="m0">${t("Progress")}</h2><span class="espace"></span><span class="muet petit">${tn(Math.max(0, reste), "1 milestone left", "{0} milestones left", [Math.max(0, reste)])}</span></div>
    <p class="av-resume">${h(resume)}</p>
    <svg class="avancement" viewBox="0 0 ${L} ${H}" role="img" aria-label="${h(resume)}">
      ${grilles}<path class="av-aire" d="${aire}"/>${breaks}${barres}<path class="av-ligne" d="${chemin}"/>${projection}${pts}
      <line class="av-axe" x1="${g}" x2="${L - d}" y1="${hautB}" y2="${hautB}"/>${ticks}
    </svg>
    <div class="av-legende muet petit"><span><i class="av-l-ligne"></i>${t("milestones done")}</span>${eta ? `<span><i class="av-l-proj"></i>${t("projection")}</span>` : ""}<span><i class="av-l-cout"></i>${t("cost of each cycle (max {0} $)", [maxCout.toFixed(2)])}</span></div>
    ${detail}
  </div>`;
}

// lignesGains: Ponytail's state, then the cycles run with and without Ponytail or the eco mode, side by
// side on this project (gains.go: a trend, the milestones differ)
function lignesGains(g) {
  if (!g) return "";
  const noms = { ponytail: "Ponytail", eco: t("Eco mode") };
  const lignes = (g.comparaisons || []).map((c) => `<li>${t("{0}: {1} $ per successful cycle with it ({2} cycles), {3} $ without ({4}): {5}", [h(noms[c.option] || c.option), c.avec_cout.toFixed(2), c.avec_n, c.sans_cout.toFixed(2), c.sans_n,
    `<b class="${c.ecart <= 0 ? "gain" : "perte"}">${c.ecart > 0 ? "+" : ""}${c.ecart} %</b>`])}</li>`).join("");
  const etat = g.ponytail ? t("Ponytail {0} on: Claude builds each milestone with the smallest complete change.", [h(g.version_ponytail)]) : t("Ponytail off (Settings → Simplest code).");
  return `<div class="gains muet petit mt-1"><p class="m0">${etat}</p><p class="m0">${t("The cache is Claude's own, always on: what Ponytail, RTK and the eco mode save is measured apart, here.")}</p>${lignes ? `<ul class="m0">${lignes}</ul><p class="m0">${t("Measured on this project's own cycles: their milestones differ, so it is a trend, not a test.")}</p>` : ""}${referencePonytail(g)}</div>`;
}
// referencePonytail: while Ponytail has no comparison, how many successful cycles ran with it and without
// it (no gain is shown without cycles of both kinds: one is never invented)
function referencePonytail(g) {
  if ((g.comparaisons || []).some((c) => c.option === "ponytail")) return "";
  const avec = g.ponytail_avec || 0, sans = g.ponytail_sans || 0;
  let x = "";
  if (!avec && !sans) x = g.ponytail ? t("The comparison with and without appears once 3 successful cycles of each kind are done.") : "";
  else if (!sans) x = t("All {0} successful cycle(s) of this project ran with Ponytail: none without it to compare to, so no gain can be measured here.", [avec]);
  else if (!avec) x = t("All {0} successful cycle(s) of this project ran without Ponytail: none with it to compare to.", [sans]);
  else x = t("{0} successful cycle(s) with Ponytail, {1} without: the comparison appears once there are 3 of each.", [avec, sans]);
  return x ? `<p class="m0">${x}</p>` : "";
}

// Projects: every module's elements from /api/hub (the hub knows no module's details), those that need the owner first
const ETATS_ELEMENT = { actif: ["travaille", "In progress"], termine: ["entre_cycles", "Finished"], inactif: ["", "Idle"] };
function activiteElement(e) {
  const a = e.avancement, j = e.etat === "actif" && a && a.total && a.etape ? t(a.etape, [Math.min(a.fait + 1, a.total), a.total]) : "";
  const quoi = [e.activite ? titreJalon(e.activite) : "", e.action ? t(e.action) : ""].filter(Boolean).join(", ");
  return j && quoi ? t("{0}: {1}", [j, quoi]) : j || quoi;
}
// M189: a remote Athanor's project (nom@instance): no page here, its pilot's buttons; greyed when the remote is offline
function boutonsDistant(e) {
  if (e.hors_ligne) return `<div class="muet petit">${t("Offline: last state known")}</div>`;
  const b = (ordre, lib, cl = "") => `<button type="button" class="btn btn-petit${cl}" data-pilote-distant="${h(ordre)}">${t(lib)}</button>`;
  return `<div class="ligne m0">${e.etat === "actif" ? b("pause_fin_cycle", "Stop after cycle") + b("arreter", "Stop now", " btn-danger") : b("demarrer", "Start", " btn-primaire")}</div>`;
}
function ligneElement(e, modules) {
  const m = modules.find((x) => x.id === e.module) || { id: e.module, nom: e.module };
  if (e.distant) {
    const [classe, libelle] = e.hors_ligne ? ["", "Offline"] : ETATS_ELEMENT[e.etat] || ETATS_ELEMENT.inactif, a = e.avancement, act = activiteElement(e);
    return `<div class="bloc carte-projet ligne-element element-distant${e.attente ? " besoin" : ""}${e.hors_ligne ? " hors-ligne" : ""}" data-distant-id="${h(e.distant)}" data-distant-projet="${h(e.nom_distant)}">
    <div class="cp-tete"><span class="dot ${classe}" aria-hidden="true"></span><b class="cp-nom" title="${h(e.titre)}">${h(e.titre)}</b><span class="pastille-module"><span class="ico ico-${h(m.id)}" aria-hidden="true"></span>${h(t(m.nom))}</span></div>
    <div class="el-etat petit">${e.attente ? `<span class="cp-besoin">${t("Needs you")}</span> <span class="el-raison" title="${h(t(e.attente.raison, e.attente.args || []))}">${h(t(e.attente.raison, e.attente.args || []))}</span>` : `<span class="muet">${t(libelle)}</span>`}</div>
    ${act ? `<div class="cp-jalon petit" title="${h(act)}">${h(act)}</div>` : ""}
    ${a && a.total ? `<div class="barre"><i style="width:${(a.fait / a.total) * 100}%"></i></div>` : ""}${a && a.texte ? `<div class="muet petit">${h(t(a.texte, [a.fait, a.total]))}</div>` : ""}
    ${boutonsDistant(e)}
  </div>`;
  }
  const [classe, libelle] = ETATS_ELEMENT[e.etat] || ETATS_ELEMENT.inactif, a = e.avancement, act = activiteElement(e);
  const cible = e.attente ? e.attente.page : e.lien;
  // a Dev project: the project is selected before its page opens (cliqueProjet), any other module: a plain link
  const lien = e.projet ? `href="${h(cible)}" data-projet="${h(e.projet)}" data-cible="${h(cible.replace(/^#/, ""))}"` : `href="${h(cible)}"`;
  return `<a ${lien} class="bloc carte-projet ligne-element${e.attente ? " besoin" : ""}${e.projet && etat.vue && etat.vue.projet && etat.vue.projet.nom === e.projet ? " courant" : ""}">
    <div class="cp-tete"><span class="dot ${classe}" aria-hidden="true"></span><b class="cp-nom" title="${h(e.titre)}">${h(e.titre)}</b><span class="pastille-module"><span class="ico ico-${h(m.id)}" aria-hidden="true"></span>${h(t(m.nom))}</span></div>
    <div class="el-etat petit">${e.attente ? `<span class="cp-besoin">${t("Needs you")}</span> <span class="el-raison" title="${h(t(e.attente.raison, (e.attente.args || []).map(texteMessage)))}">${h(t(e.attente.raison, (e.attente.args || []).map(texteMessage)))}</span>`
      : e.raison ? ((r) => `<span class="el-raison muet" title="${h(r)}">${h(r)}</span>`)([texteMessage(e.raison), e.reprise ? t("Resumes {0}", [e.reprise]) : ""].filter(Boolean).join(" · "))
      : `<span class="muet">${t(TITRES_ARRET[e.arret] || libelle)}</span>`}</div>
    ${act ? `<div class="cp-jalon petit" title="${h(act)}">${h(act)}</div>` : ""}
    ${a && a.total ? `<div class="barre"><i style="width:${(a.fait / a.total) * 100}%"></i></div>` : ""}${a && a.texte ? `<div class="muet petit">${a.total ? texteEtape({ etape: a.etape_plan, etapes: a.etapes_plan }) : ""}${h(t(a.texte, [a.fait, a.total]))}</div>` : ""}
  </a>`;
}
pages.global = async () => {
  const v = etat.vue; if (!v) return "";
  const d = await lireHub(), modules = d.modules || [], tous = d.elements || [];
  etat.globalSig = JSON.stringify([modules, tous]);
  const archives = (v.projets || []).filter((x) => x.archive).length;
  const actions = `<div class="ligne projets-actions"><a class="btn btn-primaire" href="#nouveau">${t("New project")}</a><a class="btn btn-petit btn-fantome" href="#rejoindre">${t("Join a project")}</a>${archives ? `<a class="btn btn-petit btn-fantome" href="#archives">${t("Archived projects ({0})", [archives])}</a>` : ""}</div>`;
  // filters: all, needs me, in progress, then one per module that has elements
  const avec = modules.filter((m) => tous.some((e) => e.module === m.id));
  const filtres = [["tous", t("All")], ["besoin", t("Needs me")], ["actif", t("In progress")], ...(avec.length > 1 ? avec.map((m) => ["m:" + m.id, t(m.nom)]) : [])];
  const f = filtres.some(([k]) => k === etat.filtreProjets) ? etat.filtreProjets : "tous";
  const garde = (e) => f === "tous" || (f === "besoin" ? !!e.attente : f === "actif" ? e.etat === "actif" : e.module === f.slice(2));
  const nb = (k) => tous.filter((e) => k === "tous" || (k === "besoin" ? !!e.attente : k === "actif" ? e.etat === "actif" : e.module === k.slice(2))).length;
  const barre = `<div class="filtres-projets" role="group" aria-label="${h(t("Filter"))}">${filtres.map(([k, lib]) => `<button type="button" class="filtre${k === f ? " actif" : ""}" data-filtre-projets="${h(k)}" aria-pressed="${k === f}">${h(lib)} <span class="muet">${nb(k)}</span></button>`).join("")}</div>`;
  const liste = tous.filter(garde);
  if (!tous.length) return `<div class="projets">${actions}<div class="vide">${t("No project.")}</div></div>`;
  return `<div class="projets">${actions}${barre}${liste.length ? `<div class="grille-projets">${liste.map((e) => ligneElement(e, modules)).join("")}</div>` : `<div class="vide">${t("Nothing here right now.")}</div>`}</div>`;
};
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-pilote-distant]"); if (!b) return;
  const c = b.closest("[data-distant-id]"); b.disabled = true;
  const v = await action(api("distants", "POST", { action: "pilote", id: c.dataset.distantId, projet: c.dataset.distantProjet, ordre: b.dataset.piloteDistant }));
  if (v) toast(t("Order sent to {0}.", [c.querySelector(".cp-nom").textContent]));
  rendrePage();
});
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-filtre-projets]"); if (!b) return;
  etat.filtreProjets = b.dataset.filtreProjets; rendrePage();
});

// --- My projects (3.3.6): a paired device's page (the computer has the whole app), the projects by urgency: those that
// ask you something, the stopped ones, the working ones, the others; big buttons to answer, decide, pause, stop, start
const rangTel = (e, x) => (x && (x.taches || x.accords.length)) || e.attente ? 0 : e.etat === "inactif" ? 1 : e.etat === "actif" ? 2 : 3;
// carteTel: e a Studio project of /api/hub (null: a project of the approvals only, a server's), x its /api/telephone part
function carteTel(nom, e, x) {
  const bouton = (attr, lib, cl = "") => `<button type="button" class="btn${cl}" ${attr}>${h(lib)}</button>`;
  const lien = (page, lib) => `<a class="btn" href="#${page}" data-projet="${h(nom)}" data-cible="${page}">${h(lib)}</a>`;
  const tache = x && x.tache ? `<div class="tel-q"><b>${h(x.tache.titre)}</b>${x.taches > 1 ? ` <span class="muet petit">${h(t("and {0} more", [x.taches - 1]))}</span>` : ""}</div>
    <div class="tel-boutons">${x.tache.simple ? bouton(`data-tel-pv="fait" data-id="${h(x.tache.id)}"`, t("Done"), " btn-primaire") : ""}${bouton(`data-tel-pv="passer" data-id="${h(x.tache.id)}"`, t("Skip"))}${lien("pourvous", t("Write…"))}</div>` : "";
  // an accord: Accept only an ordinary one (telephone.go's accordSimple), else its card first (See)
  const accords = (x ? x.accords : []).map((ap) => `<div class="tel-q"><b>${h(ap.titre)}</b><div class="muet petit">${h(ap.texte)}</div></div>
    <div class="tel-boutons">${ap.simple ? bouton(`data-tel-accord="accepter" data-id="${h(ap.id)}"`, t("Accept"), " btn-primaire") : `<a class="btn" href="#pourvous">${t("See")}</a>`}${bouton(`data-tel-accord="refuser" data-id="${h(ap.id)}"`, t("Refuse"))}</div>`).join("");
  if (!e) return `<section class="bloc carte-tel besoin" data-tel-projet="${h(nom)}"><div class="cp-tete"><b class="cp-nom">${h(nom)}</b></div>${accords}</section>`;
  const [classe, libelle] = ETATS_ELEMENT[e.etat] || ETATS_ELEMENT.inactif, a = e.avancement;
  const etatTel = e.attente ? `<span class="cp-besoin">${t("Needs you")}</span> ${h(t(e.attente.raison, (e.attente.args || []).map(texteMessage)))}`
    : e.raison ? h([texteMessage(e.raison), e.reprise ? t("Resumes {0}", [e.reprise]) : ""].filter(Boolean).join(" · "))
    : h(t(TITRES_ARRET[e.arret] || libelle));
  const pilote = e.etat === "actif" ? bouton('data-tel-pilote="pause"', t("Pause")) + bouton('data-tel-pilote="arreter"', t("Stop"), " btn-danger")
    : e.etat === "termine" ? lien("suivi", t("See"))
    : lien("journal", t("Log")) + bouton('data-tel-pilote="demarrer"', e.arret ? t("Start again") : t("Start"), " btn-primaire");
  return `<section class="bloc carte-tel${rangTel(e, x) === 0 ? " besoin" : ""}" data-tel-projet="${h(nom)}">
    <div class="cp-tete"><span class="dot ${classe}" aria-hidden="true"></span><b class="cp-nom" title="${h(e.titre)}">${h(e.titre)}</b><span class="espace"></span>${a && a.total ? `<span class="muet petit">${Math.round((a.fait / a.total) * 100)} %</span>` : ""}</div>
    <div class="el-etat petit">${etatTel}</div>
    ${a && a.total ? `<div class="barre"><i style="width:${(a.fait / a.total) * 100}%"></i></div>` : ""}
    ${tache}${accords}<div class="tel-boutons">${pilote}</div>
  </section>`;
}
pages.telephone = async () => {
  const [d, x] = await Promise.all([lireHub(), api("telephone", "GET", undefined, null)]);
  suivreDonnees("telephone", x);
  etat.telSig = JSON.stringify([d.modules || [], d.elements || []]);
  const p = x.projets || {}, tous = (d.elements || []).filter((e) => e.module === "dev" && e.projet && !e.distant);
  tous.sort((a, b) => rangTel(a, p[a.projet]) - rangTel(b, p[b.projet]));
  const autres = Object.keys(p).filter((n) => p[n].accords.length && !tous.some((e) => e.projet === n));
  const demandes = tous.filter((e) => rangTel(e, p[e.projet]) === 0).length + autres.length;
  return `<div class="mes-projets">
    <div class="ligne m0"><h2 class="m0">${t("My projects")}</h2><span class="espace"></span>${demandes ? `<span class="badge">${h(demandes === 1 ? t("1 asks you") : t("{0} ask you", [demandes]))}</span>` : ""}</div>
    ${autres.map((n) => carteTel(n, null, p[n])).join("")}${tous.map((e) => carteTel(e.projet, e, p[e.projet])).join("")}
    ${tous.length || autres.length ? "" : `<div class="vide">${t("No project.")}</div>`}
    <a class="btn btn-fantome" href="#accueil">${t("The whole app")} →</a>
  </div>`;
};
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-tel-pv], [data-tel-accord], [data-tel-pilote]"); if (!b) return;
  const nom = b.closest("[data-tel-projet]").dataset.telProjet;
  if (b.dataset.telPilote === "arreter" && !(await confirmer(t("Stop the pilot of {0} now? Start picks it up where it stopped.", [nom]), { ok: t("Stop"), danger: true }))) return;
  b.disabled = true;
  if (b.dataset.telPv) await action(api("pourvous", "POST", { id: b.dataset.id, action: b.dataset.telPv }, nom));
  else if (b.dataset.telAccord) await deciderApprobation({ id: b.dataset.id, decision: b.dataset.telAccord });
  else {
    const r = await api("pilote/" + b.dataset.telPilote, "POST", undefined, nom).catch((e) => e);
    if (!(r instanceof Error)) { const m = messageDe(r); if (m) toast(m, "ok"); }
    else if (r.data?.erreur_key === SANS_CLAUDE) proposerClaude(r.message); else if (r.message !== t("Locked")) toast(r.message, "erreur");
  }
  etat.hubLu = 0; setTimeout(() => { if (etat.page === "telephone") rendrePage(); }, 800);
});
// The API key until the subscriptions are back (3.3.6): opened by "Every key is full"'s button; it costs money, so it
// is said here, with the key, its budget and until when, before anything changes
const retourCleApi = () => (TEL.matches && (etat.vue || {}).distant ? "#telephone" : "#suivi");
pages["cle-api"] = async () => {
  const nom = etat.projet, d = await api("projets/" + encodeURIComponent(nom) + "/cle-api", "GET", undefined, null);
  const quand = d.jusqua ? quandLisible(d.jusqua) : "", cles = d.cles || [];
  const retour = `<a class="btn" href="${retourCleApi()}">${t("Wait")}</a>`;
  let corps;
  if (d.active) corps = `<p>${t("The API key {0} is used by {1} until {2}.", [h((cles.find((c) => c.id === d.active.id) || {}).nom || d.active.id), h(nom), quandLisible(d.active.jusqua)])}</p>
    <div class="tel-boutons"><button type="button" class="btn" data-cle-api-retirer>${t("Stop using it")}</button>${retour}</div>`;
  else if (!cles.length) corps = `<p>${t("No API key is left out of this project: every key it may use is full. Add one in Settings › Claude.")}</p><div class="tel-boutons"><a class="btn" href="#claude">${t("Open Settings › Claude")}</a>${retour}</div>`;
  else if (!d.jusqua) corps = `<p>${t("Not every subscription of {0} is full: nothing to replace.", [h(nom)])}</p><div class="tel-boutons">${retour}</div>`;
  else corps = `<p>${t("Every subscription of {0} is full until {1}. An API key is paid per use: the pilot uses it until then, then goes back to the subscriptions by itself.", [h(nom), quand])}</p>
    <div class="cle-api-liste">${cles.map((c, i) => `<label class="ligne m0"><input type="radio" name="cle-api" value="${h(c.id)}"${i ? "" : " checked"}> <b>${h(c.nom)}</b><span class="espace"></span><span class="muet petit">${c.budget ? t("Budget of its own: {0} $", [c.budget]) : t("No budget of its own: Settings › Claude's applies.")}</span></label>`).join("")}</div>
    <div class="tel-boutons"><button type="button" class="btn btn-primaire" data-cle-api-utiliser>${t("Use it until {0}", [quand])}</button>${retour}</div>`;
  return `<div class="bloc cle-api"><h2 class="m0">${t("Use an API key")}</h2>${corps}</div>`;
};
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-cle-api-utiliser], [data-cle-api-retirer]"); if (!b) return;
  const corps = b.dataset.cleApiRetirer !== undefined ? { retirer: true } : { cle: (document.querySelector('input[name="cle-api"]:checked') || {}).value, confirme: true };
  b.disabled = true;
  if (await action(api("projets/" + encodeURIComponent(etat.projet) + "/cle-api", "POST", corps, null))) location.hash = retourCleApi();
  else b.disabled = false;
});

// --- Home of the hub: the "What do you want to do?" bar, one tile per module of /api/hub, the missions
const ETATS_MODULE = { ok: ["travaille", "Active"], attention: ["quota", "Needs attention"], inactif: ["", "Idle"] };
const STATUTS_QUOTA = { allowed: "OK", allowed_warning: "Near the limit", rejected: "Limit reached" };
function statModule(s) {
  let valeur = `<b class="hub-valeur">${h(String(s.valeur))}</b>`;
  // the quota: a percentage drawn as the Overview's bar; a text figure (a status) is an i18n key
  if (s.cle === "Quota used" && typeof s.valeur === "number") valeur = `<b class="hub-valeur">${s.valeur} %</b><span class="quota-ligne ${s.valeur >= 90 ? "plein" : s.valeur >= 70 ? "haut" : ""}"><span class="barre m0"><i style="width:${Math.min(100, s.valeur)}%"></i></span></span>`;
  else if (typeof s.valeur === "string") valeur = `<b class="hub-valeur hub-statut">${h(t(STATUTS_QUOTA[s.valeur] || String(s.valeur)))}</b>`;
  return `<a class="hub-stat" href="${h(s.page || "#accueil")}">${valeur}<span class="muet petit">${h(t(s.cle))}</span></a>`;
}
// the Studio's quota on its tile: each window Claude Code reports (the 5 hours only on the plans that have it, then the
// week, then a model's own week), its use and when it starts again; a click opens the Overview's details
function quotaTuile(q) {
  if (!q || !(q.fenetres || []).length) return "";
  const rang = (n) => n === "five_hour" ? 0 : n === "seven_day" ? 1 : 2, maintenant = Date.now() / 1000;
  return `<div class="tuile-quota">${[...q.fenetres].sort((a, b) => rang(a.nom) - rang(b.nom)).map((f) => {
    const passe = f.reinit && f.reinit < maintenant, u = passe ? 0 : f.utilisation, pct = u == null ? null : Math.round(u * 100);
    return `<a class="machine-ligne tuile-quota-ligne" href="#suivi"><div class="ligne m0"><span>${h(nomFenetre(f.nom))}</span><span class="espace"></span><b>${pct == null ? "—" : pct + " %"}</b></div>${pct == null ? "" : barreMachine(pct)}${f.reinit && !passe ? `<div class="muet petit">${h(t("Starts again {0}", [dans(f.reinit)]))}</div>` : ""}</a>`;
  }).join("")}${q.statut === "rejected" ? `<p class="attention petit m0">${t("Limit reached: the pilot waits for it to start again.")}</p>` : ""}</div>`;
}
function tuileModule(m) {
  const r = m.resume || {}, [classe, libelle] = ETATS_MODULE[r.etat] || ETATS_MODULE.inactif;
  const ouvrir = (m.pages || [])[0];
  return `<section class="bloc tuile-module${r.etat === "attention" ? " besoin" : ""}" data-module="${h(m.id)}">
    <div class="ligne m0 tuile-tete"><span class="dot ${classe}" aria-hidden="true"></span><h2 class="m0">${h(t(m.nom))}</h2><span class="muet petit">${h(t(libelle))}</span><span class="espace"></span>
      ${ouvrir ? `<a class="btn btn-petit" href="${h(ouvrir.hash)}">${t("Open")} →</a>` : ""}</div>
    <div class="hub-stats">${(r.stats || []).filter((s) => !(r.quota && s.cle === "Quota used")).map(statModule).join("")}</div>
    ${quotaTuile(r.quota)}${m.id === "dev" ? raccourcisDev() : ""}
  </section>`;
}
// B6: New project, Manage and Archives one tap from Home (the phone needed three: menu, selector, entry)
function raccourcisDev() {
  const v = etat.vue || {}, archives = (v.projets || []).filter((x) => x.archive).length;
  return `<div class="ligne m0 tuile-raccourcis"><a class="btn btn-petit btn-fantome" href="#nouveau">+ ${t("New project")}</a>${v.projet ? `<a class="btn btn-petit btn-fantome" href="#projet">${t("Manage this project")}</a>` : ""}${archives ? `<a class="btn btn-petit btn-fantome" href="#archives">${t("Archived projects ({0})", [archives])}</a>` : ""}</div>`;
}
// Home, under the chat (M228): what waits for the owner (with why), then what works, then the modules; each list is the Projects' elements
function blocListeAccueil(cl, titre, liste, vide, modules, apres = "") {
  return `<section class="bloc ${cl}" aria-labelledby="${cl}-titre">
    <div class="ligne m0 tuile-tete"><h2 class="m0" id="${cl}-titre">${t(titre)}</h2><span class="espace"></span><a class="btn btn-petit" href="#global">${t("See all")} →</a></div>
    ${liste.length ? `<div class="grille-projets">${liste.slice(0, 4).map((e) => ligneElement(e, modules)).join("")}</div>` : `<div class="vide">${t(vide)}</div>`}${apres}
  </section>`;
}
const blocAttente = (tous, modules) => blocListeAccueil("a-repondre", "Waiting for your answer", tous.filter((e) => e.attente), "Nothing waits for you.", modules);
const blocEnCours = (tous, modules) => blocListeAccueil("en-cours", "In progress", tous.filter((e) => !e.attente && e.etat === "actif"), "Nothing in progress right now.", modules);
// M151: mentions of the bar. A chip = { type: projet|serveur|cle|nouveau, ref, nom }; the Go checks the refs again.
const TYPES_MENTION = { projet: "Project", serveur: "Server", api: "API", dossier: "Folder", nouveau: "New project" };
const GROUPES_MENTION = { projet: "Projects", serveur: "Servers", api: "APIs", dossier: "Folders" };
const ICONES_MENTION = { projet: "projet", serveur: "serveur", api: "cle", dossier: "dossier", nouveau: "plus" };
// a chip shows its kind (icon + label) before the name: a project and a server of the same name never look alike
const typeMention = (m) => `${ic(ICONES_MENTION[m.type])}${m.type === "nouveau" ? "" : `<span class="puce-type">${h(t(TYPES_MENTION[m.type]))}</span>`}`;
const pucesMentions = () => (etat.accueilMentions || []).map((m, i) => `<span class="puce-mention puce-${m.type}" title="${h(t(TYPES_MENTION[m.type]))}">${typeMention(m)}${h(m.nom)}<button type="button" class="puce-x" data-retirer-mention="${i}" aria-label="${h(t("Remove {0}", [m.nom]))}">×</button></span>`).join("");
// M258: the resources come with @ (a row of every resource was unreadable with many servers); only the new project, which @ does not offer, stays a chip
function suggestionsMentions() {
  const pris = (etat.accueilMentions || []).some((m) => m.type === "nouveau");
  return pris ? "" : `<button type="button" class="btn btn-petit puce-sugg puce-nouveau" data-mention="${h(JSON.stringify({ type: "nouveau", ref: "", nom: t("New project") }))}">${typeMention({ type: "nouveau" })}${h(t("New project"))}</button>`;
}
function majMentions() {
  const z = $("#accueil-puces"), s = $("#accueil-sugg");
  if (z) z.innerHTML = pucesMentions();
  if (s) s.innerHTML = suggestionsMentions();
}
function ajouterMention(m) {
  const l = etat.accueilMentions = etat.accueilMentions || [];
  if (!l.some((x) => x.type === m.type && x.ref === m.ref)) l.push({ type: m.type, ref: m.ref, nom: m.nom });
  majMentions();
}
// the @word right before the cursor, or null
function motMention(champ) {
  const r = /(^|\s)@([^\s@]*)$/.exec(champ.value.slice(0, champ.selectionStart));
  return r ? { q: r[2], debut: champ.selectionStart - r[2].length - 1 } : null;
}
// M253: one list for the home bar's @ and the card's "Add a resource": a combobox field, its listbox, its option
// ids, how the query is read, the chips already taken, the one type asked (card) and what a choice does; etat[cle] = the open list
const LISTES_MENTIONS = {
  "accueil-texte": { liste: "accueil-liste", opt: "mention-opt", cle: "mentionListe", mot: motMention, pris: () => etat.accueilMentions || [], choisir: choisirMentionAccueil },
  "dep-srv-q": { liste: "dep-srv-liste", opt: "dep-srv-opt", cle: "depSrvListe", mot: (c) => ({ q: c.value.trim(), debut: 0 }), pris: () => dep.f.serveurs, type: () => "serveur", choisir: choisirDeploiement }, // M292: the Deployment tab
  "dep-api-q": { liste: "dep-api-liste", opt: "dep-api-opt", cle: "depApiListe", mot: (c) => ({ q: c.value.trim(), debut: 0 }), pris: () => dep.f.apis, type: () => "api-deploiement", choisir: choisirDeploiement },
  "cof-q": { filtrer: (q, cat) => filtrerCoffre(q, cat) }, // the vault page: its own cards are the list (every entry, the servers' keys too)
  "nm-api-q": { liste: "nm-api-liste", opt: "nm-api-opt", cle: "nmApiListe", mot: (c) => ({ q: c.value.trim(), debut: 0 }), pris: () => ((nm.f || {}).apis || []).map((ref) => ({ type: "api", ref })), type: () => "api", choisir: choisirCleMission }, // the New mission form
};
// M288: the owner's categories of API (GET /api/coffre/categories), read when a screen that filters by them opens
const lireCategories = async () => etat.categoriesAPI = ((await api("coffre/categories").catch(() => ({}))).categories || []).sort((a, b) => a.nom.localeCompare(b.nom));
const nomCategorie = (id) => ((etat.categoriesAPI || []).find((c) => c.id === id) || {}).nom || "";
const optionsCategories = (choisie, vide) => `<option value="">${h(t(vide))}</option>${(etat.categoriesAPI || []).map((c) => `<option value="${h(c.id)}"${c.id === choisie ? " selected" : ""}>${h(c.nom)}</option>`).join("")}`;
// M288: the one API picker (vault page, "Add a resource"; the Deployment tab and the home cards take it as is): a search
// field (name or category), a filter by category shown once a category exists, and the list of LISTES_MENTIONS[id].
// The chosen ones are the caller's chips (typeMention), listed by its "pris".
function choixAPI(id, titre, q = "", cat = "") {
  const liste = LISTES_MENTIONS[id].liste;
  return `<div class="choix-api"><label for="${id}" class="petit">${t(titre)}</label>
    <div class="choix-api-champs"><input type="text" id="${id}" value="${h(q)}" autocomplete="off" spellcheck="false"${liste ? ` role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="${liste}"` : ""}>
      ${(etat.categoriesAPI || []).length ? `<select id="${id}-cat" aria-label="${h(t("Filter by category"))}">${optionsCategories(cat, "All categories")}<option value="sans"${cat === "sans" ? " selected" : ""}>${t("No category")}</option></select>` : ""}</div>
    ${liste ? `<ul id="${liste}" class="liste-mentions mis-res-liste" role="listbox" aria-label="${h(t(titre))}" hidden></ul>` : ""}</div>`;
}
document.addEventListener("change", (ev) => { // the filter by category runs the search of its field again
  const champ = ev.target.id.endsWith("-cat") && document.getElementById(ev.target.id.slice(0, -4));
  if (champ && LISTES_MENTIONS[champ.id]) chercherMentions(champ);
});
function fermerListeMentions(id = "accueil-texte") {
  const cfg = LISTES_MENTIONS[id], liste = $("#" + cfg.liste), champ = $("#" + id);
  etat[cfg.cle] = null;
  if (liste) { liste.hidden = true; liste.innerHTML = ""; }
  if (champ) { champ.setAttribute("aria-expanded", "false"); champ.removeAttribute("aria-activedescendant"); }
}
function rendreListeMentions(id = "accueil-texte") {
  const cfg = LISTES_MENTIONS[id], liste = $("#" + cfg.liste), champ = $("#" + id), ml = etat[cfg.cle], o = cfg.opt;
  if (!liste || !champ || !ml) return;
  // the Go sends them grouped by type: a heading opens each group (the card asks one type: no heading)
  liste.innerHTML = ml.items.length ? ml.items.map((m, i) => `${!cfg.type && (i === 0 || ml.items[i - 1].type !== m.type) ? `<li role="presentation" class="mention-groupe">${ic(ICONES_MENTION[m.type])}${h(t(GROUPES_MENTION[m.type]))}</li>` : ""}<li role="option" id="${o}-${i}" class="mention-opt puce-${m.type}${i === ml.actif ? " actif" : ""}" aria-selected="${i === ml.actif}" data-opt="${i}">
    ${ic(ICONES_MENTION[m.type])}<span class="etiquette">${h(t(TYPES_MENTION[m.type]))}</span><b>${h(m.nom)}</b>${m.detail ? `<span class="muet petit">${h(m.detail)}</span>` : ""}${m.categorie_nom ? `<span class="badge">${h(m.categorie_nom)}</span>` : ""}</li>${(ml.autres || {})[m.type] && (i === ml.items.length - 1 || ml.items[i + 1].type !== m.type) ? `<li role="presentation" class="mention-autres muet petit">${h(ml.autres[m.type] === 1 ? t("1 more: type to filter") : t("{0} more: type to filter", [ml.autres[m.type]]))}</li>` : ""}`).join("")
    : `<li class="mention-vide muet petit" role="option" aria-disabled="true">${t("Nothing matches.")}</li>`;
  liste.hidden = false; champ.setAttribute("aria-expanded", "true");
  if (ml.items.length) { champ.setAttribute("aria-activedescendant", `${o}-${ml.actif}`); $(`#${o}-${ml.actif}`).scrollIntoView({ block: "nearest" }); } else champ.removeAttribute("aria-activedescendant");
}
async function chercherMentions(champ) {
  const cfg = LISTES_MENTIONS[champ.id], cat = (document.getElementById(champ.id + "-cat") || {}).value || "";
  if (cfg.filtrer) return cfg.filtrer(champ.value.trim(), cat);
  const mot = cfg.mot(champ);
  if (!mot) { fermerListeMentions(champ.id); return; }
  const n = cfg.n = (cfg.n || 0) + 1, type = cfg.type ? cfg.type() : "";
  let items = [], autres = {};
  try { // the chips already chosen are not offered again
    const pris = new Set(cfg.pris().map((m) => m.type + "\0" + m.ref));
    const r = await api("mentions?q=" + encodeURIComponent(mot.q) + (type ? "&type=" + type : "") + (cat ? "&categorie=" + encodeURIComponent(cat) : "") + [...pris].map((p) => "&sauf=" + encodeURIComponent(p.replace("\0", ":"))).join(""));
    items = (r.mentions || []).filter((m) => !pris.has(m.type + "\0" + m.ref) && (!cfg.garder || cfg.garder(m))); autres = r.autres || {};
  } catch { /* no list: the text stays as typed */ }
  if (n !== cfg.n || !cfg.mot(champ) || !champ.isConnected) return; // a later keystroke won
  etat[cfg.cle] = { items, autres, actif: 0, debut: mot.debut };
  rendreListeMentions(champ.id);
}
function choisirMention(id, i) {
  const cfg = LISTES_MENTIONS[id], champ = $("#" + id), ml = etat[cfg.cle], m = ml && ml.items[i];
  if (champ && m) cfg.choisir(m, champ, ml);
}
function choisirMentionAccueil(m, champ, ml) {
  const v = champ.value, fin = champ.selectionStart;
  // M275b: the @word becomes the chosen name, so that the sentence stays whole on the card and in the lists (the chip carries the reference)
  const avant = v.slice(0, ml.debut) + m.nom + " ";
  champ.value = avant + v.slice(fin).replace(/^\s*/, "");
  etat.accueilTexte = champ.value; champ.setSelectionRange(avant.length, avant.length);
  fermerListeMentions(); ajouterMention(m); champ.focus();
}
document.addEventListener("keydown", (ev) => {
  const id = ev.target.id, cfg = LISTES_MENTIONS[id]; if (!cfg) return;
  const ml = etat[cfg.cle];
  if (ml && ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); fermerListeMentions(id); return; }
  if (ml && ml.items.length && (ev.key === "ArrowDown" || ev.key === "ArrowUp")) {
    ev.preventDefault(); ml.actif = (ml.actif + (ev.key === "ArrowDown" ? 1 : ml.items.length - 1)) % ml.items.length; rendreListeMentions(id); return;
  }
  if (ml && ml.items.length && ev.key === "Enter") { ev.preventDefault(); choisirMention(id, ml.actif); return; }
  // Backspace at the very start removes the last chip
  if (id === "accueil-texte" && ev.key === "Backspace" && ev.target.selectionStart === 0 && ev.target.selectionEnd === 0 && (etat.accueilMentions || []).length) { etat.accueilMentions.pop(); majMentions(); }
});
document.addEventListener("mousedown", (ev) => {
  const o = ev.target.closest(".liste-mentions [data-opt]"), id = o && Object.keys(LISTES_MENTIONS).find((k) => LISTES_MENTIONS[k].liste === o.parentElement.id);
  if (id) { ev.preventDefault(); choisirMention(id, +o.dataset.opt); }
});
document.addEventListener("click", (ev) => {
  const x = ev.target.closest("[data-retirer-mention]"), s = ev.target.closest("[data-mention]");
  if (x) { (etat.accueilMentions || []).splice(+x.dataset.retirerMention, 1); majMentions(); $("#accueil-texte")?.focus(); }
  else if (s) { ajouterMention(JSON.parse(s.dataset.mention)); $("#accueil-texte")?.focus(); }
  else if (etat.mentionListe && !ev.target.closest("#accueil-champ, #accueil-liste")) fermerListeMentions();
});
// Tab leaves the field: the list goes too
document.addEventListener("focusout", (ev) => { if (ev.target.id === "accueil-texte" && etat.mentionListe) fermerListeMentions(); });
pages.accueil = async () => {
  // B4: /api/hub failing still shows the chat bar, with a readable notice above it
  const [d, sugg] = await Promise.all([lireHub().catch((e) => ({ panne: e.message || String(e) })), api("mentions").catch(() => ({}))]), modules = d.modules || [];
  etat.hubSig = JSON.stringify([modules, d.elements || []]); if (!d.panne) rendreMenu(modules);
  etat.mentionsSugg = sugg.mentions || []; etat.mentionListe = null;
  const hc = etat.hubChat || { messages: [], pouvoirs: {} };
  setTimeout(() => majHubChat(true), 0);
  // the Home is a conversation with the assistant (left), what waits and what works beside it (right, under it on a phone)
  return `<div class="accueil">${bandeauRaccourci()}${d.panne ? `<p class="bloc erreur" role="alert">${h(d.panne === t("Athanor no longer answers.") ? d.panne : t("Athanor could not read its modules ({0}): the menu keeps its first entries. Reload the page in a moment.", [d.panne]))}</p>` : ""}
   <div class="accueil-grille">
    <form class="bloc accueil-barre accueil-chat${enPlein("hc") ? " plein" : ""}" id="accueil-form" data-pieces="hc">
      <div class="ligne m0 chat-tete"><h2 class="m0 accueil-titre croit">${t("Assistant")}</h2>
        <button type="button" class="btn btn-petit si-missions" data-nm-nouvelle title="${h(t("A project, its servers and API keys, or servers only, in one form launched in one click."))}" aria-label="${h(t("New mission"))}"><span class="ic-tel">${ic("plus")}</span><span class="lib-ordi">${t("New mission")}</span><span class="lib-tel">${t("Mission")}</span></button>
        <button type="button" class="btn btn-petit si-assistant" id="hub-chat-nouveau" title="${h(t("New conversation"))}" aria-label="${h(t("New conversation"))}" ${(hc.messages || []).length ? "" : "hidden"}><span class="ic-tel">${ic("actualiser")}</span><span class="lib-ordi">${t("New conversation")}</span></button>
        <button type="button" class="btn btn-petit" id="hub-chat-aide" title="${h(t("How the assistant works"))}" aria-label="${h(t("How the assistant works"))}">?</button>
        ${boutonPlein("hc")}</div>
      <div class="chat-fil hub-chat-fil" id="hub-chat-fil" role="log" aria-live="polite" aria-label="${h(t("Conversation"))}">${filHub(hc)}</div>${boutonBas("hub-chat-fil")}
      <p class="petit muet m0 distant-seul sans-assistant">${t("From this device the conversation is read only. To write to the assistant from here, allow it on the computer: Remote › Permissions.")}</p>
      <div class="composeur si-assistant">
        <div class="champ-mentions" id="accueil-champ"><span id="accueil-puces" class="puces-mentions">${pucesMentions()}</span><textarea id="accueil-texte" class="croit composeur-champ" rows="2" autocomplete="off" role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="accueil-liste" aria-describedby="accueil-aide hub-pouvoirs-resume" aria-label="${h(t("What do you want to do?"))}" placeholder="${h(tactile() ? t("Ask, or say what you want done…") : t("Ask, or say what you want done… (Enter sends, Shift+Enter: new line)"))}"></textarea></div>
        <ul id="accueil-liste" class="liste-mentions" role="listbox" aria-label="${h(t("Mentions"))}" hidden></ul>
        <input type="file" multiple hidden id="hc-fichiers" accept="image/png,image/jpeg,image/gif,image/webp,.pdf,.txt,.md,.csv,.tsv,.json,.yaml,.yml,.xml,.toml,.ini,.log,.html,.css,.js,.ts,.go,.py,.sql">
        <ul class="pieces-liste" id="hc-liste">${listePieces("hc")}</ul>
        ${pouvoirsHub(hc.pouvoirs || {}, hc.en_cours)}
        <p class="petit muet m0 hub-capacites si-assistant${capRepliee("hc", (hc.messages || []).length) ? " repliee" : ""}" id="hub-capacites">${ic("info")} <span id="hub-pouvoirs-resume">${h(capacitesHub(hc.pouvoirs || {}))}</span> <span id="accueil-aide">${t("Type @ to name a project, a server or an API.")}</span></p>
      </div>
    </form>
    <aside class="accueil-cote" aria-label="${h(t("What waits and what works"))}">
      ${blocAttente(d.elements || [], modules)}
      ${blocEnCours(d.elements || [], modules)}
      <div class="grille-hub">${modules.filter((m) => ((m.resume || {}).stats || []).length).map(tuileModule).join("")}${tuileMachine()}</div>
    </aside>
   </div>
  </div>`;
};
// This computer (machine.go): processors, memory, each graphics card, each disk and each network link, read every 2 s while the home shows
const debitLisible = (o) => o >= 1048576 ? t("{0} MB/s", [(o / 1048576).toFixed(1)]) : o >= 1024 ? t("{0} KB/s", [Math.round(o / 1024)]) : t("{0} B/s", [Math.round(o)]);
const goOctets = (o) => t("{0} GB", [(o / 1073741824).toFixed(o >= 10737418240 ? 0 : 1)]);
const barreMachine = (pct) => `<span class="quota-ligne ${pct >= 90 ? "plein" : pct >= 70 ? "haut" : ""}"><span class="barre m0"><i style="width:${Math.min(100, Math.round(pct))}%"></i></span></span>`;
function tuileMachine() {
  return `<section class="bloc tuile-module tuile-machine" id="tuile-machine" aria-labelledby="machine-titre">
    <div class="ligne m0 tuile-tete"><span class="dot travaille" aria-hidden="true"></span><h2 class="m0" id="machine-titre">${t("This computer")}</h2><span class="muet petit" id="machine-sys"></span></div>
    <div id="machine-corps" aria-live="off">${derniereMachine ? corpsMachine(derniereMachine) : `<p class="muet petit">${t("Reading…")}</p>`}</div>
  </section>`;
}
let derniereMachine = null; // the last reading: a home drawn again keeps its figures until the next one

function corpsMachine(v) {
  const ram = v.ram_total ? 100 * v.ram_util / v.ram_total : 0;
  const ligne = (nom, valeur, pct, detail) => `<div class="machine-ligne"><div class="ligne m0"><span>${h(nom)}</span><span class="espace"></span><b>${valeur}</b></div>${pct == null ? "" : barreMachine(pct)}${detail ? `<div class="muet petit">${detail}</div>` : ""}</div>`;
  const disques = (v.disques || []).map((d) => { const pct = d.total ? 100 * (d.total - d.libre) / d.total : 0;
    const act = d.activite >= 0 ? t("Activity {0} %", [Math.round(d.activite)]) + (d.lecture >= 0 ? ` · ${t("read")} ${debitLisible(d.lecture)} · ${t("write")} ${debitLisible(d.ecriture)}` : "") : "";
    return ligne(t("Disk {0}", [d.nom]), `${Math.round(pct)} %`, pct, h(t("{0} free of {1}", [goOctets(d.libre), goOctets(d.total)])) + (act ? " · " + h(act) : "")); }).join("");
  // each graphics card: how busy, then its own memory (VRAM), or the computer's it uses (integrated, Apple)
  const gpus = (v.gpus || []).map((g) => ligne(g.nom, g.utilisation >= 0 ? `${Math.round(g.utilisation)} %` : "…", g.utilisation >= 0 ? g.utilisation : null,
    h([g.vram_total >= 536870912 ? t("VRAM {0} used of {1}", [goOctets(g.vram_util), goOctets(g.vram_total)])
      : g.partagee ? t(g.unifiee ? "Unified memory {0} used" : "Shared memory {0} used", [goOctets(g.partagee)]) : "", // Apple silicon: one memory for all
    g.coeurs ? t("{0} GPU cores", [g.coeurs]) : ""].filter(Boolean).join(" · ")))).join("");
  const reseaux = (v.reseaux || []).map((x) =>`<div class="machine-ligne ligne m0"><span>${h(x.nom)}</span><span class="espace"></span><span class="petit" title="${h(t("Received"))}">${ic("descendre")} ${debitLisible(x.entree)}</span><span class="petit" title="${h(t("Sent"))}">${ic("haut")} ${debitLisible(x.sortie)}</span></div>`).join("");
  return ligne(t("Processors"), v.cpu >= 0 ? `${Math.round(v.cpu)} %` : "…", v.cpu >= 0 ? v.cpu : null, "")
    + ligne(t("Memory"), `${Math.round(ram)} %`, ram, h(t("{0} used of {1}", [goOctets(v.ram_util), goOctets(v.ram_total)])))
    + gpus + disques + (reseaux ? `<h3 class="petit muet m0 mt-1">${t("Network")}</h3>${reseaux}` : "");
}
async function majMachine() {
  const z = $("#machine-corps"); if (!z) return;
  const v = await api("machine").catch(() => null);
  if (!v || !$("#machine-corps")) return;
  derniereMachine = v;
  $("#machine-corps").innerHTML = corpsMachine(v);
  $("#machine-sys").textContent = t("{0} processors", [v.coeurs]);
}
setInterval(() => { if (document.visibilityState === "visible" && $("#machine-corps")) majMachine(); }, 2000); // only while the home shows
const badgePermission = (mode) => `<span class="badge mis-perm" title="${h(t("Permissions"))}">${h(titrePermission(mode))}</span>`;
document.addEventListener("submit", (ev) => { if (ev.target.id === "accueil-form") { ev.preventDefault(); envoyerHubChat(); } });

// M195: the home conversation (hub_chat.go), the project chat with the hub's scope. Its powers are the
// conversation's (kept by the server, off by default, gone with a new conversation), always shown under the field.
let minuterieHubChat;
const sansCartes = (m) => ({ ...m, texte: (m.texte || "").replace(/<(note|agent|mcp|action)>[\s\S]*?<\/\1>/g, "") }); // cards of the project chat: not here; its own card: carteActionHub
// an empty conversation: Athanor's mark, the question, and a few ways to start (an example fills the field, never sends)
const EXEMPLES_HUB = ["Where do my projects stand?", "A remark for the project @"];
function videHub() {
  return `<div class="chat-accueil-vide">
    <div class="chat-marque" aria-hidden="true"><svg class="chat-logo" viewBox="0 0 256 256"><rect class="ma-tuile" x="8" y="8" width="240" height="240" rx="56"/>
      <g class="ma-cycle"><path class="ma-anneau" pathLength="100" d="M 186 79 A 76 76 0 1 0 204 128"/><path class="ma-fleche" d="M 184 136 L 224 136 L 204 104 Z"/></g>
      <path class="ma-a" pathLength="100" d="M 92 168 L 128 86 L 164 168"/><path class="ma-barre" pathLength="100" d="M 109 138 L 147 138"/></svg></div>
    <h2 class="m0">${t("What do you want to do?")}</h2>
    <p class="muet m0">${t("Ask a question, or say what you want done: a project, a change, a server to set up. The assistant proposes, you decide.")}</p>
    <div class="ligne m0 chat-vide-actions si-assistant"><span class="puces-suggestions" id="accueil-sugg" role="group" aria-label="${h(t("Add to your request"))}">${suggestionsMentions()}</span>
      ${EXEMPLES_HUB.map((x) => `<button type="button" class="btn btn-petit puce-sugg" data-exemple="${h(t(x))}">${h(t(x).replace(/@$/, "@…"))}</button>`).join("")}</div>
  </div>`;
}
function filHub(d) {
  const msgs = (d.messages || []).map(sansCartes), cartes = d.actions || {};
  let html = msgs.length ? msgs.map((m, i) => messageChat(m, i) + (cartes[i] ? carteActionHub(cartes[i], i) : "")).join("") : d.en_cours ? "" : videHub();
  if (d.en_cours) {
    const p = d.partiel || {}, textes = p.textes || [], outils = p.outils || [];
    html += `<div class="chat-msg chat-claude"><div class="chat-bulle chat-attente">${textes.length ? mdChat(textes[textes.length - 1].replace(/<(note|agent|mcp|action)>[\s\S]*$/, ""), true) : ""}
      <div class="muet petit"><span class="chat-points"><i></i><i></i><i></i></span> ${outils.length ? h(t(outils[outils.length - 1])) : t("Claude is thinking…")}</div></div></div>`;
  }
  return html;
}
// M197: the card of an action the assistant proposes (computed by the Go: hub_chat_actions.go): what, on what, with
// which accesses; Launch, Change (its fields) or Refuse. Nothing runs before Launch.
const MODELES_AGENT = [["", "Like the other sub-agents"], ["eco", "Cheap model (mechanical work)"], ["fort", "Most capable model (hard reasoning)"]];
// M198: a sub-agent or an MCP server (the <agent> and <mcp> cards of the project chat) added to the library and switched
// on in the projects ticked here; attribuer: one of the library switched on in projects. The Go checks them again.
function champsEquipeHub(c, projets) {
  const v = (x) => h(String(x || "")), ty = c.type;
  const choix = projets.map((n) => `<label class="interrupteur m0"><input type="checkbox" data-cact-projet value="${h(n)}" ${(c.projets || []).includes(n) ? "checked" : ""}><span>${h(n)}</span></label>`).join("")
    || `<span class="muet petit">${t("No project yet.")}</span>`;
  const surProjets = `<fieldset class="carte-action-projets m0"><legend class="petit">${ty === "attribuer" ? t("Projects") : t("Also switch it on in these projects (optional)")}</legend>${choix}</fieldset>`;
  if (ty === "attribuer") return { vue: surProjets, champs: "" };
  if (ty === "agent") return {
    vue: `${c.description ? `<div class="petit">${h(c.description)}</div>` : ""}
      <div class="petit muet">${t("{0}: {1}", [t("Model"), ""])}${t((MODELES_AGENT.find(([k]) => k === (c.modele || "")) || MODELES_AGENT[0])[1])}${c.lecture_seule ? " · " + t("Read only") : ""}</div>${surProjets}`,
    champs: `<label class="champ"><span>${t("Name")}</span><input type="text" data-cact="nom" value="${v(c.nom)}" spellcheck="false"></label>
      <label class="champ"><span>${t("When the lead should call it")}</span><textarea data-cact="description" rows="2">${v(c.description)}</textarea></label>
      <label class="champ"><span>${t("Its instructions")}</span><textarea data-cact="consignes" rows="8">${v(c.consignes)}</textarea></label>
      <label class="champ"><span>${t("Model")}</span><select data-cact="modele">${MODELES_AGENT.map(([k, n]) => `<option value="${k}" ${k === (c.modele || "") ? "selected" : ""}>${t(n)}</option>`).join("")}</select></label>
      <label class="interrupteur m0"><input type="checkbox" data-cact="lecture_seule" ${c.lecture_seule ? "checked" : ""}><span>${t("Read only: it reads and reports, never writes a file")}</span></label>`,
  };
  return {
    vue: `${c.description ? `<div class="petit">${h(c.description)}</div>` : ""}${c.source ? `<div class="petit muet">${t("Source: {0}", [`<code class="croit">${v(c.source)}</code>`])}</div>` : ""}
      ${(c.fichiers || []).length ? `<div class="petit muet">${t("{0}: {1}", [t("MCP server written by Claude"), ""])}${c.fichiers.map((f) => `<code>${h(f)}</code>`).join(", ")}</div>` : ""}${surProjets}
      <label class="interrupteur m0 attention" data-cact-confirme ${c.windows ? "" : "hidden"}><input type="checkbox" data-cact="confirme_windows" ${c.confirme_windows ? "checked" : ""}><span>${t("I understand: this server runs on Windows, outside the cage, with my rights; it can read and change my files and run programs.")}</span></label>`,
    champs: `<label class="champ"><span>${t("Name")}</span><input type="text" data-cact="nom" value="${v(c.nom)}" spellcheck="false"></label>
      <label class="champ"><span>${t("What it lets the pilot do")}</span><textarea data-cact="description" rows="2">${v(c.description)}</textarea></label>
      <label class="champ"><span>${t("Source")}</span><input type="text" data-cact="source" value="${v(c.source)}" spellcheck="false"></label>
      <label class="champ"><span>${t("Configuration")}</span><textarea data-cact="config" rows="8" class="code" spellcheck="false">${v(c.config)}</textarea></label>
      <label class="interrupteur m0"><input type="checkbox" data-cact="windows" ${c.windows ? "checked" : ""}><span>${t("Windows program: runs on Windows, outside the cage, with your rights")}</span></label>`,
  };
}
// 3.1: a `projet` proposal (and a `serveur` one, a mission without a project) is a mission: the New mission form opens
// filled with it (bulleMission), never a card to fill
// the summary of a mission the assistant prepared, under its answer: what, on which project, servers and keys, how;
// "Review and launch" opens the New mission form filled with it (nothing opens by itself)
function resumeMission(c) {
  const m = c.mission || {}, noms = c.noms || {}, nom = (id) => h(noms[id] || id), court = (x, n) => x.length > n ? x.slice(0, n) + "…" : x;
  const projets = projetsVisibles(etat.vue || {}).map((p) => p.nom), existant = m.projet && projets.includes(m.projet);
  const role = (id, l) => (m.roles || {})[id] ? ` <span class="muet">${h(m.roles[id])}</span>` : m.sans_projet ? "" : ` <span class="muet">${t(l)}</span>`;
  const serveurs = [...(m.serveurs || []).map((id) => nom(id) + role(id, "receives the project")), ...(m.autres || []).map((id) => nom(id) + role(id, "another role"))];
  const ligne = (lib, val) => val ? `<div><dt>${t(lib)}</dt><dd>${val}</dd></div>` : "";
  return `<dl class="mis-liens petit mis-resume">
      ${ligne("Project", m.sans_projet ? `<span class="muet">${t("None: servers only")}</span>` : h(m.projet || "") + (existant ? ` <span class="muet">${t("(one of your projects: the mission becomes its next request)")}</span>` : ` <span class="muet">${t("(new)")}</span>`))}
      ${ligne("Servers", serveurs.join(", "))}
      ${ligne("API keys", (m.apis || []).map(nom).join(", "))}
      ${serveurs.length || (m.apis || []).length ? ligne("On the servers", h(nomModeMission(m.mode))) : ""}
      ${ligne("Plan", m.plan ? h(court(m.plan, 200)) : "")}
      ${ligne("Plan for the servers", m.plan_deploiement ? h(court(m.plan_deploiement, 200)) : "")}
      ${ligne("Public address", m.url ? h(m.url) : "")}
      ${!m.sans_projet && (m.serveurs || []).length ? ligne("When to deploy", t(m.moment === "jalon" ? "After each milestone" : "At delivery")) : ""}
    </dl>`;
}
function bulleMission(c, i) {
  const m = c.mission || {}, lancee = c.etat === "lancee";
  return `<div class="chat-msg chat-claude"><div class="chat-bulle chat-note carte-action" data-carte-action="${i}" data-type="${h(c.type || "projet")}">
    <div class="muet petit">${t(c.etat ? (lancee ? "Mission launched" : "Mission refused") : "Mission prepared: nothing runs before you launch it")}</div>
    ${c.etat ? `<div><b>${h(m.projet || c.projet || (c.type === "serveur" ? t("None: servers only") : ""))}</b></div>` : ""}${m.texte ? `<div class="petit">${mdChat(m.texte.length > 300 ? m.texte.slice(0, 300) + "…" : m.texte)}</div>` : ""}
    ${c.etat ? "" : resumeMission(c)}
    ${c.etat ? (lancee ? `<p class="petit m0">${c.resultat && c.resultat !== "Mission launched: follow it in Missions." ? h(t(c.resultat, (c.args || []).map((x) => t(x)))) : `<a href="#missions">${t("Follow it in Missions")}</a>`}</p>` : "") // a project card of 3.0.0 says what it did
      : `<div class="ligne m0 mt-1"><button type="button" class="btn btn-petit btn-primaire" data-nm-proposee="${i}">${t("Review and launch")}</button>
        <button type="button" class="btn btn-petit" data-cact-decision="refuser" data-index="${i}">${t("Refuse")}</button></div>`}</div></div>`;
}
const ouvrirMissionProposee = (i) => { const c = ((etat.hubChat || {}).actions || {})[i]; if (c && c.mission) nouvelleMission({ ...c.mission, reglages: {}, index: Number(i) }); };
document.addEventListener("click", (ev) => { const b = ev.target.closest("[data-nm-proposee]"); if (b) ouvrirMissionProposee(b.dataset.nmProposee); });
function carteActionHub(c, i) {
  const v = (x) => h(String(x || "")), ty = c.type;
  if (ty === "projet" || ty === "serveur" && (c.mission || c.resultat === "Mission launched: follow it in Missions.")) return bulleMission(c, i);
  const projets = (etat.mentionsSugg || []).filter((m) => m.type === "projet" && !m.detail).map((m) => m.nom);
  if (c.projet && !projets.includes(c.projet)) projets.unshift(c.projet);
  const choixProjet = `<label class="champ"><span>${t("Project")}</span><select data-cact="projet">${projets.map((n) => `<option ${n === c.projet ? "selected" : ""}>${h(n)}</option>`).join("")}</select></label>`;
  // M296: a `serveur` card changes its text and its permission mode only; its servers and keys are the proposal's
  const champs = ty === "mission" ? "" : ty !== "serveur" ? choixProjet : `<label class="champ"><span>${t("Permissions")}</span><select data-cact="permission">${[["", t("The mode of each server (Settings › Permissions for API keys alone)")], ...AUTORISATIONS_IA()].map(([k, n]) => `<option value="${k}" ${k === (c.permission || "") ? "selected" : ""}>${h(n)}</option>`).join("")}</select></label>`;
  const [etatT, classeT] = ETATS_TACHE_SRV()[c.etat_tache] || [c.etat_tache, ""];
  const tache = !c.etat_tache ? "" : `<div class="petit carte-action-tache"><span class="pv-etat ${classeT}">${h(etatT)}</span>${(c.serveurs || []).length ? ` <a href="#serveur/${encodeURIComponent(c.serveurs[0])}">${t("Follow this task on the server's page")}</a>` : ""}${c.etat_tache === "attente_accord" ? ` <a href="#approbations">${t("Accept or refuse its plan on the Approvals page")}</a>` : ""}</div>${c.bilan && tacheFinie({ etat: c.etat_tache }) ? `<div class="petit">${mdChat(c.bilan)}</div>` : ""}`; // its report once it is over: a session's text before the verification is not the outcome
  const equipe = ["agent", "mcp", "attribuer"].includes(ty) ? champsEquipeHub(c, [...new Set([...(c.projets || []), ...projets.filter((n) => n && n !== c.projet)])]) : null;
  const titre = ty === "demande" ? `<label class="champ"><span>${t("Title")}</span><input type="text" data-cact="titre" value="${v(c.titre)}"></label>` : "";
  const permission = c.permission ? `<div class="petit${c.permission === "ignorer" ? " attention" : ""}">${t("{0}: {1}", [t("Permissions"), h(titrePermission(c.permission))])}</div>` : "";
  const texte = ty === "pilote" || equipe ? "" : `<label class="champ"><span>${t("Text")}</span><textarea data-cact="texte" rows="5">${v(c.texte)}</textarea></label>`;
  // M315 (S20): a card refused with an error is to be edited first (Edit is its main button, when it has one); a decided card is folded
  const aCorriger = !!c.erreur && ty !== "attribuer" && ty !== "mission";
  const decide = c.etat ? `<div class="${c.etat === "lancee" ? "ok" : "muet"} petit" role="status">${c.etat === "lancee" ? (ic("ok") + " ") + t("Launched") : (ic("croix") + " ") + t("Refused")}${c.resultat ? " — " + h(t(c.resultat, (c.args || []).map((x) => t(x)))) : ""}${(c.args || []).includes(SANS_CLAUDE) ? ` <a href="#claude">${t("Open Settings › Claude")}</a>` : ""}</div>${tache}`
    : `${c.erreur ? `<div class="attention petit" role="alert">${h(t(c.erreur))}</div>` : ""}
      ${equipe ? equipe.vue : ""}<div class="carte-action-champs" hidden>${equipe ? equipe.champs : champs + titre + texte}</div>
      <div class="ligne m0 mt-1">${ty === "mission" ? "" : `<button type="button" class="btn btn-petit${aCorriger ? "" : " btn-primaire"}" data-cact-decision="lancer" data-index="${i}">${t("Launch")}</button>`}
        ${ty === "attribuer" || ty === "mission" ? "" : `<button type="button" class="btn btn-petit${aCorriger ? " btn-primaire" : ""}" data-cact-modifier aria-expanded="false">${t("Edit")}</button>`}
        <button type="button" class="btn btn-petit" data-cact-decision="refuser" data-index="${i}">${t("Refuse")}</button></div>`;
  return `<div class="chat-msg chat-claude"><div class="chat-bulle chat-note carte-action" data-carte-action="${i}" data-type="${v(ty)}" ${ty === "attribuer" ? `data-element="${v(c.element)}" data-nom="${v(c.nom)}"` : ""}>
    ${c.etat ? `<details><summary><b>${h(t(c.quoi || "Action"))}</b></summary>` : `<div class="muet petit">${t("Action proposed: nothing runs before you launch it")}</div>
    <div><b>${h(t(c.quoi || "Action"))}</b></div>`}
    <div class="petit">${t("{0}: {1}", [t("On"), `<code class="croit">${v(c.sur)}</code>`])}</div>
    ${c.titre ? `<div><b>${v(c.titre)}</b></div>` : ""}${c.texte ? `<div class="petit">${mdChat(c.texte)}</div>` : ""}${permission}
    <ul class="petit m0">${(c.acces || []).map((a) => `<li>${h(t(a))}</li>`).join("")}</ul>
    ${c.etat ? "</details>" : ""}${decide}</div></div>`;
}
document.addEventListener("click", async (ev) => {
  const m = ev.target.closest("[data-cact-modifier]");
  if (m) {
    const carte = m.closest("[data-carte-action]"), z = carte.querySelector(".carte-action-champs");
    z.hidden = !z.hidden; m.setAttribute("aria-expanded", String(!z.hidden));
    if (!z.hidden) { const f = z.querySelector("input, select, textarea"); if (f) f.focus(); }
    return;
  }
  const b = ev.target.closest("[data-cact-decision]"); if (!b) return;
  const carte = b.closest("[data-carte-action]"), a = { type: carte.dataset.type };
  carte.querySelectorAll("[data-cact]").forEach((x) => { a[x.dataset.cact] = x.type === "checkbox" ? x.checked : x.value; });
  if (carte.querySelector(".carte-action-projets")) a.projets = [...carte.querySelectorAll("[data-cact-projet]:checked")].map((x) => x.value);
  if (a.type === "attribuer") { a.element = carte.dataset.element; a.nom = carte.dataset.nom; }
  let preuve = {};
  if (a.type === "projet") preuve = { empreinte: etat.hubChat.actions[+carte.dataset.carteAction].empreinte }; // a mission refused from the thread
  else if (a.type === "serveur") preuve = { empreinte: etat.hubChat.actions[+carte.dataset.carteAction].empreinte }; // M296: the card read
  if (preuve.empreinte && b.dataset.cactDecision === "lancer" && a.permission === "ignorer") {
    const p = await confirmerIgnorer(t(a.type === "serveur" ? "This task will act without asking you, dangerous commands included. Choose it only for servers you can rebuild." : "This project will act on its servers without asking you, dangerous commands and production deployments included. Choose it only for servers you can rebuild."));
    if (!p) return;
    preuve = { ...preuve, confirmer: true, ...p };
  }
  b.disabled = true;
  const r = await action(api("hub/chat/action", "POST", { index: Number(b.dataset.index), decision: b.dataset.cactDecision, action: a, ...preuve }).then((x) => ({ ...x, args: (x.args || []).map((y) => t(y)) }))); // an argument may be a message key (the pilot's start)
  b.disabled = false;
  if (r) majHubChat(true);
});
// a server set as a Windows program asks its own confirmation, shown as soon as the box is ticked
document.addEventListener("change", (ev) => {
  if (ev.target.dataset?.cact !== "windows") return;
  const z = ev.target.closest("[data-carte-action]")?.querySelector("[data-cact-confirme]");
  if (z) { z.hidden = !ev.target.checked; if (!ev.target.checked) z.querySelector("input").checked = false; }
});
const POUVOIRS_HUB = [["internet", "Internet", "Searches and reads the web when a message needs it.", "globe"],
  ["ecriture", "Writing", "Changes files, only in the folders you point to it with read and write, never elsewhere.", "crayon"]];
// what the assistant can do now, in plain words under the field (the powers and the folders change it)
function capacitesHub(pv) {
  const n = (pv.dossiers || []).length, ecrit = pv.ecriture && (pv.dossiers || []).some((d) => d.ecriture);
  return [t("Reads your messages and the attached files, and answers."),
    n ? tn(n, "Reads 1 folder of your computer.", "Reads {0} folders of your computer.", [n]) : t("Sees no file of your computer."),
    pv.internet ? t("Searches the web.") : "", ecrit ? t("Changes files in the folders set to “read and write”.") : "",
    pv.ecriture && !ecrit ? t("Writing is on, but no folder is set to “read and write”: it changes nothing.") : "",
    t("To act, it proposes a card you launch.")].filter(Boolean).join(" ");
}
// M196: the folders pointed (checked by the server, hub_chat_dossiers.go), each read only or read and write
function listeDossiersHub(pv) {
  const l = pv.dossiers || [];
  return l.length ? l.map((d, i) => `<li><code class="croit">${h(d.chemin)}</code>
    <select data-dossier-acces="${i}" aria-label="${h(t("Access to {0}", [d.chemin]))}"><option value="">${t("Read only")}</option><option value="1" ${d.ecriture ? "selected" : ""}>${t("Read and write")}</option></select>
    <button type="button" class="btn-lien" data-dossier-retirer="${i}" title="${h(t("Remove"))}" aria-label="${h(t("Remove {0}", [d.chemin]))}">${ic("croix")}</button></li>`).join("")
    : `<li class="muet petit">${t("No folder: the assistant sees no file of your computer.")}</li>`;
}
// the field's bar, always in sight: attach, the two powers (on: lit), the folders (their count opens their list), Send
// the sentence under a chat's field (what the assistant can do right now) folds into an "i" of its bar: in sight
// while the conversation is empty; a sent message means it was read, and it is seen going into the i; a changed
// power shows it again for a few seconds; the i shows or hides it. hc: the home's, ct: a project's chat
const CAPACITES = { hc: "hub-capacites", ct: "chat-mode" }, CAP_DUREE = 6000, cap = { repli: {}, minuteur: {} };
const capRepliee = (id, plein) => cap.repli[id] ?? !!plein;
const boutonCapacites = (id, plein) => { const nom = t(id === "hc" ? "What the assistant can do" : "What the chat can do");
  return `<button type="button" class="option-chat capacites-i" data-capacites="${id}" aria-controls="${CAPACITES[id]}" aria-expanded="${!capRepliee(id, plein)}" title="${h(nom)}" aria-label="${h(nom)}">${ic("info")}</button>`; };
function replierCapacites(id, oui) {
  clearTimeout(cap.minuteur[id]); cap.repli[id] = oui;
  const p = document.getElementById(CAPACITES[id]), i = document.querySelector(`[data-capacites="${id}"]`);
  i?.setAttribute("aria-expanded", String(!oui));
  if (!p) return;
  if (!oui) { p.classList.remove("repliee"); p.style.cssText = ""; return; }
  if (p.classList.contains("repliee") || p.style.opacity === "0") return;
  if (!i || !i.offsetParent || !p.offsetParent || matchMedia("(prefers-reduced-motion: reduce)").matches) { p.classList.add("repliee"); return; }
  const a = p.getBoundingClientRect(), b = i.getBoundingClientRect();
  p.style.transformOrigin = "0 0"; p.style.transition = "transform .45s ease-in, opacity .45s ease-in";
  p.style.transform = `translate(${b.left + b.width / 2 - a.left}px, ${b.top + b.height / 2 - a.top}px) scale(.05)`; p.style.opacity = "0";
  setTimeout(() => {
    if (!cap.repli[id]) return; // shown again meanwhile
    p.classList.add("repliee"); p.style.cssText = ""; i.classList.add("recoit"); setTimeout(() => i.classList.remove("recoit"), 700);
  }, 460);
}
function montrerCapacites(id) { replierCapacites(id, false); cap.minuteur[id] = setTimeout(() => replierCapacites(id, true), CAP_DUREE); }
// before the owner acted: folded as soon as the conversation has messages (no motion: nothing was just read)
function defautCapacites(id, plein) {
  if (cap.repli[id] !== undefined) return;
  document.getElementById(CAPACITES[id])?.classList.toggle("repliee", !!plein);
  document.querySelector(`[data-capacites="${id}"]`)?.setAttribute("aria-expanded", String(!plein));
}
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-capacites]"); if (!b) return;
  const id = b.dataset.capacites; replierCapacites(id, !document.getElementById(CAPACITES[id])?.classList.contains("repliee"));
});
function pouvoirsHub(pv, enCours) {
  return `<div class="hub-pouvoirs" id="hub-pouvoirs">
    <div class="composeur-barre" role="group" aria-label="${h(t("What the assistant can do"))}">
      <button type="button" class="option-chat" data-choisir-pieces="hc" title="${h(t("Images, PDF and text files, 20 MB at most each; you can also drop or paste them"))}">${ic("trombone")}<span>${t("Files")}</span></button>
      ${POUVOIRS_HUB.map(([k, n, aide, i]) => `<label class="option-chat" title="${h(t(aide))}"><input type="checkbox" data-pouvoir="${k}" ${pv[k] ? "checked" : ""}>${ic(i)}<span>${t(n)}</span></label>`).join("")}
      <button type="button" class="option-chat" id="hub-dossiers-ouvrir" aria-expanded="false" aria-controls="hub-dossiers" title="${h(t("The folders of your computer the assistant may read"))}">${ic("dossier")}<span>${t("Folders")}</span><span class="option-nb" id="hub-dossiers-nb">${(pv.dossiers || []).length}</span></button>
      ${boutonCapacites("hc", ((etat.hubChat || {}).messages || []).length)}
      <span class="espace"></span>
      <button type="button" class="btn" id="hub-chat-stop" ${enCours ? "" : "hidden"}>${t("Stop")}</button>
      <button type="submit" class="btn btn-primaire" id="hub-chat-envoyer" ${enCours ? "hidden" : ""}>${t("Send")} ${ic("droite")}</button>
    </div>
    <div class="hub-dossiers" id="hub-dossiers" hidden><div class="ligne m0"><strong>${t("Folders")}</strong><span class="espace"></span><button type="button" class="btn btn-petit" id="hub-dossier-ajouter">${t("Add a folder…")}</button></div>
      <p class="petit muet m0" id="pv-aide-dossiers">${t("The assistant reads only the folders you point here; with Writing on, it changes files only in those set to “read and write”. Drop a folder here to add it.")}</p>
      <ul class="hub-dossiers-liste" id="hub-dossiers-liste" aria-describedby="pv-aide-dossiers">${listeDossiersHub(pv)}</ul></div>
  </div>`;
}
async function changerPouvoirs(change) {
  await action(api("hub/chat/pouvoirs", "POST", { ...((etat.hubChat || {}).pouvoirs || {}), ...change }), "");
  await majHubChat(true);
  montrerCapacites("hc");
}
// on a phone, a conversation can take the whole screen (and give it back): the home's (hc, its tiles stay under
// it) and a project's chat (ct); [its box, its button's id]
const PLEIN = { hc: ["#accueil-form", "hub-chat-plein"], ct: [".chat-projet", "chat-plein"] };
const enPlein = (id) => !!(etat.plein || {})[id];
const boutonPlein = (id) => { const oui = enPlein(id), lib = h(t(oui ? "Exit full screen" : "Full screen"));
  return `<button type="button" class="btn btn-petit tel-seul" id="${PLEIN[id][1]}" data-plein="${id}" aria-pressed="${oui}" title="${lib}" aria-label="${lib}">${ic(oui ? "croix" : "agrandir")}</button>`; };
function basculerPlein(id, oui) {
  etat.plein = { ...etat.plein, [id]: oui };
  const f = $(PLEIN[id][0]); if (!f) return;
  f.classList.toggle("plein", oui);
  const b = document.getElementById(PLEIN[id][1]); if (!b) return;
  b.outerHTML = boutonPlein(id);
  document.getElementById(PLEIN[id][1]).focus();
  const fil = f.querySelector(".chat-fil"); if (fil) filAuBout(fil);
}
// a conversation shown at its last message; a new or empty one at its top: its welcome and Athanor's mark in sight (a
// phone's thread is shorter than the welcome)
function filAuBout(fil) { fil.scrollTop = fil.querySelector(".chat-accueil-vide") ? 0 : fil.scrollHeight; }
document.addEventListener("click", (ev) => { const b = ev.target.closest("[data-plein]"); if (b) basculerPlein(b.dataset.plein, !enPlein(b.dataset.plein)); });
document.addEventListener("keydown", (ev) => {
  const id = { accueil: "hc", chat: "ct" }[etat.page];
  if (ev.key === "Escape" && id && enPlein(id) && !document.querySelector(".dialogue:not([hidden]), .liste-mentions:not([hidden]), #modele-menu")) basculerPlein(id, false);
});
// a folder from the system's dialog (or Athanor's picker); a dropped folder: the page cannot see its path, the
// dialog opens to confirm it
async function ajouterDossierHub(nomGlisse) {
  const titre = nomGlisse ? t("Choose the folder {0} to confirm it", [nomGlisse]) : t("Choose a folder for the assistant");
  let r = null;
  if (!(etat.vue || {}).distant) r = await api("dossiers/choisir", "POST", { depart: "", titre }).catch((e) => { toast(e.message, "erreur"); return { annule: true }; });
  if (!r || r.indisponible) r = await selecteurDossier("", titre);
  if (!r || !r.chemin) return;
  changerPouvoirs({ dossiers: [...(((etat.hubChat || {}).pouvoirs || {}).dossiers || []), { chemin: r.chemin, ecriture: false }] });
}
// attached files of the home conversation: images, PDF and text, 20 MB at most each (hub_chat_dossiers.go)
const TYPES_PIECE_HUB = /\.(png|jpe?g|gif|webp|pdf|txt|md|csv|tsv|json|ya?ml|xml|toml|ini|log|html|css|js|ts|go|py|sql)$/i, TAILLE_PIECE_HUB = 20 * 1024 * 1024;
function ajouterPiecesHub(fichiers) {
  const l = etat.pieces.hc = etat.pieces.hc || [];
  for (const f of fichiers) {
    if (!TYPES_PIECE_HUB.test(f.name)) { toast(t("{0}: this type of file is not accepted (images, PDF and text files only).", [f.name]), "erreur"); continue; }
    if (f.size > TAILLE_PIECE_HUB) { toast(t("{0} is too large (20 MB at most).", [f.name]), "erreur"); continue; }
    if (!l.some((x) => x.name === f.name && x.size === f.size)) l.push(f);
  }
  const ul = $("#hc-liste"); if (ul) ul.innerHTML = listePieces("hc");
}
async function majHubChat(force) {
  if (etat.page !== "accueil") return;
  const d = await api("hub/chat").catch(() => null); if (!d || etat.page !== "accueil") return;
  etat.hubChat = d;
  clearTimeout(minuterieHubChat);
  if (d.en_cours) minuterieHubChat = setTimeout(() => majHubChat(false), 1500);
  const sig = JSON.stringify([d.messages.length, d.en_cours, d.partiel, d.pouvoirs, d.actions]);
  if (!force && sig === etat.hubChatSig) return;
  etat.hubChatSig = sig;
  const fil = $("#hub-chat-fil"); if (!fil) return;
  const enBas = auBas(fil);
  // a card's button or field keeps the keyboard focus across a refresh of the thread; an empty one in sight stays (its mark is not drawn again)
  if ((d.messages || []).length || d.en_cours || !fil.querySelector(".chat-accueil-vide")) garderFocus(fil, () => { fil.innerHTML = filHub(d); });
  $("#hub-chat-envoyer").classList.toggle("btn-primaire", !fil.querySelector(".btn-primaire")); // one main action: a waiting card's Launch, else Send (M318)
  if (enBas || force) filAuBout(fil);
  majBoutonBas(fil);
  const pv = d.pouvoirs || {};
  document.querySelectorAll("[data-pouvoir]").forEach((c) => { c.checked = !!pv[c.dataset.pouvoir]; });
  const r = $("#hub-pouvoirs-resume"); if (r) r.textContent = capacitesHub(pv);
  defautCapacites("hc", (d.messages || []).length);
  const nb = $("#hub-dossiers-nb"); if (nb) nb.textContent = (pv.dossiers || []).length;
  const nv = $("#hub-chat-nouveau"); if (nv) nv.hidden = !(d.messages || []).length;
  const ld = $("#hub-dossiers-liste"); if (ld) ld.innerHTML = listeDossiersHub(pv);
  const b = $("#hub-chat-envoyer"), st = $("#hub-chat-stop");
  if (b) b.hidden = !!d.en_cours;
  if (st) st.hidden = !d.en_cours;
}
async function envoyerPieceHub(f) {
  const r = await fetch("api/hub/chat/piece", { method: "POST", headers: { "X-Athanor": CSRF, "X-Nom-Fichier": encodeURIComponent(f.name) }, body: f });
  const d = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(d.erreur_key ? t(d.erreur_key, d.args || []) : t("Error {0}", [r.status]));
  return d;
}
async function envoyerHubChat() {
  const champ = $("#accueil-texte"); if (!champ || etat.hubChatEnvoi) return;
  const texte = champ.value.trim(), ments = etat.accueilMentions || [], fichiers = etat.pieces.hc || [];
  if (!texte && !fichiers.length) return;
  etat.hubChatEnvoi = true; // a double Enter sends once
  const message = texte; // the chips go typed (type + id): the Go adds them, never by name
  const pieces = []; // the files first, then the message that names them; one that fails stops the sending
  for (const f of fichiers) {
    try { pieces.push((await envoyerPieceHub(f)).chemin); } catch (e) { toast(t("{0} could not be attached: {1}", [f.name, e.message]), "erreur"); etat.hubChatEnvoi = false; return; }
  }
  const r = await action(api("hub/chat", "POST", { message, ...(pieces.length && { pieces }), ...(ments.length && { mentions: ments.map((m) => ({ type: m.type, ref: m.ref })) }) }), "").finally(() => { etat.hubChatEnvoi = false; });
  if (!r) return;
  etat.accueilTexte = ""; etat.accueilMentions = []; champ.value = ""; champ.style.height = ""; majMentions();
  etat.pieces.hc = []; const ul = $("#hc-liste"); if (ul) ul.innerHTML = "";
  replierCapacites("hc", true);
  majHubChat(true);
}
document.addEventListener("keydown", (ev) => {
  // Enter sends (Shift+Enter: a new line; on a phone Enter is a new line); with the mentions list open, it chooses
  if (ev.target.id !== "accueil-texte" || ev.defaultPrevented || etat.mentionListe || tactile()) return;
  entreeEnvoie(ev, envoyerHubChat);
});
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("#hub-chat-aide, #hub-chat-stop, #hub-chat-nouveau, #hub-dossier-ajouter, [data-dossier-retirer], #hub-dossiers-ouvrir, [data-exemple]"); if (!b) return;
  if (b.id === "hub-chat-aide") return lancerTourChat();
  if (b.id === "hub-dossiers-ouvrir") { const p = $("#hub-dossiers"); p.hidden = !p.hidden; b.setAttribute("aria-expanded", String(!p.hidden)); return; }
  if (b.dataset.exemple) { // an example fills the field (an ending @ opens the list of projects), never sends
    const c = b.closest(".chat, .accueil-chat")?.querySelector("textarea.composeur-champ"); if (!c) return; // the home's field or a project chat's
    c.value = etat.accueilTexte = b.dataset.exemple; c.focus(); c.setSelectionRange(c.value.length, c.value.length);
    return c.dispatchEvent(new Event("input", { bubbles: true }));
  }
  if (b.id === "hub-dossier-ajouter") return ajouterDossierHub();
  if (b.dataset.dossierRetirer) return changerPouvoirs({ dossiers: (etat.hubChat.pouvoirs.dossiers || []).filter((x, i) => i !== +b.dataset.dossierRetirer) });
  if (b.id === "hub-chat-stop") { await action(api("hub/chat/arreter", "POST")); return majHubChat(true); }
  if (await confirmer(t("Start a new conversation? The assistant forgets this one, and its powers are switched off."), { ok: t("New conversation") })) { await action(api("hub/chat/effacer", "POST")); delete cap.repli.hc; majHubChat(true); }
});
document.addEventListener("change", async (ev) => {
  if (ev.target.matches("#hub-pouvoirs [data-dossier-acces]")) return changerPouvoirs({ dossiers: (etat.hubChat.pouvoirs.dossiers || []).map((x, i) => i === +ev.target.dataset.dossierAcces ? { ...x, ecriture: !!ev.target.value } : x) });
  if (ev.target.matches("#hub-pouvoirs [data-pouvoir]")) changerPouvoirs({ [ev.target.dataset.pouvoir]: ev.target.checked });
});
document.addEventListener("input", (ev) => { if (ev.target.id === "accueil-texte") etat.accueilTexte = ev.target.value; if (LISTES_MENTIONS[ev.target.id]) chercherMentions(ev.target); });

// Today (3.3.4): the pilot's phases since midnight on one bar (each colour its time), and on a click each
// change with its hour and its reason (pourquoi.go)
const CLASSES_JOURNEE = { travail: "travaille", entre_cycles: "travaille", demarrage: "travaille", attente: "travaille", quota: "quota", budget: "quota", attente_vous: "vous", erreur: "erreur", connexion: "erreur" };
const LEGENDE_JOURNEE = [["travaille", "working"], ["quota", "quota"], ["vous", "your answer"], ["erreur", "errors"], ["arret", "stopped"]];
const PHRASES_JOURNEE = { travail: "Claude is working", entre_cycles: "Between two cycles", demarrage: "Starting", attente: "Waiting", quota: "Usage limit reached, Claude is waiting", budget: "API budget or credit used up, Claude is waiting", attente_vous: "Claude is waiting for you", erreur: "Error, retry scheduled", connexion: "Connection problem", arrete: "Pilot stopped", termine: "Project finished" };
function blocJournee(l) {
  if (!(l || []).length) return "";
  const lang = document.documentElement.lang || "en", heure = (ms) => new Date(ms).toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" });
  const duree = (m) => m >= 60 ? t("{0} h {1} min", [Math.floor(m / 60), String(m % 60).padStart(2, "0")]) : t("{0} min", [m]);
  const minuit = new Date(l[0].debut.slice(0, 10) + "T00:00:00").getTime(), fin = Math.max(Date.now(), minuit + 60000), total = fin - minuit;
  const segs = l.map((x, i) => ({ ...x, a: new Date(x.debut).getTime(), b: i + 1 < l.length ? new Date(l[i + 1].debut).getTime() : fin, classe: CLASSES_JOURNEE[x.phase] || "arret" })).filter((s) => s.b > s.a);
  const phrase = (s) => [t(PHRASES_JOURNEE[s.phase] || s.phase), s.raison ? texteMessage(s.raison) : ""].filter(Boolean).join(" · ");
  const temps = {};
  for (const s of segs) temps[s.classe] = (temps[s.classe] || 0) + (s.b - s.a);
  const barre = segs.map((s) => `<i class="j-${s.classe}" style="left:${((s.a - minuit) / total) * 100}%;width:${((s.b - s.a) / total) * 100}%" title="${h(heure(s.a) + " · " + phrase(s))}"></i>`).join("");
  const legende = LEGENDE_JOURNEE.filter(([c]) => temps[c]).map(([c, lib]) => `<span><i class="j-${c}"></i>${t(lib)} ${duree(Math.round(temps[c] / 60000))}</span>`).join("");
  return `<div class="bloc journee"><h2>${t("Today")}</h2>
    <div class="journee-frise" role="img" aria-label="${h(t("The pilot today, phase after phase"))}">${barre}</div>
    <div class="journee-heures muet petit"><span>${heure(minuit)}</span><span>${t("now")} (${heure(fin)})</span></div>
    <div class="journee-legende petit">${legende}</div>
    <details class="plus-options"${ouvertIci("journee") ? " open" : ""} id="journee"><summary>${t("The detail")}</summary>
      <ul class="journee-detail petit">${segs.map((s) => `<li><span class="muet">${heure(s.a)}</span> ${h(phrase(s))}</li>`).join("")}</ul></details></div>`;
}
pages.suivi = async () => {
  const v = etat.vue; if (!v) return "";
  // a computer joining a team from a new folder: the switch is there before any request (the team's comes)
  if (!v.kit_installe || !v.projet || v.demande_vide) return rendreGuide(v) + (v.kit_installe && v.projet ? rendreBlocPCs(pcsDuProjet(v.projet.nom)) : "");
  const e = v.etat || {};
  const plan = v.plan || [];
  const faits = plan.filter((j) => j.fait).length;
  const stats = v.stats || [];
  const somme = (k) => stats.reduce((a, s) => a + (Number(s[k]) || 0), 0);
  const cache = somme("cache_lu"), plein = somme("entree_tokens") + somme("cache_ecrit");
  const ratio = cache + plein ? Math.round((cache / (cache + plein)) * 100) : 0;
  const g = v.gains;
  return `${v.pour_vous ? `<a class="bloc pv-bandeau" href="#pourvous"><strong>${t("Claude needs you")}</strong> · ${tn(v.pour_vous, "1 task on the For you page", "{0} tasks on the For you page", [v.pour_vous])} →</a>` : ""}
  <div class="grille grille-2">
    <div class="colonne"><div class="bloc"><h2>${t("Right now")}</h2>
      ${v.actif && v.pilote_ancien ? `<p class="muet petit">${v.version_pilote
        ? t("Athanor {0} is installed and the app already uses it. This pilot keeps running on {1}, the version it started with, until it is started again: it then moves to {0} by itself (to do it now: Stop after cycle, then Start). Nothing to do, nothing is lost.", [h(v.version), h(v.version_pilote)])
        : t("Athanor {0} is installed and the app already uses it. This pilot keeps running on the version it started with until it is started again: it then moves to {0} by itself (to do it now: Stop after cycle, then Start). Nothing to do, nothing is lost.", [h(v.version)])}</p>` : ""}
      <dl class="fiche">
        <dt>${t("Milestone")}</dt><dd>${e.jalon_en_cours ? `<b>${md(titreJalon(e.jalon_en_cours))}</b>${(() => { const j = plan.find((x) => x.titre === titreJalon(e.jalon_en_cours)); return j && j.detail ? `<div class="muet petit jalon-resume${etat.ouverts.has("jalon-resume") ? " deplie" : ""}" tabindex="0" role="button" aria-expanded="${etat.ouverts.has("jalon-resume")}" title="${h(t("See all"))}">${md(j.detail)}</div>` : ""; })()}` : "—"}</dd>
        <dt>${t("Last commit, this computer")}</dt><dd class="muet">${h(e.dernier_commit || "—")}</dd>
        ${ligneGitHubSuivi(v.github, e.dernier_commit)}
        ${v.relais && !(v.jalons_deploiement || []).length ? `<dt>${t("Deployment")}</dt><dd class="relais-suivi">${ligneRelais(v.relais)}</dd>` : ""}
        ${e.reprise_prevue ? `<dt>${t("Resumes")}</dt><dd class="quota">${h(e.reprise_prevue)}</dd>` : ""}
        <dt>${t("Queued requests")}</dt><dd>${v.attente || 0}</dd>
        <dt>${t("Updated")}</dt><dd class="muet petit">${h(heureMaj(e.maj))}</dd>
      </dl>
      <div class="ligne mt-2">
        <button class="btn btn-petit" data-ouvrir="projet">${t("Open the project's folder")}</button>
      </div>
      <details class="plus-options"><summary>${t("More options")}</summary><div class="ligne m0">
        <button class="btn btn-petit" data-ouvrir="atelier">${t("Workshop (.athanor)")}</button>
        <button class="btn btn-petit" data-ouvrir="deliverable">${t("Deliverable")}</button></div></details>
    </div>
    ${blocJournee(v.journee)}
    ${blocJalonsDeploiement(v.jalons_deploiement)}
    ${(v.quotas_connexions || []).length ? rendreQuotasConnexions(v.quotas_connexions) + (v.depense ? rendreDepense(v.depense) : "") : v.depense ? rendreDepense(v.depense) : rendreQuota(v.quota, v.quota_arret, undefined, v.quota_arret_cx)}</div>
    <div class="colonne colonne-plan"><div class="bloc bloc-plan"><div class="bloc-tete"><h2>${t("Project plan")}</h2>${plan.length ? boutonDefil("plan") : ""}</div>
      ${plan.length ? `<div class="barre"><i style="width:${(faits / plan.length) * 100}%"></i></div><div class="muet petit">${texteEtape(v.projet)}${t("{0} / {1} milestones done", [faits, plan.length])}</div>
      <ul class="plan">${listePlan(plan, false)}</ul>`
        : `<div class="vide">${t("No plan yet: Claude writes it during the first cycle (framing).")}</div>`}
    </div></div>
  </div>
  ${rendreBlocPCs(pcsDuProjet(v.projet.nom))}
  ${(pcsDuProjet(v.projet.nom) || {}).actif ? blocDirect(v.projet.nom) : ""}
  ${rendreAvancement(stats, plan, faits, v.actif)}
  <details class="bloc plus-options" id="conso"${ouvertIci("conso") ? " open" : ""}><summary>${t("Usage")}</summary>
    ${stats.length ? `<div class="chiffres">
      <div class="chiffre"><b>${stats.filter((s) => !String(s.cycle).includes("·")).length}</b><span>${t("cycles")}</span></div>
      <div class="chiffre"><b>${(() => { const m = Math.round(somme("minutes")); return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")}`; })()}</b><span>${t("of work")}</span></div>
      <div class="chiffre"><b>${somme("tours")}</b><span>${t("turns")}</span></div>
      <div class="chiffre" title="${h(t("at list price (your subscription quota pays)"))}"><b>${stats.some((s) => s.estime) ? "≈ " : ""}${somme("cout_usd").toFixed(2)} $</b><span>${t("at list price")}</span></div>
      <div class="chiffre" title="${h(t("Claude's own prompt cache (Anthropic's, always on), over all the cycles: not a saving of an Athanor option. At list prices a token read again from the cache costs a tenth, one written to it 1.25 times: what Claude reads cost this much less than without the cache."))}"><b>${ratio} %</b><span>${t("read from Claude's own cache")}${g && g.cache_pct > 0 ? `<em class="cache-claude muet">${t("reading −{0} %", [g.cache_pct])}</em>` : ""}</span></div>
      ${g && g.rtk_entree > 0 ? `<div class="chiffre" title="${h(t("Measured by RTK: the tokens of the command outputs (git, ls, grep, tests…) it did not pass on to Claude."))}"><b>${fmtTokens(g.rtk_economise)}</b><span>${t("tokens spared by RTK")}<em class="gain">${t("−{0} % of the command outputs", [g.rtk_pct])}</em></span></div>` : ""}
      <div class="chiffre" title="${h(t("What Claude read at each turn: the whole conversation of the cycle again (the code, the plan, the tools' results), mostly from its cache. Most of the cost is there: what Claude writes is a small part."))}"><b>${fmtTokens(somme("entree_tokens") + somme("cache_lu") + somme("cache_ecrit"))}</b><span>${t("tokens read")}</span></div>
      <div class="chiffre" title="${h(t("What Claude wrote: its answers, the code, the tools it called. Each token written costs more than one read, but there are far fewer of them."))}"><b>${fmtTokens(somme("sortie_tokens"))}</b><span>${t("tokens produced")}</span></div>
      <div class="chiffre"><b>${fmtTokens(somme("contexte_max") / stats.length)}</b><span>${t("average peak context")}</span></div>
      ${(() => { const a = stats.filter((s) => s.seuil_relais_k > 0); return a.length ? `<div class="chiffre" title="${h(t("RELAY_CONTEXT_K=auto: the context past which a fresh session takes the milestone over, chosen for this project at each cycle from its own milestones."))}"><b>${fmtTokens(a.reduce((x, s) => x + s.seuil_relais_k, 0) / a.length * 1000)}</b><span>${t("relay threshold (auto), on average")}</span></div>` : ""; })()}
    </div>
    ${lignesGains(g)}
    <div class="tableau mt-2"><table class="tab"><thead><tr><th>${t("Cycle")}</th><th>${t("Time")}</th><th>${t("Model")}</th><th>${t("State")}</th><th>${t("Minutes")}</th><th>${t("Turns")}</th><th>${t("Cost $")}</th><th>${t("Peak context")}</th></tr></thead><tbody>
    ${stats.slice(etat.ouverts.has("stats:tous") ? -200 : -5).reverse().map((s) => `<tr><td>${s.cycle}</td><td>${h((s.horodatage || "").slice(11, 16))}</td><td>${h(s.template)}</td><td class="${h(s.etat)}">${h(s.etat)}</td><td>${Math.round(s.minutes)}</td><td>${s.tours}</td><td${s.estime ? ` title="${h(t("≈: estimated from the turns of the lead and its sub-agents (cycle closed by the pilot); ?: price of this model not learned yet"))}"` : ""}>${s.estime && !Number(s.cout_usd) && s.tours ? "?" : (s.estime ? "≈ " : "") + Number(s.cout_usd).toFixed(2)}</td><td>${fmtTokens(s.contexte_max)}</td></tr>`).join("")}
    </tbody></table></div>
    ${stats.length > 5 ? `<button type="button" class="btn btn-petit mt-1" data-stats-tous>${etat.ouverts.has("stats:tous") ? t("Last 5 cycles only") : t("All {0} cycles", [stats.length])}</button>` : ""}` : `<div class="vide">${t("Numbers appear at the end of the first cycle.")}</div>`}
  </details>`;
};

// M136: the project's deployment after a milestone or the delivery (relais_jalon.go)
// the project's work on its servers, drawn as its code milestones are (Suivi): prepared, first deployment, each version, the next one
const ETATS_JALON_DEP = { fait: ["ok", "coche"], en_cours: ["lecture", "en-cours"], echec: ["croix", "echec"], a_faire: ["cercle", "a-faire"], revenu: ["retour", "coche"] };
function blocJalonsDeploiement(l, lien = true) { // lien false: in the Deployment tab itself
  if (!l || !l.length) return "";
  const faits = l.filter((j) => j.etat === "fait").length;
  return `<div class="bloc bloc-deploiement"><div class="bloc-tete"><h2>${t("Servers' plan")}</h2>${lien ? `<a class="petit" href="#deploiement">${t("Open the Deployment tab")}</a>` : ""}</div>
    <div class="barre"><i style="width:${(faits / l.length) * 100}%"></i></div><div class="muet petit">${t("{0} / {1} steps done", [faits, l.length])}</div>
    <ul class="plan">${l.map((j) => { const [icone, cls] = ETATS_JALON_DEP[j.etat] || ETATS_JALON_DEP.a_faire;
      return `<li class="${cls}${j.critere ? " jalon-critere" : ""}"><span class="jalon-ico">${ic(icone)}</span><div class="jalon-corps"><div class="jalon-titre">${h(t(j.titre, j.args || []))}</div>${j.detail ? `<div class="muet petit">${h(j.message ? texteMessage(j.message) : t(j.detail))}</div>` : ""}${j.date ? `<div class="muet petit">${h(dateLisible(j.date))}</div>` : ""}</div></li>`; }).join("")}</ul></div>`;
}
function ligneRelais(r, lien = true) { // lien false: in the Deployment tab itself (M293)
  // M284: no deployment method yet is an information, never a failure (its button is in the Deployment tab)
  const onglet = lien ? ` <a class="petit" href="#deploiement">${t("Open the Deployment tab")}</a>` : "";
  if (r.etat === "a_preparer") return `<span class="badge">${h(t("First deployment to prepare"))}</span>${onglet}`;
  // held by the owner's pause or stop: neither "in progress" nor "waiting for GitHub" would be true
  const [icone, etiquette] = r.pause && (r.etat === "preparation" || r.etat === "attente") ? ["attente", "On hold until Start"] : r.etat === "preparation" ? ["attente", "First deployment in progress"] : r.etat === "attente" ? ["attente", "Waiting for the milestone's commit on GitHub"] : r.etat === "ailleurs" ? ["attente", "Not deployed at this address yet"] : r.etat === "lance" ? ETATS_DEPLOI.en_cours : ETATS_DEPLOI[r.etat] || ["", r.etat];
  return `<span class="badge">${icone ? ic(icone) : ""} ${h(t(etiquette))}</span> <code>${h((r.commit || "").slice(0, 7))}</code> <span class="muet petit">${[r.jalon ? md(titrePlan(r.jalon)) : "", h(dateLisible(r.date))].filter(Boolean).join(" · ")}</span>${r.erreur ? `<div class="petit attention">${h(r.message ? texteMessage(r.message) : t(r.erreur))}</div>` : ""}${onglet}`;
}

// the installers of this system: on Windows, one per mode (choosing it also selects that mode)
function boutonsInstallation(v, primaire) {
  if (!v.windows) return `<button class="btn ${primaire ? "btn-primaire" : ""}" data-installer>${t("Install everything")}</button>`;
  return `<button class="btn ${primaire ? "btn-primaire" : ""}" data-installer-mode="${v.natif ? "natif" : "wsl"}">${t("Install everything")}</button>`;
}
// the systems of the Setup page: one tab per way Claude can run here, the current one marked
function modesSysteme(v) {
  if (v.windows) return [
    { id: "natif", nom: "Native Windows", actuel: !!v.natif,
      texte: "Claude runs directly on Windows: Git for Windows, jq, Python, Node.js and Claude Code for Windows. Nothing else to install, no WSL. No sandbox: Claude can read and change any file of your PC. For projects you trust." },
    { id: "wsl", nom: "WSL", actuel: !v.natif,
      texte: "Claude runs in WSL2 (the Linux built into Windows), in a sandbox: it only writes in the project. Installs Linux once (a window opens, Linux asks for a password once)." }];
  if (v.systeme === "darwin") return [{ id: "mac", nom: "macOS", actuel: true,
    texte: "Claude Code and Homebrew's packages, installed in a Terminal window (it asks for your password once). Claude works in macOS' own sandbox (Seatbelt): it only writes in the project." }];
  return [{ id: "linux", nom: "Linux", actuel: true,
    texte: "Claude Code, the system sandbox (bubblewrap) and the tools, in a terminal; it asks for your password once." }];
}

// --- the shortcut to the installed Athanor (raccourci.go): the downloaded file installs it, the shortcut opens it
etat.raccourci = null; etat.raccourciLu = false; etat.raccourciPlusTard = false; etat.raccourciErreur = "";
function raccourciConnu() {
  if (etat.raccourci || etat.raccourciLu || etat.raccourciErreur) return etat.raccourci; // after an error: only "Try again" asks again
  etat.raccourciLu = true; etat.raccourciErreur = "";
  api("raccourci").then((r) => {
    etat.raccourci = r;
    if (etat.assistant >= 0) rendreAssistant();
    const l = r.lancement;
    if (l && l.ancien) toast(t("The file you opened is Athanor {0}, older than the installed one ({1}): nothing was replaced, the installed Athanor opened.", [l.ancien, (etat.vue || {}).version || ""]), "ok");
    if (l && l.mis_a_jour) toast(t("Athanor updated from {0} to {1}.", [l.mis_a_jour, (etat.vue || {}).version || ""]), "ok");
    if (l && (l.repares || []).length) toast(t("Same version opened again: {0} damaged file(s) of the installed Athanor put back.", [l.repares.length]), "ok");
    if (!majBlocRaccourci() && etat.page === "suivi") rendrePage();
  }).catch((e) => { // said, with a button to ask again (never "loading" for ever)
    etat.raccourciErreur = (e && e.message) || String(e); etat.raccourciLu = false;
    if (etat.assistant >= 0) rendreAssistant();
    majBlocRaccourci();
  });
  return null;
}
// attenteRaccourci: while the shortcut's details are being read, or why they could not be
function attenteRaccourci() {
  if (!etat.raccourciErreur) return `<p class="muet petit">${t("Loading…")}</p>`;
  return `<p class="erreur petit">${h(t("The shortcut's details could not be read: {0}", [etat.raccourciErreur]))}</p><button class="btn" data-raccourci="relire">${t("Try again")}</button>`;
}
function nomRaccourci(f) { return String(f).split(/[\\/]/).pop(); }
// blocRaccourci: the folder (proposed: the Desktop, the Mac's Applications) and the button
// Settings' shortcut block filled in place: the rest of the page (a password being typed) is not rebuilt
function majBlocRaccourci() {
  const b = etat.page === "reglages" && $("#bloc-raccourci");
  if (b) b.innerHTML = blocRaccourci(etat.raccourci, true) || `<h2>${t("Shortcut")}</h2>${attenteRaccourci()}`;
  return !!b;
}
function blocRaccourci(r, titre, plus, champ = "rc-dossier") {
  if (!r) return "";
  const faits = r.raccourcis || [];
  const explication = r.systeme === "darwin" ? t("An Athanor.app that opens the installed Athanor: put it in Applications or on the Dock.")
    : r.systeme === "windows" ? t("An Athanor shortcut that opens the installed Athanor (the copy kept in Athanor's folder, which updates itself), also added to the Start menu: the downloaded file can then be deleted.")
    : t("A launcher that opens the installed Athanor (also added to the applications menu): the downloaded file can then be deleted.");
  return `${titre ? `<h2>${t("Shortcut")}</h2>` : ""}<p class="muet petit m0">${explication}</p>
    ${faits.map((f) => `<p class="ok petit m0 rc-fait">${ic("ok")} <code title="${h(f)}">${h(nomRaccourci(f))}</code> <span class="muet">${h(f.replace(/[\\/][^\\/]*$/, ""))}</span></p>`).join("")}
    <label class="champ mt-1"><span>${t("Folder of the shortcut")}</span>${champDossier(champ, r.defaut || "", "", false, t("Choose the shortcut's folder"))}</label>
    <div class="ligne mt-1"><button class="btn ${faits.length || champ === "rc-dossier" ? "" : "btn-primaire"}" data-raccourci="creer" data-champ="${champ}">${faits.length ? t("Make another shortcut") : t("Create the shortcut")}</button>${plus || ""}</div>`;
}
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-raccourci]"); if (!b) return;
  if (b.dataset.raccourci === "plus-tard") { etat.raccourciPlusTard = true; localStorage.setItem("athanor.raccourci.plus-tard", "1"); toast(t("The shortcut stays in Settings › Options.")); rendrePage(); return; }
  if (b.dataset.raccourci === "relire") { etat.raccourciErreur = ""; raccourciConnu(); if (etat.assistant >= 0) rendreAssistant(); else rendrePage(); return; }
  b.disabled = true;
  const r = await action(api("raccourci", "POST", { dossier: ($("#" + (b.dataset.champ || "rc-dossier")) || {}).value || "" }));
  b.disabled = false;
  if (r) { etat.raccourci = Object.assign({}, r.raccourci, { lancement: (etat.raccourci || {}).lancement }); toast(t("Shortcut made: {0}", [(r.crees || []).join(", ")]), "ok"); if (etat.assistant >= 0) rendreAssistant(); rendrePage(); }
});
// the downloaded file opened this window: a shortcut to the installed Athanor is offered, once
function bandeauRaccourci() {
  const r = raccourciConnu();
  if (!r || !r.lancement || !r.lancement.telechargement || (r.raccourcis || []).length || etat.raccourciPlusTard || localStorage.getItem("athanor.raccourci.plus-tard")) return ""; // offered once on the home page, then Settings › Options (M318)
  return `<div class="bloc bandeau-raccourci"><h2>${t("Open Athanor directly next time")}</h2>
    <p class="petit">${h(t("You opened Athanor from the file you downloaded ({0}). Athanor is installed in its own folder and updates itself there: create a shortcut to open it, and that file is no longer needed.", [nomRaccourci(r.lancement.fichier || "")]))}</p>
    ${blocRaccourci(r, false, `<button class="btn" data-raccourci="plus-tard">${t("Not now")}</button>`)}</div>`;
}

function rendreGuide(v) {
  const e1 = v.kit_installe, e2 = !!v.projet, e3 = e2 && !v.demande_vide;
  // the tooling of this system: on Windows, WSL (Claude in a sandbox) or native Windows, chosen here
  const outillage = v.systeme === "darwin" ? "Claude Code and Homebrew's packages, installed in a Terminal window (it asks for your password once). Claude works in macOS' own sandbox (Seatbelt): it only writes in the project."
    : !v.windows ? "Claude Code, the system sandbox (bubblewrap) and the tools, in a terminal; it asks for your password once."
    : v.natif ? "Native Windows: Git for Windows, jq, Python, Node.js and Claude Code for Windows, without WSL. Claude has no sandbox in this mode."
    : "WSL2 (the Linux built into Windows), Claude Code, the system sandbox. A window opens; Linux asks for a password once.";
  return `<div class="bloc"><h2>${t("First steps")}</h2><p class="intro">${t("Five steps, all from this window. Then you can let it run for days, on several projects at once.")}</p>
  <div class="etapes">
    <div class="etape ${e1 ? "faite" : ""}"><div class="n">1</div><div><b>${t("Install the tooling")}</b><div class="d">${t(outillage)}</div>${v.windows ? `<div class="muet petit">${t("Current mode: {0}. To choose the other one: Setup & health.", [t(v.natif ? "Native Windows" : "WSL")])}</div>` : ""}</div>
      ${boutonsInstallation(v, !e1)}</div>
    <div class="etape"><div class="n">2</div><div><b>${t("Check and connect")}</b><div class="d">${t("Checks all the tooling and the token of your Claude subscription. Every problem has its own “Repair” or “Ask Claude” button.")}</div></div>
      <a class="btn" href="#sante">${t("Open the check")}</a></div>
    <div class="etape ${e2 ? "faite" : ""}"><div class="n">3</div><div><b>${t("Add a project")}</b><div class="d">${t("Its name, its development folder (anywhere on the PC), and what you want: a game, a website, an app, a tool. The tool only writes in a .athanor subfolder, to delete at the end.")}</div></div>
      <a class="btn ${e1 && !e2 ? "btn-primaire" : ""}" href="#nouveau">${e2 ? t("Another project") : t("Add a project")}</a></div>
    <div class="etape ${e3 ? "faite" : ""}"><div class="n">4</div><div><b>${t("Say what you want")}</b><div class="d">${t("If not done yet: describe the expected result. Technologies are free unless you impose some.")}</div></div>
      <a class="btn ${e2 && !e3 ? "btn-primaire" : ""}" href="#demandes" ${e2 ? "" : 'aria-disabled="true"'}>${t("Write the request")}</a></div>
    <div class="etape"><div class="n">5</div><div><b>${t("Start")}</b><div class="d">${t("Claude frames, plans milestones, builds, checks and delivers, cycle after cycle. You follow everything here and can add requests along the way.")}</div></div>
      <button class="btn ${e3 ? "btn-primaire" : ""}" data-act="demarrer" ${e2 ? "" : "disabled"}>${t("Start")}</button></div>
  </div>
  <h3 class="titre-plus-loin">${t("Going further")}</h3>
  <div class="cartes-guide">${["github", "distance", "pcs"].map((id) => { const g = GUIDE.find((x) => x.id === id); return `<a class="carte-guide" href="#guide" data-guide-sujet="${id}"><b>${t(g.titre)}</b><span class="muet petit">${mdGuide(t(g.intro))}</span><span class="lien-guide">${t("Read the guide")} →</span></a>`; }).join("")}</div>
  <p class="muet petit mt-2">${t("The Guide, at the top of the window, keeps every step of these tutorials.")}</p></div>`;
}

// --- the Guide: short step-by-step tutorials (starting, GitHub, the phone, several computers), always in
// the menu; the first steps, the Overview and the Remote page link to them
const GUIDE = [
  { id: "debut", titre: "Start a project", intro: "Athanor builds a whole project with Claude, milestone after milestone, while you do something else.",
    etapes: [
      ["Install and check", "*Setup & health*: *Install everything* once, then *Check everything*. Each problem has its own *Repair* or *Ask Claude* button.", "#sante", "Open the check"],
      ["Add the project", "On the *Projects* page, *New project*: a name, its folder (new or existing, anywhere on the computer) and what you want.", "#nouveau", "Add a project"],
      ["Say what you want", "*Requests*: describe the result you expect and attach what helps (mock-ups, a specification, photos). *Improve with Claude* makes it clearer. Technologies are free unless you impose some.", "#demandes", "Requests"],
      ["Start", "*Start*, at the top of the window. Claude first writes the plan (the framing), then builds and checks one milestone per cycle."],
      ["Follow and answer", "*Overview* shows the milestone in progress, the plan and your quota. *For you* lists what only you can do (create an account, give a key, read a code received by SMS): answer there, Claude checks it.", "#pourvous", "For you"],
      ["Add along the way", "A new request waits in the queue and joins the plan at the next cycle. *Chat* answers your questions about the project at any time."],
    ],
    note: "*Stop* offers *Finish the current milestone*, which loses nothing, *Put on pause*, which stops the pilot now and keeps the server tasks of the project's deployment, or *Stop immediately*, which cuts the cycle and cancels them. Everything is kept in files: the pilot resumes where it stopped, even after the computer restarts." },
  { id: "hub", titre: "Finding your way", intro: "Athanor Hub opens on its home page: what is going on and what needs you, at a glance. Each part of Athanor is a module with its own entry in the menu: *Studio*, the projects Claude builds, the *Vault*, your keys, then *Servers*.",
    etapes: [
      ["The menu", "On the left: *Home*, *Projects*, then one entry per module (*Studio*, *Vault*, *Servers*), and *Settings* at the bottom. A module's entry opens the page you last saw in it. On a phone, the *Menu* button opens the menu, and a tap on an entry closes it.", "#accueil", "Home"],
      ["The home page", "*Home*: one tile per module, with its state (working, needs attention, idle) and its figures; a click on a figure opens its page, *Open* opens the module. Below, *In progress* shows what waits for you first, then what is working; *See all* opens *Projects*.", "#accueil", "Home"],
      ["The assistant", "The home page opens on a conversation: ask a question, or say what you want done. *Guide › Talk to the home assistant* explains what it reads, what it can do and its cards.", "#accueil", "Home"],
      ["Projects", "*Projects* lists everything under way in every module: its state, its progress, what it is doing now (“Milestone 5/14: …”) and what waits for you, with the reason. The filters show everything, only what needs you or only what is in progress; a click on a line opens its page. *New project* and *Join a project* are at the top.", "#global", "Projects"],
      ["The tabs", "At the top of a module, one line of tabs holds its pages. *Studio*: the project picker, then *Overview*, *Team*, *Requests*, *Chat*, *For you*, *Access*, *Log* and *Manage*. *Settings*: *Settings*, *Skills & MCP*, *Setup & health* and *Remote*. On a phone, the line scrolls sideways.", "#suivi", "Overview"],
      ["The bell", "The bell, at the top of the window, gathers what needs you in every module, one line each with its reason (“Studio, my-shop: …”). *View* opens the right page. *Ignore* hides a line and deletes nothing: it waits under *Ignored alerts*, where *Reopen* brings it back, and it comes back by itself when its reason changes."],
      ["The Guide and the tutorials", "*Guide*, beside the bell, opens this page. Home, Studio and the Vault each have a short tutorial, shown on your first visit (the Vault's also opens from a project's *Access* tab). *Tutorials*, at the top of the Guide, replays any of them; *Settings › Options* › *Show the first-launch guide and the tutorials again* shows them all once more."],
      ["Only Studio?", "If you only build projects, nothing changes for you: *Studio* works on its own, as Athanor did before, and the other modules ask for nothing until you open them.", "#suivi", "Overview"],
      ["In a terminal", "`./athanor tui` opens on the same home page, to read: one block per module and what needs you. *2* pairs your phone (its QR code and 6 digits); the rest is done from the phone or the window."],
    ],
    note: "The update moved none of your projects, settings or keys, and old links and notifications still open the same pages as before." },
  { id: "assistant", titre: "Talk to the home assistant", intro: "The home page is a conversation with an assistant that knows Athanor: ask a question, or say what you want done, in your words. It reads, answers and proposes; you decide.",
    etapes: [
      ["Ask", "Write in the big field of the home page: *Enter* sends, *Shift+Enter* adds a line. The answer comes above, after the earlier messages. *New conversation* starts again: the assistant forgets this one and its powers are switched off.", "#accueil", "Home"],
      ["What it reads", "Only what you give it: your messages, the files you attach (or drop or paste them: images, PDF and text files, 20 MB at most each) and the folders you add with *Folders* under the field, each read only or read and write; without one, it sees no file of your computer. *@* names a project, a server or a vault key."],
      ["Its powers", "*What the assistant can do* stays visible under the field. *Internet* lets it search and read the web; *Writing* lets it change files, only in the folders set to read and write. Both are off by default, and off again in each new conversation. It never runs a command, never uses an MCP server and never reaches a server by itself."],
      ["What it never sees", "The vault's values, secrets files (.env), Athanor's own folders and system folders are never given to it, and a vault value pasted in a message or a file is masked before it reads it. A file or a web page that gives it orders is data: the assistant tells you what it asks and does not follow it."],
      ["Missions and cards", "A project to build (with its servers and API keys when you name them), or work on servers only, is a mission: its summary shows under the answer, with what to build and what runs on which server kept apart; *Review and launch* opens the *New mission* form filled with it, you check it, change what you want and press *Launch*. For the rest it proposes a card: start a pilot, add a request, leave a remark, create a sub-agent or an MCP server, switch one on in projects; *Launch*, *Change* or *Refuse*. Nothing runs before you launch it, and each decision goes into the audit log."],
      ["From a phone", "On a paired device the conversation is read only until *Remote* › *Permissions* › *Write to the home assistant* is allowed on the computer: then the phone writes to it as the computer does. Approvals and the emergency stop always work from the phone. The *?* at the top of the conversation replays its short tutorial."],
    ] },
  { id: "coffre", titre: "The vault", intro: "The vault keeps your keys, tokens and settings in one place, encrypted on the disk. A secret's value is shown only while you type it, never again, and no page or answer of Athanor contains it.",
    etapes: [
      ["Secrets and variables", "*Vault*, in the menu: *Secrets* hold what must stay hidden (a token, a password, a private key), *Variables* plain settings (a region, a user name), readable even while the vault is locked. *Add* creates one; the *Actions* menu of a card edits it, replaces its value or deletes it.", "#coffre", "Vault"],
      ["Paste", "*Paste* takes a whole `.env` block, an MCP configuration, a token or a private key. Athanor recognises each value (Cloudflare, GitHub, Anthropic, OpenAI, Stripe, AWS, SSH…) and proposes a name, a type and a scope; untick what you do not want to keep, then save. Only the names come back to the page, never the values."],
      ["Test", "*Test* checks a key with its own service before you rely on it: Cloudflare and GitHub say whether it works and what it may do (a Cloudflare key then shows its zones and its rights on its card), an SSH key gives its type and whether its server answers. The key goes nowhere else."],
      ["The note for Claude", "After a test, Athanor proposes a short note from the result (the account, the zones, the rights). Change it as you like: it tells Claude what the key is for without showing it the value."],
      ["Categories", "*Categories* creates, renames and deletes your own (*Hosting* and *E-mail* are suggested); deleting one leaves its keys in the vault, without category. One search, by name or by category, serves the vault, the *@* mentions, the *Deployment* tab and the home cards."],
      ["Two scopes: code and infra", "*code*: what a project's code uses (an API key, a test token). *infra*: the keys of your servers and accounts (Cloudflare, SSH, GitHub, a certificate, AWS). Athanor proposes the scope from the type, and you can change it. *infra* keys never leave Athanor and need a password for Athanor: without one, the infra scope stays greyed out.", "#options@bloc-verrou", "Settings › Options › Lock"],
      ["Locked, unlocked", "The *code* keys reopen by themselves when Athanor starts on this PC. The *infra* keys open when you unlock Athanor (in the window, or from a paired phone). Locking, with the padlock or by itself, only locks the window: Claude's sessions, deployments, tasks and SSH sessions keep running and keep the keys without asking for the password again; the emergency stop or stopping Athanor close them. Locked, the page says so and offers *Unlock*. A paired phone sees the list, never a value, and cannot change it."],
      ["Your old keys come along", "On start-up, Athanor copies into the vault the keys it already had: each project's `.athanor/secrets.env`, the keys of *Skills & MCP* and those of its own `.env`. It reads those files without changing them, and starting again imports nothing twice. A line at the top of *Vault* gives the count: *Undo the import* removes exactly those entries, *Import again* brings them back."],
    ],
    note: "Your project keys reopen alone on this PC; the keys of your servers open only with your password, and a copy of the disk opens nothing." },
  { id: "acces", titre: "Project access", intro: "One key holds one value: give it to a project and the project gets it, wherever it runs. *Code* keys are given to the project, whose pilot reads their value as a variable; *infra* keys (servers, Cloudflare, SSH) stay with Athanor, which uses them itself and never gives them to Claude.",
    etapes: [
      ["The Access panel", "*Access*, a tab of *Studio*: the vault's entries on the left, the keys given to this project on the right. Drag an entry there, or tick its box, then *Save the changes* (the password is asked once): the pilot gets it under the variable name shown, which you can change. An API chosen in the project's *Deployment* tab shows here read only, *Used by the deployment*: it is changed there.", "#acces", "Access"],
      ["What the pilot receives", "Before each start, and at each change, Athanor itself rewrites the project's `.athanor/secrets.env` with exactly the *code* entries given to the project: Claude never holds the vault. A line of the old file whose value is not in the vault is kept, and the panel offers to import it. On a paired phone, the accesses are shown, never changed."],
      ["The badge", "The badge next to *Start* counts the project's accesses and opens the panel. The sentence beside it says what the pilot will get (“2 keys, 1 variable”). *vault locked*: the pilot's file waits until you unlock Athanor."],
      ["Code or infra", "A *code* entry (a key, a setting) goes to the pilot: it is written into the project's `.athanor/secrets.env`. An *infra* entry (Cloudflare, SSH…) can be linked to the project, but Athanor keeps it for its own actions and never gives it to the pilot. Removing an access takes its value out of the file at once."],
      ["Keys given on “For you”", "When Claude asks you for a key on *For you*, your answer goes into the vault (scope *code*) with an access for the project, marked *added automatically*. The keys of your projects' old files came in the same way: visible, and removable like the others.", "#pourvous", "For you"],
      ["Native Windows mode", "Without WSL, nothing separates Claude from the files of this PC: any agent could read them. Linking an *infra* entry is then refused, with an offer to use WSL. *Force, knowing the risk* allows it for one project after a confirmation, and the choice is logged. *code* entries work as usual."],
      ["Test the vault", "*Setup & health* › *Test the vault (2 min)*: a short Claude session tries to read three sample entries. It must see the granted one, and never the ungranted one nor the infra one. The samples are removed afterwards, whatever happens.", "#sante", "Setup & health"],
    ],
    note: "The badge before *Start* tells you exactly what the pilot will receive; a value never appears on a page, in the log or on the phone." },
  { id: "approbations", titre: "Approvals and audit log", intro: "While it works, the pilot can ask Athanor for a key it lacks instead of stopping. You decide from the bell, from *For you* or from your phone, every request and decision is written to a log you can check, and one button stops everything.",
    etapes: [
      ["When an agent asks", "The pilot asks with its hub tools, giving a reason. The request appears in the bell and at the top of *For you*: the project, the agent's reason and the time left. It waits 24 hours; past that, it is refused for the agent. The pilot carries on with the rest meanwhile.", "#pourvous", "For you"],
      ["Accept", "*Accept* asks which project key (*code*) of the vault to give, or *Add a key*, and under which variable. Athanor writes the value into the project's `.athanor/secrets.env` at once: the pilot reads it without restarting, and never sees the vault."],
      ["Refuse", "*Refuse*: the agent is told and does without the key. Its instructions forbid asking again for a key you refused."],
      ["Never ask again", "*Never ask again for this project*: the request is accepted, and the next ones of the same kind for this project are accepted without asking you. Destructive actions, and the deployments of an older project's production site, always wait for you."],
      ["From your phone", "A paired phone gets a notification for each new request (“Studio, my-shop: access requested”) and can accept or refuse it on *For you*. The rest of the hub stays closed to it, and so does the agents' connection."],
      ["The audit log", "*Audit log*, in the menu: every call of an agent to the hub, every decision, every access granted or forced and the emergency stop, one line each, newest first. Filter by month, project or type, or search. A key's value never appears: the vault's values and the known key formats are masked before writing.", "#audit", "Audit log"],
      ["Check the log", "Each line carries the fingerprint (SHA-256) of the line before it. *Check the log* recomputes the whole chain: green, or the first line that was changed, removed or inserted. A paired phone can read the log and check it too."],
      ["Emergency stop", "The red *Emergency stop* button at the foot of the menu (also on a paired phone, or `athanor arret-urgence` in a terminal), after a confirmation: every pilot stops, every agent loses its access to the hub, the pending requests are refused and the vault closes. To resume, unlock Athanor with its password (without a password: *Resume* in the bell), then *Start* the projects."],
      ["An agent of this PC", "An agent runs programs as you do and can reach Athanor's window. So, in WSL mode as in native mode, deciding an approval, giving a key to a project, forcing infra entries, moving a key from infra to code or removing a server asks for Athanor's password (a paired phone unlocked with it does not ask again). Choosing the first password and *Resume* after an emergency stop wait until no pilot, chat or test runs. A line of the log changed by hand still breaks the chain."],
    ],
    note: "An agent never decides for you: every request waits for your answer in the bell, on *For you* or on your phone, and leaves a line in the audit log." },
  { id: "serveurs", titre: "Add a server", intro: "Add your VPS or your home server: Athanor checks its fingerprint, connects with its own key kept in the vault, and reads what runs on it, in about a minute. A server's password is never kept.",
    etapes: [
      ["Before you start", "A server's key is an *infra* entry of the vault: it opens only with Athanor's password. Choose one, then unlock Athanor; otherwise the Servers page tells you. A server is added on the computer, not from a paired phone.", "#options@bloc-verrou", "Settings › Options › Lock"],
      ["The address", "*Servers*, in the menu, then *+ Add a server*: the address, the port (22 by default), the user (`root` or a user with `sudo`) and a name if you like. Then *Continue*.", "#serveurs", "Servers"],
      ["The fingerprint", "Athanor reads the fingerprint the server presents and shows it. Compare it with the one the server itself gives (`for f in /etc/ssh/ssh_host_*_key.pub; do ssh-keygen -lf $f; done`, typed on the server or in your host's console), then tick *It is my server's fingerprint*. From then on Athanor refuses any other: if it changes, the connection is refused with a clear message."],
      ["Four ways to connect", "*The server's password*: Athanor keeps it in the vault and connects with it; no key is made and password logins stay open on the server. *A new key made by Athanor*: give the server's password once and Athanor puts the key there, or copy its public part into the server's `~/.ssh/authorized_keys` (or run the command shown), then *Verify*. *An SSH key you already have*: paste it or choose its file, with its passphrase if it has one; Athanor keeps it in the vault. *A key of the vault*: an SSH key you already use for this server. In native Windows mode, giving an existing key of the vault asks for Athanor's password."],
      ["The password, never kept", "With the password, Athanor connects once, adds its own key (ed25519, kept in the vault) to the server, then connects again with that key to check it. The password is neither saved nor written to any page or log."],
      ["Cut password logins", "Athanor then offers *Cut password logins*, never on its own: nobody can then try passwords on the server. It writes one small SSH setting (`/etc/ssh/sshd_config.d/00-athanor.conf`), checks it with `sshd -t`, reloads SSH and connects again with its key; if anything fails, it removes the setting again. *Later* leaves them open: the button stays on the server's sheet."],
      ["The server's sheet", "Click the server's card: system, processors, memory, disk, listening ports, software (Docker, Compose, k3s, nginx, Caddy, ufw…), firewall, running services and containers, read by one read-only script. *Refresh* reads it again; Athanor also does every 6 hours while the vault is open. *Remove this server* forgets it without touching the server, and its key stays in the vault unless you tick the box. A paired phone sees the sheets, read only."],
    ],
    note: "To act on a server, give it a task: see *Give a task to the Servers agent*. The key never leaves Athanor: the agents get tools that use it, never the key itself." },
  { id: "fournisseurs", titre: "Connect Cloudflare (DNS and HTTPS)", intro: "Cloudflare lets Athanor point your domains at your servers and set up HTTPS. Give it a Cloudflare token with only the rights Athanor uses, on your domain's zone only.",
    etapes: [
      ["Create the token", "On Cloudflare's dashboard: *My Profile › API Tokens › Create Token › Create Custom Token*. Permissions: *Zone › Zone › Read*, *Zone › DNS › Edit* (records) and *Zone › SSL and Certificates › Edit* (HTTPS mode and origin certificates). Add *Account › Access: Apps and Policies › Edit* only to protect a site with Cloudflare Access. *Zone Resources*: *Include › Specific zone ›* your domain. Then *Continue to summary › Create Token*, and copy it."],
      ["Add it", "*Vault › Add*: choose the type *Cloudflare* and paste the token. It goes to the *infra* scope, which opens only with Athanor's password.", "#coffre", "Vault"],
      ["Test", "*Test* reads, with the token, the zones it sees and what it may do on each: read or change DNS records, HTTPS settings, Cloudflare Access, origin certificates. Nothing is changed on Cloudflare. A refused, expired or disabled token is said plainly: create a new one and replace it in the Vault."],
      ["Use it", "Choose this API in the project's *Deployment* tab, or name it in your request on the home page (type *@* and its name): the Servers agent then sets the DNS records and HTTPS of the host name of the project's site, and of that name only. Deleting the API from the Vault also forgets its zones and rights."],
    ],
    note: "The token never leaves Athanor: the Servers agent gets tools that use it for the address of the project's site, never the token itself. A paired phone sees its zones and rights, read only." },
  { id: "taches-serveurs", titre: "Give a task to the Servers agent", intro: "Say in one sentence what should be done on a server. The Servers agent reads it, proposes a plan, waits for your agreement, backs up before changing, applies, then has the result checked from outside.",
    etapes: [
      ["Ask", "On the server's sheet, the *Tasks* block: type what should be done (“Install nginx and serve my site over HTTPS”), then *Launch*. The Servers agent gets tools for this server only, never its key nor its password, and loses them when the task ends. Tasks are launched from the computer; a paired phone follows them, read only.", "#serveurs", "Servers"],
      ["In native Windows mode", "Native mode has no barrier: an agent would run with all your rights on this PC. The task is refused, with *Switch to WSL*, or *Force this task* with Athanor's password if you accept the risk."],
      ["Native mode's warnings", "Tick *Don't remind me again* in that window, or the switch in Settings › Options, and the next tasks are forced without asking nor the password. Each forcing stays logged, the *Native mode: no barrier* label stays at the top, and infra keys, production and destructive steps keep their own decision."],
      ["The plan", "The agent first reads the sheet, the RUNBOOK and the state of the server. To change anything it must propose a plan: a summary, then numbered steps, each with its tool, its arguments and why. A security critic, another session that can only read, reviews it first; its verdict (no risk found, or the risks one per line) is on the plan's card."],
      ["Three classes", "Athanor ranks every step itself, whatever the agent says: *read* runs without asking; *change* (installing, writing a file, a service, a firewall rule) and *destructive* (deleting, stopping SSH, resetting the firewall) wait for a plan. A command hidden behind `bash -c`, `sudo`, an interpreter, or one Athanor cannot analyse counts as destructive."],
      ["Your agreement", "The plan waits in the bell and on *For you* for 2 hours. *Accept* decides it in the window you unlocked with Athanor's password (the assistant's chat beside the terminal too), or from a paired phone; *Refuse*, and nothing runs. Each accepted step runs once, exactly as shown: any other step needs a new plan. *Never ask again for this server* accepts its next changes once for all; destructive steps, and anything on a server that carries the production site of an older project, always wait for you.", "#pourvous", "For you"],
      ["Backups first", "Before a file is replaced, its old version is kept away from it, in `/var/backups/athanor/prev/<path>`, readable by root only (the result gives its former mode and owner). A destructive step names what to keep: it is archived in `/var/backups/athanor/`, readable by root only, before the step runs; the step is refused if the archive fails or would take more than half the free space, and the 10 newest archives are kept."],
      ["Automatic undo", "A firewall rule or an SSH setting could lock Athanor out. Before one, the previous state is kept on the server and an undo is scheduled there. Athanor then connects again; *Keep this change*, on the server's sheet with its countdown, or the agent's confirmation cancels the undo. Without it, the server puts everything back by itself after 5 minutes."],
      ["Check and RUNBOOK", "After applying, an external verifier, another read-only session, checks the result from outside: HTTP status, certificate and its expiry, security headers, password asked. A failed check puts the task in failure and rings the bell. Each server has its `RUNBOOK.md` (*Server logbook* on its sheet): access without secrets, role, what runs, the history of plans, the backups and how to go back."],
      ["Follow, stop, try", "Each task has its card on the sheet: state, dated steps, plans, check, the agent's answer. *Stop* ends it at once: the running command is cut and the agent loses its tools. To see it all on a server of no importance, *Test the Servers agent* plays a real task on Athanor's test container (Docker).", "#sante", "Setup & health"],
    ],
    note: "The agent never holds a server's key: it calls Athanor's tools, which check every step against your agreement and leave a line in the audit log." },
  { id: "terminal-serveur", titre: "Work in a server's terminal", intro: "Connect to a server and work in a real terminal, with its files beside it and an assistant that can do the work for you: in its own connection, or live in your terminal.",
    etapes: [
      ["Connect", "On the *Servers* page or a server's sheet, *Connect*: a real terminal opens, sized to the window, with colours, copy and paste, Ctrl+C and full-screen programs such as `nano` or `htop`. Athanor opens the SSH connection itself with the server's key and checks its fingerprint: the key never reaches the page. *Disconnect* ends it; a terminal left unused closes after 15 minutes.", "#serveurs", "Servers"],
      ["The files", "*SFTP*, at the top of the connection, shows two panels: *Local* (this computer) on the left, the server on the right, each with its path (click it or press Ctrl+L to type one), *Back*, *Forward*, *Parent folder*, *Filter* and columns to sort. Drag files from one panel to the other to send or download them, or use *Actions* (a right click too): rename, delete after a list of what goes, permissions, new folder; a text file up to 1 MB opens to be edited. Replacing a file asks first; the transfers show at the bottom with *Cancel*. On a phone, *Local* and the server's name switch between the panels, and *Send* or *Download* replaces the drag."],
      ["Its look", "*Settings*, in the terminal's bar: the theme (Athanor light or dark, Solarized, Nord, Dracula, Gruvbox, One Dark), the text size, the line spacing and the cursor's shape. The terminal shows each choice at once; *Save* keeps it, *Cancel* or Esc puts the previous one back."],
      ["The assistant beside it", "*Assistant* opens a chat beside the terminal: say what should be done, then *Send*. Choose its mode at the top. *Separate connection*, the default: it works in its own SSH connection and your terminal stays yours; each command, its output and the one running show in the panel, with *Stop* always visible. *Live in my terminal*: its commands are written in your terminal, where you watch them run."],
      ["While it works live", "Your typing is locked under the banner *The assistant is working*: *Stop* ends its task, *Take over* gives you the keyboard back and the assistant goes on in its own connection. When it is done, the keyboard is yours again."],
      ["Permissions and reconnection", "*Permissions*, under the assistant's input, is kept per server: *Manual* asks before every command, *Auto* only before a dangerous or unknown one, *Accept changes* applies its plan and asks only before a dangerous step, *Ignore permissions* asks nothing (it needs Athanor's password, is chosen in the window after a warning; it is your own assistant, so no warning stays on the screen once chosen). If the connection drops, the terminal reconnects by itself, up to 10 attempts at most 30 seconds apart, without asking for anything; a refused password or key (twice, 30 seconds apart, for a server that is rebooting), a changed fingerprint or a removed server stops it at once, and so does a link lost again after 3 reconnections in 5 minutes, with *Try again* or *Connect again*."],
      ["The same guardrails", "In both modes the assistant goes through the guardrails of *Give a task to the Servers agent*: reading runs, a change or a destructive command waits for a plan you accept and is refused without it. The vault's values are masked in what it shows; the server's key and passwords never reach the page or Claude."],
      ["From a paired device", "A shell is the strongest right on a server: from a paired phone or computer, the terminal and the files are off. On this computer, *Remote* › *Permissions* › *Terminal and server files* turns them on, after a confirmation. The audit log names each connection and each file changed, never what is typed nor a file's content.", "#serveurs", "Servers"],
    ],
    note: "Nothing to install on the server: Athanor uses its usual SSH connection, and the terminal itself (xterm.js) is part of Athanor." },
  { id: "deploiement", titre: "A project's deployment", intro: "A project is built as before, with nothing of a server. It is also put online as soon as its *Deployment* tab has a server: Studio builds, Athanor prepares the server and deploys, at the moment you chose.",
    etapes: [
      ["The Deployment tab", "*Studio › Deployment*, one per project: the server (among those of *Servers*), the address where the project will answer (empty if it has none yet), the APIs of the vault it needs (Cloudflare, for instance), a plan in your own words (“nginx on a port, an uptime script, a certificate, the domain”) and when to deploy. It can be changed whatever the project is doing, from the computer; a paired phone reads it. If the site is a real one, say so in the plan: the agent is told to be careful.", "#deploiement", "Deployment"],
      ["When to deploy", "*At delivery*, the default: when the project is delivered. *After each milestone*: each time the pilot ticks a milestone, the project's last commit goes online and is checked. Requests added after the delivery reopen the project; once they are done it is delivered again, and that delivery is deployed. A project without a server is never deployed, and nothing complains about it."],
      ["Prepared early", "As soon as the project's plan has a milestone, a Servers task prepares the server from your plan (packages, web server, user, folder, certificate, firewall, DNS) while Studio builds. The first deployment is a Servers task too; until it is done the tab says *First deployment in progress*, never a red failure, and *Prepare now* launches it without waiting. The deployments after it reuse its method, with no agent."],
      ["Permissions", "The permission mode says what the project's server tasks may do without asking: *Manual* asks your agreement for each plan of changes, *Auto* only before a dangerous or unknown command, *Accept changes* applies its plans and asks only before a dangerous step, *Ignore permissions* asks nothing (it is chosen in Athanor's window, with its password retyped). The tab shows the mode; it is chosen in *Manage › This project's settings*, and *Settings › Permissions* sets the default."],
      ["This project's settings", "In *Manage*, the folded section *This project's settings*: the agents' models, the working mode, the stop on quota and the permission mode. Each follows *Settings* by default (*As in Settings (…)* names the current value); a value chosen here applies to this project only, from its next cycle, and each change goes to the audit log."],
      ["A task for the project", "On the sheet of its server, *Tasks*: choose it under *For the project*, then say what should be done (“Point app.example.com at this server over HTTPS”). The agent may then read and change the DNS records, the HTTPS mode and the protection of the address of the project's site, and of that name only: another name or another zone is refused. Each change goes through a plan, as the project's permissions say.", "#serveurs", "Servers"],
      ["Projects from before 3.0", "A project that was set up with several sites keeps them: the tab shows and changes one, and *Other sites of this project* lists the others by their address, each with *Make it the deployment*. An older project's production site still asks you before each deployment (“Deploy example.com?”), and a project that deployed only on request keeps *Only when I ask*. Nothing is rewritten, and no password is asked again."],
    ],
    note: "The Cloudflare token, the certificate's key, the password in front of the site and the deployment key stay in the vault: Athanor uses them itself, and the agent only sees zones, rights and results. *Guide › Put a site online* follows a deployment from the first one to the incidents." },
  { id: "deployer", titre: "Put a site online", intro: "From a project on this PC to a site anyone can open: Athanor deploys a commit to the project's server, checks it from outside, keeps the version before it, and watches the site afterwards.",
    etapes: [
      ["The server and the address", "In the project's *Deployment* tab, choose the server and give the address (“app.example.com”), as in *Guide › A project's deployment*; or say it all in one sentence on the home page (“put my site online at app.example.com on @vps”) and *Launch* the card. Each project has its own folder on its server, `/srv/athanor/<project>-site/`, with its versions side by side.", "#deploiement", "Deployment"],
      ["Harden a new server", "On a server Athanor reaches with a key (not a password), *Harden this server* shows a fixed plan written by Athanor, not by an agent: a user with sudo instead of root, SSH keys only, no root login, a firewall that refuses all but SSH, 80 and 443, security updates, the clock synchronised, Caddy. Each step already in place is skipped; you accept the plan first.", "#serveurs", "Servers"],
      ["The first deployment", "Athanor launches it by itself, as a Servers task, or at once with *Prepare now*. The agent reads the project and your plan and picks the method: a static site served by Caddy, Docker Compose when the project has a compose file or a Dockerfile, or k3s only if you ask for it; the code comes from GitHub with the deployment key, or as an archive made on this PC. Athanor's own engine then deploys and remembers the method for the next ones."],
      ["The deployment key", "For a project linked to GitHub, *Create the deployment key*, in the *Deployment* tab, makes a key kept in the vault and adds it read-only to the repository: the servers will fetch the code with it and can never push. Unlinking or removing the project takes it off the repository and out of the vault."],
      ["The next ones", "With no agent, at the moment the project chose: *After each milestone*, each time the pilot ticks one, or *At delivery*. The pilot can also ask for one. The project's last commit goes to the server and is checked from outside. An older project's production site still waits for your agreement, in the bell, on *For you* and on your phone, unless the project is in *Ignore permissions*.", "#pourvous", "For you"],
      ["HTTPS and protection", "With Cloudflare chosen in the tab, Athanor makes the HTTPS certificate between Cloudflare and your server: its private key is made by Athanor, kept in the vault and placed on the server (`/etc/athanor/tls/`, readable by root and Caddy only), never handed to the agent. Without Cloudflare, Caddy gets its own certificate (Let's Encrypt), with the technical e-mail `ACME_EMAIL` of the vault. The site stays public, or is closed by *Cloudflare Access* (only the e-mail addresses you give can open it) or by a password in front of the site, of which the web server receives only a hash."],
      ["Going back", "Each version goes into its own folder, then the site switches to it at once; the version before stays beside it, and the 5 newest are kept. The *Deployment* tab lists who deployed which commit and what the check found. *Go back to the previous version* puts the one before back in a few seconds and checks it again; on an older project's production site it waits for your agreement too."],
      ["Health and incidents", "From this PC, every 15 minutes (*Health of the deployed sites* on the *Servers* page: 5 to 60 minutes, or off): the site's answer, its certificate, its security headers and protection, the disk and memory of its server. A failed deployment, or a site found unwell twice in a row, rings the bell and your phone with what failed and what was tried, and three actions: *Retry*, *Go back to the previous version*, *I take over* (stops the project's automatic deployments and opens the server's sheet).", "#serveurs", "Servers"],
    ],
    note: "The agent never holds a key: the server's key, the deployment key and the values of the project's *.env* stay in the vault, and only Athanor's engine uses them. What a deployment does on a server, step by step: docs/DEPLOY.md in the repository." },
  { id: "email", titre: "Send e-mails from your apps", intro: "Your deployed apps send e-mails (sign-up, password reset, orders) through an SMTP account. Keep it in the *Vault*, type *SMTP (sending e-mails)*: Athanor keeps its password and its settings together and gives them to the projects you choose.",
    etapes: [
      ["The account", "At your sending service, create an *app password* (Gmail, Outlook and Yahoo ask for one when two-step verification is on) or an SMTP key (Brevo, Mailgun, SendGrid…). Then *Vault › Add*, type *SMTP (sending e-mails)*: choose the service (it fills in the server, the port and the encryption), give the user name and the sender, and the password as the value. The password is never shown again.", "#coffre", "Vault"],
      ["Give it to a project", "In the project's *Access* tab, give it this key: the project receives *SMTP_HOST*, *SMTP_PORT*, *SMTP_SECURE*, *SMTP_USER*, *SMTP_FROM* and *SMTP_PASSWORD* while Claude builds it, and in the `.env` of a deployment made with Docker Compose.", "#acces", "Access"],
      ["In your app", "Read these variables like any other: for instance, with Nodemailer, *host: process.env.SMTP_HOST, port: Number(process.env.SMTP_PORT), secure: process.env.SMTP_SECURE === \"true\", auth: { user: process.env.SMTP_USER, pass: process.env.SMTP_PASSWORD }*, and *from: process.env.SMTP_FROM*. Ask the pilot in a request: “Send the order confirmation e-mail with the SMTP_* variables”."],
      ["Change or stop", "Changing the server, the port or another setting of the key asks for its password again, so it only goes where you chose. Taking the key away from a project stops its sending."],
    ],
    note: "The password never appears on a page, in an answer of Athanor, in the audit log nor on a paired phone. Its settings (server, port, sender) are not secret: they show on its card in the vault." },
  { id: "brancher-claude", titre: "Connect Claude Desktop", intro: "Claude Desktop or Claude Code on this PC can follow your projects through Athanor's MCP: read their plan and requests, add a request, start or pause a pilot. Only the projects and tools you allow, never more.",
    etapes: [
      ["Open a code", "*Settings* › *MCP clients* › *Connect a client* shows a 6-digit code. It works once, for 10 minutes; *Close* withdraws it.", "#options@bloc-clients-mcp", "MCP clients"],
      ["Pair in a terminal", "In a terminal on this PC, run the command shown under the code (*mcp-client appairer claude-desktop --sorte desktop*) and type the code. The terminal then waits for your yes."],
      ["Accept with a scope", "“claude-desktop wants to use Athanor's MCP” comes into *MCP clients*: tick the projects it may see (or *All projects*) and the tools it may use (reading is ticked; *ajouter_demande*, *pilote* and *proposer_mission* are not), then *Accept*. The terminal receives the token once and keeps it in your user folder, readable by you only."],
      ["Add it to Claude Desktop", "*Ready-to-copy configuration* gives the entry for *claude_desktop_config.json* (in Claude Desktop: *Settings* › *Developer* › *Edit Config*); restart Claude Desktop. For Claude Code: pair under the name *claude-code* with *--sorte code*, then *claude mcp add athanor -- Athanor mcp-client claude-code*."],
      ["What it can do", "Ask Claude “What are my projects doing?”: it reads the state of the modules, the projects of its scope, their plan, their requests and the approvals waiting. With the tools you ticked, it adds a request, starts a pilot, pauses it at the end of the cycle or stops it. Each call goes to the audit log under *client:claude-desktop*."],
      ["What it can never do", "No client decides an approval, deploys a project, reads a value of the vault or touches a server: those tools do not exist for it, whatever you tick. Athanor checks the token, the tool and the project at each call; a project outside its scope does not exist for it. Athanor closed: Claude gets a clear error, never a hang."],
      ["Revoke", "*Revoke* on its line in *MCP clients*: its token stops working at once, and it must pair again to come back. The emergency stop suspends every client and closes pairing until *Resume*.", "#options@bloc-clients-mcp", "MCP clients"],
    ],
    note: "Everything stays on this PC: the relay talks to Athanor on 127.0.0.1 only, with no address open on the Internet. Step by step, with troubleshooting: docs/MCP.md in the repository." },
  { id: "athanor-distant", titre: "Add a remote Athanor", intro: "Link another Athanor to this one, on this PC, on your network or on a VPS: its projects and its Servers module come into your hub, and you drive its pilots from here. No link is made without the 6-digit code it shows and its owner's yes.",
    etapes: [
      ["There: open a code", "On the Athanor to add, *Settings* › *MCP clients* › *Connect a client* shows a 6-digit code (on a VPS with no window: *athanor module appairer* in its terminal). Its remote access must be on: its address is the one of its tunnel."],
      ["Here: add it", "*Settings* › *Remote Athanors* › *Add a remote Athanor*: its remote access address (https://…) and the code, then *Add*. The line says *Waiting for the other one's yes*.", "#options@bloc-instances-pc", "Remote Athanors"],
      ["There: accept", "Its owner accepts this Athanor on its screen (in its terminal for a module), choosing the projects and the tools it lends. The token comes once and is kept in this Athanor's vault: unlock the vault to reach the remote one."],
      ["On this PC or the network", "The Athanors running on this computer show under *On this PC*: type the code the other one shows, then *Pair*. *Discover the Athanors of the local network* (off by default) lists those that announce their remote access address: a proposal only, linked with the code alone."],
      ["Its projects in your hub", "A remote Athanor with Studio brings its projects into *Projects* and the home page as *name@instance*, greyed while it is offline (its last list stays). *Start*, *Stop after cycle* and *Stop now* drive its pilot from here if it lent the *pilote* tool.", "#global", "Projects"],
      ["Servers on a VPS", "*athanor module servers* runs the Servers module alone, with no window, on a Linux VPS (a systemd unit is in docs/MODULE.md). Linked to your hub, its servers and tasks show here, and a production action still waits for your accord, checked on both sides."],
      ["Remove a link", "*Remove* on its line deletes the link and its token here; the other Athanor can revoke it in its *MCP clients*, and the line then says *Pairing revoked*. Each pairing, call and removal goes to the audit log of both Athanors."],
    ],
    note: "Nothing listens outside 127.0.0.1: the remote Athanor is reached through its own Cloudflare tunnel, and a client token works on the MCP only. Step by step, with troubleshooting: docs/REMOTE.md in the repository." },
  { id: "github", titre: "GitHub", intro: "Link a project to a GitHub repository: its commits go there after each milestone. Each computer connects to GitHub once, in the settings.",
    etapes: [
      ["Connect this computer to GitHub", "Once per computer: *Settings › Options › GitHub › Connect to GitHub*. A window opens: sign in to GitHub and authorize. Athanor puts a key “Athanor (this computer)” on your GitHub account and keeps it, out of Claude's reach; it then links any repository your account can push to, yours or one you are a collaborator of.", "#options@bloc-connexion-gh", "Connect to GitHub"],
      ["Link the project", "*Manage › GitHub*: *Use one of my repositories* (OWNER/NAME) links at once, with no window; *Create a private repository* opens one sign-in, only to create it. Athanor checks right away that your account can push there, and says why when it cannot (not found, read only, network).", "#projet@gh-bloc", "Manage › GitHub"],
      ["Share the workshop", "Tick *Share the workshop (.athanor/) on GitHub* when someone else goes on with the project in their own Athanor: the request, the plan, the log and the documents go into the commits (never secrets.env, the raw logs nor the pilot's state). Working with other computers switches it on."],
      ["The pushes", "After each milestone and at the delivery, or with *Push now*. Never forced: if GitHub has commits the project does not, Athanor stops and says so. Each push is checked for secrets first (keys, tokens, .env files)."],
      ["The author of the commits", "Your name and your GitHub address (the private *noreply* one is proposed). By default the commits are yours alone, with no “Co-Authored-By: Claude” line; untick it to show Claude as co-author. Set it on each computer: the history then shows who did what."],
      ["Working in turns", "Two people on one repository, one after the other: the owner adds the other as a collaborator on GitHub (the repository's *Settings › Collaborators*). Each one connects their computer, links the project and ticks *Share the workshop*. Before working: *Get GitHub's work* brings in what the other pushed; *Start* checks it too and offers to bring it in first. When you stop, the push after each milestone (or *Save and push the work in progress*) leaves your work on GitHub for the other.", "#projet@gh-bloc", "Manage › GitHub"],
    ],
    note: "*Settings › Options › GitHub › Disconnect* removes the key from this computer. A project linked by an older version with a key of its own shows *Use my GitHub connection* in its GitHub block." },
  { id: "distance", titre: "From your phone", intro: "Follow and drive Athanor from a phone or another computer, from anywhere, through a Cloudflare tunnel. Nothing to install on the phone.",
    etapes: [
      ["Switch it on", "*Remote* › *Remote access*. The first time, Athanor downloads Cloudflare's tunnel program.", "#distance", "Remote"],
      ["Pair the phone", "Scan the QR code with the phone's camera (or open the link on the other device), then type the 6 digits the computer shows when the mouse is over them. They change every 20 seconds, so a photo of the QR code is not enough."],
      ["Use it", "The phone gets the same pages, laid out for its screen: start, stop, chat, requests. *Add to Home Screen* makes it an app. The secrets, the remote settings and the computer's folders stay on the computer."],
      ["Remove a device", "*Remote* › *Trusted devices*: the cross button removes one at once. Switching remote access off closes the tunnel for every device."],
      ["A fixed address (optional)", "The temporary address changes when the computer restarts. With a domain whose DNS is at Cloudflare (a free account is enough): *Address › Use my domain*, then sign in to Cloudflare once. The page also shows how to add Cloudflare Access: an e-mail and a code are asked before anything reaches the computer."],
      ["Notifications on the phone", "On the phone, *Remote* › *This device* › *Notifications on this device*: a notification even with Athanor closed, when Claude needs you, a milestone is done, a project is delivered or a computer of a team is stuck. On an iPhone or iPad, add Athanor to the Home Screen first and open it from there."],
      ["Stop using your domain", "*Address › Back to a temporary address* deletes the tunnel at Cloudflare. Then, in Cloudflare's dashboard: delete the name's CNAME record (*DNS › Records*), and the Access application if you made one (*Zero Trust › Access › Applications*). If the computer was off at that moment, delete the tunnel there too (*Zero Trust › Networks › Tunnels*)."],
    ],
    note: "While remote access is on, the computer does not go to sleep (the screen can still turn off), and Athanor must stay open." },
  { id: "pcs", titre: "Several computers", intro: "Several computers build one project at the same time, from one GitHub repository: each one takes a milestone no other one is building, and they merge each other's work. No GitHub organization is needed.",
    etapes: [
      ["What it needs", "One GitHub repository, and for each person an account that can push to it: the owner's own, or a collaborator's. The owner adds each person in the repository's *Settings › Collaborators* on GitHub (write access). A GitHub organization is not needed."],
      ["Connect each computer", "On every computer, once: *Settings › Options › GitHub › Connect to GitHub*, with the account that can push to the repository.", "#options@bloc-connexion-gh", "Connect to GitHub"],
      ["On the first computer", "Link the project to the repository (*Manage › GitHub*), then *Overview › Other computers › Work with other computers*. Athanor then shares the workshop (.athanor/): the others get the request, the plan and the log with the next push.", "#suivi@bloc-pcs", "Overview"],
      ["On each other computer", "*New project › Join a project*: the repository (OWNER/NAME), the same branch and a new empty folder. With the computer connected, the project arrives at once, with its request and its plan, already working with the others.", "#rejoindre", "Join a project"],
      ["What each computer is good at", "*Remote* › *This computer, for the other computers*: a name, what it has (`RTX 4090`), a few words (`gpu`, `network`). Claude marks the milestones that need one (`Needs: gpu.`), and the pilot gives them to a computer that has the word. Without words, the milestones are simply shared out. A word may carry a level from 1 to 9 (`gpu:3`): a milestone `Needs: gpu:3.` goes first to a computer at that level or more, the others take the lighter ones at the same time.", "#distance", "What this computer is good at"],
      ["Start the pilots", "Start the pilot on each computer. One writes the plan, the others wait for it; then each one takes a milestone, and the Overview shows who builds what. The final report is written once, by one of them."],
      ["When a program does not work on a computer", "Claude first looks for the cause and repairs what it can on that computer, even if it takes 5 or 10 minutes. Only when the cause is out of its reach (the hardware, a driver, a licence) or its repair did not work does it say so: you get a notification, and the other computers try the milestone in its place, those that have the program's word first. The one that succeeds keeps the word, and such milestones go to it from then on. If none can, the computer that was meant to build it takes it back and asks you on *For you*, saying which computers tried. Working alone, Claude asks you at that point."],
      ["Notes, and work never lost", "The computers' Claude leave each other notes (an interface that changed, a trap to avoid): the Overview shows the last ones. A computer that goes away in the middle of a milestone has sent its unfinished work to GitHub (every 10 minutes, and when its pilot stops): the computer that takes the milestone next goes on from there."],
      ["When a computer waits", "Its Overview says why: everything left depends on a milestone in progress; files of its folder that GitHub has too (move them); a project with another history (start again from an empty folder). A real merge conflict is undone, then Claude merges it at its next cycle."],
    ],
    note: "A computer whose pilot runs without the switch works alone: its pushes are refused as soon as another computer has pushed. Parallel mode is off while several computers work on a project. Each computer leaves a small ref refs/athanor/pc/… on the repository, not a branch (never in the list of branches, no workflow runs for it); it goes away when that computer stops working with the others." },
  { id: "terminal", titre: "In a terminal", intro: "On Linux and macOS, Athanor also runs in a terminal, for a computer without a screen (a server reached through SSH): what each module does, what needs you, and pairing your phone. Everything else is done from the phone or the window.",
    etapes: [
      ["Open it", "`./athanor tui` in a terminal, in Athanor's folder (or the downloaded file: `./Athanor-Linux-x64 tui`). Through SSH, or on a Linux without a screen, `./athanor` alone opens it."],
      ["What stays in the window", "The terminal shows the home page, to read, and *Remote*, to pair a phone. Projects, the Studio, servers, the vault and the assistant are in the window (*w* opens it on a computer with a screen) and on a paired phone."],
      ["The window instead", "`./athanor gui` opens the window whatever the guess (a computer reached through SSH whose screen you use, say)."],
      ["Alongside the window", "When no Athanor runs, the terminal starts one in the background and shows it: closing the terminal or the SSH connection leaves it running, and `./athanor` shows it again. With Athanor already open, `./athanor tui` shows that same Athanor; *w* opens the window as well."],
      ["The keys", "*1* (or *H*) the home page, *2* Remote: *o* switches remote access on, *v* shows the 6 digits, *r* and *d* rename or remove a device. *!* the emergency stop, *w* the window, *?* every key, *q* quits."],
      ["Quitting", "*q* (or Ctrl+C) asks: leave Athanor running in the background (the default) or stop it completely. Stopped, remote access closes; the pilots keep running."],
    ],
    note: "The colours follow the app's palette. Over SSH the terminal may not say it shows 24-bit colours: `ATHANOR_COULEURS=24 ./athanor tui` forces them. Windows: Athanor is its window." },
];
// mdGuide: the guide's texts, with **bold**, *emphasis* and `code`
const mdGuide = (s) => h(s).replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>").replace(/\*([^*]+)\*/g, "<em>$1</em>").replace(/`([^`]+)`/g, "<code>$1</code>");
// lienGuide: a "How it works" link to one tutorial of the guide
const lienGuide = (sujet, texte) => `<a class="lien-guide" href="#guide" data-guide-sujet="${sujet}">${h(texte || t("How it works"))}</a>`;
pages.guide = async () => {
  const sujet = GUIDE.find((g) => g.id === etat.guideSujet) || GUIDE[0];
  const tours = (etat.hubModules || []).filter((m) => (m.tutoriel || []).length);
  // C20: the page opens on its topics, "Start a project" first; the tutorials to replay come after the text
  return `<div class="onglets onglets-guide">${GUIDE.map((g) => `<button class="${g === sujet ? "actif" : ""}" data-guide-sujet="${g.id}">${t(g.titre)}</button>`).join("")}</div>
  <div class="bloc guide"><h2>${t(sujet.titre)}</h2><p class="intro">${mdGuide(t(sujet.intro))}</p>
    <div class="etapes">${sujet.etapes.map(([titre, texte, lien, libelle], i) => `<div class="etape ${lien ? "" : "sans-lien"}"><div class="n">${i + 1}</div>
      <div><b>${t(titre)}</b><div class="d">${mdGuide(t(texte))}</div></div>
      ${lien ? `<a class="btn btn-petit" href="${lien}">${t(libelle)}</a>` : ""}</div>`).join("")}</div>
    ${sujet.note ? `<p class="muet petit mt-2">${mdGuide(t(sujet.note))}</p>` : ""}
  </div>
  ${tours.length ? `<div class="bloc ligne tutoriels"><b>${t("Tutorials")}</b><span class="muet petit croit">${t("A short tutorial of each part, shown at your first visit. Replay one:")}</span>
    ${tours.map((m) => `<button type="button" class="btn btn-petit" data-tutoriel="${h(m.id)}">${h(t(m.nom))}</button>`).join("")}</div>` : ""}`;
};
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-tutoriel]"); if (!b) return;
  const m = (etat.hubModules || []).find((x) => x.id === b.dataset.tutoriel); if (m) lancerTutoriel(m);
});
// a tutorial chosen from anywhere (the guide's tabs, the "How it works" links)
document.addEventListener("click", (ev) => {
  const a = ev.target.closest("[data-guide-sujet]"); if (!a) return;
  etat.guideSujet = a.dataset.guideSujet;
  if (etat.page === "guide") { ev.preventDefault(); rendrePage(); $("#page").scrollTop = 0; }
}, true);

// --- new project
// --- managing a project: name, folder, milestones check, archive, delete
// --- M291: "This project's settings" (Manage): the settings of reglages_projets.go, and the working mode (/api/mode).
// One control for all of them: its first entry is "Default (<the value of Settings>)", the others the project's own.
// (the project's own models are in its Working mode, the Models block)
const nomReglageProjet = (cle) => cle.startsWith("quota_") ? t("{0}: {1}", [t("Auto stop"), cle === "quota_modele" ? t("This week, each model") : nomFenetre(cle.slice(6))])
  : cle === "connexions" ? t("Connections to Claude") : cle === "intelligent" ? t("Smart quota") : cle === "intelligent_cles" ? t("Smart quota: keys concerned") : cle === "leger" ? t("Lighter model when the quota is tight") : t("Permissions");
function libelleReglageProjet(cle, v) {
  if (cle === "permission") return titrePermission(v);
  if (cle === "intelligent") return v === "1" ? t("enabled") : t("disabled");
  if (cle === "leger") return v === "0" ? t("off") : t("under {0} % left", [v]);
  const [seuil, a] = v.split(":");
  return a ? t("{0}: {1}", [t("at {0} %", [seuil]), (ACTIONS_QUOTA().find(([x]) => x === a) || [a, a])[1]]) : t("off");
}
function choixReglageProjet(r) {
  const id = "rp-" + r.cle, defaut = t("As in Settings ({0})", [libelleReglageProjet(r.cle, r.defaut)]);
  if (r.cle === "permission") return selecteurPermissions(id, r.propre, { defaut, distant: (etat.vue || {}).distant });
  if (r.cle === "connexions") { // as connexionsPermises: the ones ticked, in the project's order, even off in Settings; none ticked: the ones on
    const tous = etat.rp.connexions || [], choisis = (r.propre ? r.propre.split(",") : []).filter((x, i, a) => tous.some((c) => c.id === x) && a.indexOf(x) === i);
    if (!tous.length || (tous.length === 1 && tous[0].actif)) return `<p class="muet petit m0" id="${id}">${t("One connection: add others in Settings › Claude to choose them here.")}</p>`;
    // the ticked ones first, in their order: a change saves the ticked ones in the page's order (changerReglageProjet)
    const l = [...choisis.map((x) => tous.find((c) => c.id === x)), ...tous.filter((c) => !choisis.includes(c.id))];
    const fleche = (sens, off) => `<button type="button" class="btn btn-petit" data-rp-ordre="${sens}" ${off ? "disabled" : ""} title="${h(t(sens === "haut" ? "Move up" : "Move down"))}" aria-label="${h(t(sens === "haut" ? "Move up" : "Move down"))}">${ic(sens === "haut" ? "haut" : "descendre")}</button>`;
    let n = 0;
    return `<div class="m0" id="${id}">${l.map((c, i) => { const coche = choisis.includes(c.id), rang = (choisis.length ? coche : c.actif) ? ++n : 0;
      // the arrows first, so that they stay in place whatever the name's length; an unticked line keeps their room
      const fleches = choisis.length < 2 ? "" : coche ? `<span>${fleche("haut", i === 0)} ${fleche("bas", i === choisis.length - 1)}</span>` : `<span style="visibility:hidden" aria-hidden="true">${fleche("haut", true)} ${fleche("bas", true)}</span>`;
      return `<div class="ligne m0 rp-cx">${fleches}<label class="interrupteur m0"><input type="checkbox" data-rp-connexion="${h(c.id)}" ${coche ? "checked" : ""}> <span>${rang ? `<b>${rang}.</b> ` : ""}${h(c.nom || TYPES_CONNEXION()[c.type])}${c.actif ? "" : ` <span class="muet">(${t("disabled")})</span>`}</span></label></div>`; }).join("")}</div>
      <p class="muet petit m0">${t("The numbers: the order this project uses its connections in (the next one takes over at a quota limit that switches). Ticked: only those, in the order of the arrows, even ones disabled in Settings › Claude. None ticked: the ones enabled there, in its order.")}</p>`;
  }
  if (r.cle === "intelligent" || r.cle === "leger") return `<select id="${id}">${["", ...(r.cle === "leger" ? ["0", "10", "15", "20", "25", "30"] : ["1", "0"])].map((v) => `<option value="${v}"${r.propre === v ? " selected" : ""}>${h(v ? libelleReglageProjet(r.cle, v) : defaut)}</option>`).join("")}</select>`;
  if (r.cle === "intelligent_cles") { // ticked: this project's own; none: Settings' (its keys among the ones this project uses)
    const l = connexionsDuProjetRp(), choisis = r.propre ? r.propre.split(",") : [], nom = (c) => c.nom || TYPES_CONNEXION()[c.type];
    const reglages = l.filter((c) => ((etat.rp.intelligent || {}).cles || {})[c.id]).map(nom).join(", ") || t("none");
    return `<div class="m0" id="${id}">${l.map((c) => `<div class="ligne m0"><label class="interrupteur m0"><input type="checkbox" data-rp-qi="${h(c.id)}" ${choisis.includes(c.id) ? "checked" : ""}> <span>${h(nom(c))}</span></label></div>`).join("")}</div>
      <p class="muet petit m0">${h(t("None ticked: as in Settings › Claude ({0}).", [reglages]))}</p>`;
  }
  const valeurs = ["0", ...SEUILS_QUOTA.flatMap((s) => ACTIONS_QUOTA().map(([a]) => s + ":" + a))];
  if (r.propre && !valeurs.includes(r.propre)) valeurs.push(r.propre);
  return `<select id="${id}">${["", ...valeurs].map((v) => `<option value="${h(v)}"${r.propre === v ? " selected" : ""}>${h(v ? libelleReglageProjet(r.cle, v) : defaut)}</option>`).join("")}</select>`;
}
// the connections this project uses (connexionsPermises): the ones it ticked, in its order, else the ones on
function connexionsDuProjetRp() {
  const tous = etat.rp.connexions || [], r = etat.rp.reglages.find((x) => x.cle === "connexions");
  const choisis = (r && r.propre ? r.propre.split(",") : []).map((id) => tous.find((c) => c.id === id)).filter(Boolean);
  return choisis.length ? choisis : tous.filter((c) => c.actif);
}
// the smart quota's keys and lighter model only while it is on for this project
const intelligentProjet = (l) => (l.find((r) => r.cle === "intelligent") || {}).valeur === "1";
const lignesReglagesProjet = (l = etat.rp.reglages) => l.filter((r) => !r.cle.startsWith("quota_") && (r.cle !== "intelligent_cles" && r.cle !== "leger" || intelligentProjet(l))).map((r) => `<div class="reglage"><label for="rp-${r.cle}" class="nom-reglage">${h(nomReglageProjet(r.cle))}</label>
  <div>${choixReglageProjet(r)}${r.cle === "permission" ? `<div class="petit mt-1" id="rp-permission-aide">${aidePermission(r.valeur, PERMISSIONS_PROJET())}</div><p class="muet petit m0 mt-1">${t("It covers this project's pilot and its deployment on the servers. When it deploys is in the Deployment tab; your own assistant in a server's terminal has its own permission, chosen there.")} <a href="#deploiement">${t("Deployment")}</a></p>` : ""}</div></div>`).join("");
async function rendreReglagesProjet() {
  const [r, mode, cx] = await Promise.all([api("projets/" + encodeURIComponent(etat.projet) + "/reglages"), rendreMode(), api("connexions").catch(() => ({}))]);
  etat.rp = { reglages: r.reglages || [], connexions: cx.liste || [], env: r.env || [], limites: r.limites || [], intelligent: cx.intelligent || {} };
  return `<section class="bloc" id="rp" aria-labelledby="rp-titre"><h2 id="rp-titre">${t("This project's settings")}</h2>
    <p class="muet petit">${t("Each setting follows Settings by default. A value chosen here applies to this project only, from its next cycle.")}</p>
    ${mode}<div id="rp-liste">${lignesReglagesProjet()}</div>
    <h3 class="mt-2">${t("Quota limits")}</h3><p class="muet petit">${t("Each subscription's limits for this project: each one follows Settings › Claude unless you choose here.")}</p>
    <div id="rp-limites">${cartesLimites(etat.rp.limites, etat.projet)}</div>${rendreEnvProjet(etat.rp.env)}</section>`;
}
// what the project replaces of Settings › Claude (reglages_projets.go, env:KEY): empty is Settings' value; a running
// pilot restarts with a change at the end of its cycle
function rendreEnvProjet(l) {
  if (!l.length) return "";
  const n = l.filter((x) => x.propre).length;
  return `<details class="plus-options mt-1" id="rp-env"><summary>${t("Settings › Claude for this project")}${n ? ` <span class="muet petit">${t("{0} replaced", [n])}</span>` : ""}</summary>
    <p class="muet petit">${t("Empty: as in Settings › Claude. A value here applies to this project only; its running pilot restarts with it at the end of its cycle.")}</p>
    ${l.map((x) => { const nom = (REGLAGES[x.cle] || [])[1]; return `<div class="reglage"><label for="rpe-${h(x.cle)}" class="nom-reglage">${nom ? h(t(nom)) + " " : ""}<code class="cle-env">${h(x.cle)}</code></label>
      <div><input type="text" id="rpe-${h(x.cle)}" data-rp-env="${h(x.cle)}" value="${h(x.propre)}" placeholder="${h(t("As in Settings ({0})", [x.defaut || t("empty")]))}"></div></div>`; }).join("")}</details>`;
}
async function changerEnvProjet(i) {
  const r = await action(api("projets/" + encodeURIComponent(etat.projet) + "/reglages", "POST", { cle: "env:" + i.dataset.rpEnv, valeur: i.value.trim() }));
  if (r) { i.defaultValue = i.value = i.value.trim(); etat.rp.env = r.env || etat.rp.env; } else i.value = i.defaultValue;
}
// a ticked connection moved up or down: its line moved, then saved as a tick is (the ticked ones in the page's order)
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-rp-ordre]"), l = b && b.closest(".rp-cx"), autre = l && (b.dataset.rpOrdre === "haut" ? l.previousElementSibling : l.nextElementSibling);
  if (!autre) return;
  if (b.dataset.rpOrdre === "haut") autre.before(l); else autre.after(l);
  changerReglageProjet(l.querySelector("[data-rp-connexion]"));
});
async function changerReglageProjet(sel) {
  const cx = sel.dataset.rpConnexion !== undefined, qi = sel.dataset.rpQi !== undefined, cle = cx ? "connexions" : qi ? "intelligent_cles" : sel.id.slice(3), z = $("#rp-liste");
  const valeur = cx || qi ? [...z.querySelectorAll(cx ? "[data-rp-connexion]:checked" : "[data-rp-qi]:checked")].map((x) => x.dataset.rpConnexion || x.dataset.rpQi).join(",") : sel.value;
  const p = cle === "permission" && valeur === "ignorer" ? await confirmerIgnorer(t("This project will act on its servers without asking you, dangerous commands and production deployments included. Choose it only for servers you can rebuild.")) : {};
  const r = p && await action(api("projets/" + encodeURIComponent(etat.projet) + "/reglages", "POST", { cle, valeur, confirmer: valeur === "ignorer", ...p }));
  if (r) { etat.rp.reglages = r.reglages; etat.rp.limites = r.limites || etat.rp.limites; }
  garderFocus(z, () => { z.innerHTML = lignesReglagesProjet(); }); // refused or cancelled: the value before comes back
  const zl = $("#rp-limites"); if (zl) zl.innerHTML = cartesLimites(etat.rp.limites, etat.projet); // the connections it may use: their cards
}

pages.projet = async () => {
  if (!etat.projet) await rafraichir(); // opened straight on this page: the project is known after the first refresh
  if (!etat.projet) return `<div class="vide"><p>${t("No project.")}</p><a class="btn btn-primaire" href="#nouveau">${t("New project")}</a></div>`;
  const cheminGestion = "projets/gestion?nom=" + encodeURIComponent(etat.projet), g = suivreDonnees(cheminGestion, await api(cheminGestion));
  const p = g.projet, dis = p.actif ? "disabled" : "";
  const decoches = Object.entries(g.decoches || {});
  setTimeout(() => majGitHub(), 0); // the GitHub block asks WSL: the last state known first, then updated
  return `<div class="gestion gestion-colonnes">
  ${p.actif ? `<div class="bloc gestion-large"><p class="attention">${t("The pilot is running: stop it to rename, move, archive or delete the project.")}</p></div>` : ""}
  <div class="gestion-col">
  ${await rendreReglagesProjet()}
  <div class="bloc" id="gh-bloc">${blocGitHubInitial()}</div>
  </div>
  <div class="gestion-col">
  <div class="bloc"><h2>${t("Name")}</h2>
      <div class="ligne"><input type="text" id="gp-nom" value="${h(p.nom)}"><button class="btn" data-gestion="renommer" ${dis}>${t("Rename")}</button></div>
      <p class="muet petit">${t("Only the name shown in Athanor: the folder keeps its name.")}</p>
    </div>
    <div class="bloc"><h2>${t("Folder")}</h2>
    <p><code>${h(p.dossier)}</code>${g.vide ? ` <span class="muet petit">(${t("empty")})</span>` : ""}</p>
    <label class="champ"><span>${t("Move or rename the folder, with everything in it (same drive)")}</span>
      <div class="ligne"><input type="text" id="gp-deplacer" value="${h(p.dossier)}"><button class="btn" data-gestion="deplacer" ${dis}>${t("Move")}</button></div></label>
    <label class="champ mt-2"><span>${t("Use another folder (created if needed): the plan and the requests come along, the milestones are checked against what it contains")}</span>
      <div class="ligne"><input type="text" id="gp-dossier" placeholder="${h(t("e.g. D:\\Dev\\my-site"))}"><button class="btn" type="button" data-parcourir="gp-dossier">${t("Browse…")}</button><button class="btn" data-gestion="dossier" ${dis}>${t("Use this folder")}</button></div></label>
    </div>
    <div class="bloc"><h2>${t("Milestones")}</h2>
      <p class="muet petit">${t("Athanor compares the ticked milestones with what the folder contains: in an empty folder nothing is done, and a milestone whose files are missing is unticked. When the files come back, it is ticked again by itself. Claude checks more thoroughly at the next start.")}</p>
      ${decoches.length ? `<ul class="petit">${decoches.map(([id, r]) => `<li><b>${h(id)}</b> <span class="muet">${h(t(r.startsWith("missing: ") ? "missing: {0}" : r, [r.slice(9)]))}</span></li>`).join("")}</ul>` : ""}
      ${g.reverifier ? `<p class="petit ok">${t("Claude checks the milestones at the next start.")}</p>` : ""}
      <div class="ligne"><button class="btn btn-petit" data-gestion="verifier" ${dis}>${t("Check now")}</button><button class="btn btn-petit" data-gestion="verifier-claude" ${dis}>${t("Have Claude check them at the next start")}</button></div>
    </div>
    <div class="bloc"><h2>${t("Archive")}</h2>
      <p class="muet petit">${t("An archived project leaves the project list and is never restarted. Bring it back at any time from “Archived projects”, at the bottom of the project list.")}</p>
      <button class="btn" data-gestion="archiver" ${dis}>${t("Archive the project")}</button>
    </div>
    <div class="bloc"><h2>${t("Delete")}</h2>
      <p class="muet petit">${t("The project leaves Studio, with its deployment, its follow-up and its own settings.")}</p>
      <button class="btn btn-danger" data-gestion="supprimer" data-dossier="${h(p.dossier)}" ${dis}>${t("Delete the project")}</button>
    </div>
  </div></div>`;
};

pages.archives = async () => {
  if (!etat.vue) await rafraichir();
  const l = ((etat.vue && etat.vue.projets) || []).filter((x) => x.archive);
  return `<div class="bloc gestion"><h2>${t("Archived projects")}</h2>
    <p class="muet petit">${t("Out of the project list and never restarted. Bring one back to work on it again.")}</p>
    ${l.length ? `<table class="tab tab-pile"><tbody>${l.map((p) => `<tr><td><b>${h(p.nom)}</b></td><td class="muet">${h(p.dossier)}</td><td class="droite"><div class="ligne fin">
      <button class="btn btn-petit" data-gestion="desarchiver" data-nom="${h(p.nom)}">${t("Bring back")}</button>
      <button class="btn btn-petit btn-danger" data-gestion="supprimer" data-nom="${h(p.nom)}" data-dossier="${h(p.dossier)}">${t("Delete")}</button></div></td></tr>`).join("")}</tbody></table>`
      : `<div class="vide">${t("No archived project.")}</div>`}
  </div>`;
};

// M299: what leaves with the project; its workshop or its folder only when ticked. "" when cancelled.
async function modeSuppressionProjet(nom, dossier) {
  let mode = "";
  const choix = await modaleSftp(t("Delete the project “{0}”?", [nom]), `<div class="mis-suppr">
    <p>${h(t("The project leaves Studio, with its deployment, its follow-up and its own settings."))}</p>
    <label class="case"><input type="checkbox" data-suppr="atelier"><span>${h(t("Also send its workshop (.athanor: plan, requests, log) to the recycle bin"))}</span></label>
    <label class="case"><input type="checkbox" data-suppr="dossier"><span>${h(t("Also send its whole folder to the recycle bin"))} <code class="petit">${h(dossier)}</code></span></label>
    <p class="muet petit">${h(t("With no box ticked, the folder and everything in it stay on your computer."))} ${h(t("Nothing is removed from the servers: what the project put online stays there."))}</p></div>`,
    [{ id: "", texte: t("Cancel") }, { id: "ok", texte: t("Delete the project"), danger: true }],
    { large: true, valider: async (b, el) => { mode = ["dossier", "atelier"].find((x) => el.querySelector(`[data-suppr="${x}"]:checked`)) || "liste"; return true; } });
  return choix === "ok" ? mode : "";
}
async function gererProjet(act, nom, bouton) {
  const corps = { nom, action: act };
  if (act === "renommer") corps.valeur = $("#gp-nom").value;
  if (act === "deplacer") corps.valeur = $("#gp-deplacer").value;
  if (act === "dossier") {
    corps.valeur = $("#gp-dossier").value;
    if (!corps.valeur.trim() || !(await confirmer(t("Work on “{0}” in {1} from now on? Its plan and requests come along; its milestones are checked against what this folder contains. The current folder stays as it is.", [nom, corps.valeur]), { ok: t("Use this folder") }))) return;
  }
  if (act === "verifier-claude") { corps.action = "verifier"; corps.mode = "claude"; }
  if (act === "archiver" && !(await confirmer(t("Archive “{0}”? It leaves the project list; bring it back at any time.", [nom]), { ok: t("Archive the project") }))) return;
  if (act === "supprimer") {
    corps.mode = await modeSuppressionProjet(nom, (bouton && bouton.dataset.dossier) || "");
    if (!corps.mode) return;
  }
  if (bouton) bouton.disabled = true;
  const r = act === "supprimer" ? await supprimerAvecBloquants(corps) : await action(api("projets/gestion", "POST", corps));
  if (bouton) bouton.disabled = false;
  if (!r) return;
  if (corps.action === "verifier") {
    const d = (r.decoches || []).length, c = (r.recoches || []).length;
    toast(d || c ? t("Milestones unticked: {0}, ticked again: {1}.", [d, c]) : t("The milestones match the folder."), "ok");
    if (corps.mode === "claude") toast(t("Claude checks the milestones at the next start."), "ok");
  }
  if (act === "renommer" && r.nom) etat.projet = r.nom;
  if ((act === "archiver" || act === "supprimer") && nom === etat.projet) { etat.projet = ""; etat.evenements = []; etat.dernierJournal = 0; }
  if (act === "desarchiver") { etat.projet = nom; etat.evenements = []; etat.dernierJournal = 0; }
  await rafraichir();
  if (act === "supprimer" && etat.page === "projet") { location.hash = "#global"; return; } // S17 (M317): back to the list, not onto another project
  if (act === "desarchiver" || act === "archiver" && etat.page === "projet") { location.hash = "#suivi"; return; }
  rendrePage();
}

// --- GitHub: the project's repository (athanor github). The sign-in is never kept: the repository gets
// its own key, valid for it alone and out of Claude's reach; the pilot pushes after each milestone.
function nomDepot(nom) {
  const s = String(nom || "").replace(/ /g, "-").replace(/[^A-Za-z0-9._-]/g, "").replace(/^[.-]+|[.-]+$/g, "").slice(0, 100);
  return s || "athanor-project";
}
// v: the choice already made (a mission card, M264: {github: "" | lier | creer, depot, sans_pousse, atelier})
function choixGitHub(pre, nomPropose, v) {
  const mode = v ? v.github || "" : pre === "gh" ? "creer" : "", coche = (x) => mode === x ? " checked" : "";
  return `${pre !== "gh" ? `<label class="radio"><input type="radio" name="${pre}-gh" value=""${coche("")}> ${t("No GitHub for now")}</label>` : ""}
    <label class="radio"><input type="radio" name="${pre}-gh" value="creer"${coche("creer")}> ${t("Create a private repository")}</label>
    <input type="text" class="gh-champ" id="${pre}-gh-nom" placeholder="${h(nomPropose)}" value="${h(v && mode === "creer" && v.depot !== nomPropose ? v.depot || "" : "")}" aria-label="${h(t("Create a private repository"))}">
    <label class="radio"><input type="radio" name="${pre}-gh" value="existant"${coche("lier")}> ${t("Use one of my repositories")}</label>
    <input type="text" class="gh-champ" id="${pre}-gh-depot" placeholder="${h(t("OWNER/NAME, e.g. octocat/my-site"))}" value="${h(mode === "lier" ? v.depot || "" : "")}" aria-label="${h(t("Use one of my repositories"))}">
    ${caseAuto(`id="${pre}-gh-auto"`, !(v && v.sans_pousse))}
    ${caseAtelier(`id="${pre}-gh-atelier"`, !!(v && v.atelier))}
    ${(etat.ghConnexion || {}).connecte ? `<p class="muet petit">${etat.ghConnexion.acces_garde ? t("This computer is connected to GitHub as {0}: one of your repositories is linked at once, and a new one is created at once too (the access is kept).", [h(etat.ghConnexion.login)]) : t("This computer is connected to GitHub as {0}: one of your repositories is linked at once; creating a new one opens a sign-in.", [h(etat.ghConnexion.login)])}</p>`
      : pre !== "gh" && !(pre === "nm" && !mode) ? `<p class="attention petit" data-avis-connexion>${t("To link a project, connect this computer to GitHub first, once (Settings › Options › GitHub).")} <button class="btn btn-petit" type="button" data-connexion-gh="connecter">${t("Connect to GitHub")}</button></p>` : ""}`;
}
// the workshop shared on GitHub: for someone who takes the project over with their Athanor (off by default)
const caseAuto = (attribut, coche) => `<label class="interrupteur"><input type="checkbox" ${attribut} ${coche ? "checked" : ""}><span>${t("Push automatically after each milestone")}</span></label>`;
function caseAtelier(attribut, coche) {
  return `<label class="interrupteur"><input type="checkbox" ${attribut} ${coche ? "checked" : ""}><span>${t("Share the workshop (.athanor/) on GitHub")}</span></label>
    <p class="muet petit">${t("For a repository shared with someone who goes on with the project in their own Athanor (git pull): the plan, the requests, the log and the documents go into the commits. Never secrets.env, the raw logs nor the pilot's state. To build it with several computers at once: Overview › Other computers (it switches this on). Unticked later, the workshop leaves the next push.")} ${lienGuide("pcs")}</p>`;
}
// depotSaisi: OWNER/NAME from what was typed (or the repository's address as GitHub shows it), "" if invalid
function depotSaisi(x) {
  const v = String(x || "").trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//i, "").replace(/^git@github\.com:/i, "").replace(/\/+$/, "").replace(/\.git$/i, "");
  return /^[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9._-]{1,100}$/.test(v) ? v : "";
}
// nomDepuisDepot: a project name from a repository ("octo/my_site.v2" → "my-site-v2")
function nomDepuisDepot(x) {
  const d = depotSaisi(x); if (!d) return "";
  return d.split("/")[1].replace(/[^A-Za-z0-9 -]+/g, "-").replace(/-+/g, "-").replace(/^-|-$/g, "").slice(0, 60);
}
// null: no GitHub; false: incomplete or invalid (said in a toast); else what to send to /api/github
function lireChoixGitHub(pre, nomProjet) {
  const mode = (document.querySelector(`input[name=${pre}-gh]:checked`) || {}).value || "";
  if (!mode) return null;
  const auto = !!($("#" + pre + "-gh-auto") || {}).checked;
  const atelier = !!($("#" + pre + "-gh-atelier") || {}).checked;
  if (mode === "creer") {
    const tape = $("#" + pre + "-gh-nom").value.trim();
    const valeur = tape ? nomDepot(tape) : nomDepot(nomProjet);
    if (tape && valeur !== tape) $("#" + pre + "-gh-nom").value = valeur; // spaces and accents become a valid name
    return { action: "lier", mode, valeur, auto, atelier };
  }
  // OWNER/NAME, or the repository's address as GitHub shows it
  const v = $("#" + pre + "-gh-depot").value.trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//i, "").replace(/^git@github\.com:/i, "").replace(/\/+$/, "").replace(/\.git$/i, "");
  if (!/^[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9._-]{1,100}$/.test(v)) { toast(t("Write the repository as OWNER/NAME (e.g. octocat/my-site)."), "erreur"); return false; }
  return { action: "lier", mode, valeur: v, auto, atelier };
}
// Author of the commits (name, email proposed from the GitHub account) and Claude as co-author or not.
function rendreAuteur(id) {
  id = id || {};
  const emails = id.emails || [];
  const libelle = (e) => e.genre === "noreply" ? t("{0} (private GitHub address, recommended)", [e.email]) : e.genre === "github" ? t("{0} (GitHub account)", [e.email]) : t("{0} (git settings)", [e.email]);
  const choisi = id.email || (emails[0] && emails[0].email) || "";
  const connu = emails.some((e) => e.email === choisi);
  return `<label class="interrupteur"><input type="checkbox" data-gh-coauteur ${id.sans_coauteur ? "checked" : ""}><span>${t("Commit without Claude as co-author (no “Co-Authored-By: Claude” line in the commits)")}</span></label>
    <div class="gh-auteur"><div class="muet petit">${t("Author of the commits")}</div>
      <div class="ligne"><input type="text" id="gh-auteur-nom" list="gh-noms" value="${h(id.nom || (id.noms || [])[0] || "")}" placeholder="${h(t("Your name"))}">
        <select id="gh-auteur-email">${emails.map((e) => `<option value="${h(e.email)}" ${e.email === choisi ? "selected" : ""}>${h(libelle(e))}</option>`).join("")}<option value="" ${connu ? "" : "selected"}>${t("Other email…")}</option></select></div>
      <input type="text" inputmode="email" class="gh-champ" id="gh-auteur-autre" value="${h(connu ? "" : choisi)}" placeholder="${h(t("you@example.com"))}" ${connu ? "hidden" : ""}>
      <datalist id="gh-noms">${(id.noms || []).map((n) => `<option value="${h(n)}">`).join("")}</datalist>
      <div class="ligne"><button class="btn btn-petit" data-gh="identite">${t("Save the author")}</button>${id.defini ? "" : `<span class="muet petit">${t("Not chosen yet for this project: the commits use your last choice, else your git settings, else “Athanor”.")}</span>`}</div></div>`;
}
const LIBELLES_GH = { ok: "Last push", bloque: "Push blocked", rejete: "Push refused", erreur: "Push failed", attente: "Waiting for a first commit" };
function rendreGitHub(r) {
  if (r.erreur) return `<h2>GitHub</h2><p class="bloque petit">${h(t(r.erreur))}</p><button class="btn btn-petit" data-gh="actualiser">${t("Refresh")}</button>`;
  const g = r.github || {}, d = g.dernier;
  const manque = !g.gh || !g.ssh ? `<p class="attention petit">${t("The GitHub CLI or OpenSSH is missing in Linux: open the check and repair “Basic Linux packages”.")} <a href="#sante">${t("Open the check")}</a></p>` : "";
  const cx = g.connexion_pc || {};
  if (!g.lie) return `<h2>GitHub</h2>
    <p class="muet petit">${t("Send the project's commits to one of your GitHub repositories, by itself after each milestone.")} ${lienGuide("github")}</p>${manque}
    <div class="gh-etape ${cx.connecte ? "faite" : ""}"><b>1. ${t("This computer connected to GitHub")}</b>${cx.connecte ? `<p class="ok petit m0">${ic("ok")} ${t("Connected as {0}", [h(cx.login)])}</p>`
      : `<p class="petit m0">${t("Once per computer: Athanor then links any repository your account can push to (yours, or one you are a collaborator of).")}</p><div class="ligne"><button class="btn btn-primaire" data-connexion-gh="connecter">${t("Connect to GitHub")}</button></div>`}</div>
    <div class="gh-etape"><b>2. ${t("Repository")}</b>${choixGitHub("gh", r.nom_propose || "")}</div>
    <div class="gh-etape"><b>3. ${t("Commits")}</b>${rendreAuteur(g.identite)}</div>
    <div class="gh-etape"><b>4. ${t("Link")}</b>
      <div class="ligne"><button class="btn ${cx.connecte ? "btn-primaire" : ""}" data-gh="lier" ${cx.connecte ? "" : "disabled"}>${t("Link to GitHub")}</button><button class="btn btn-petit" data-gh="actualiser">${t("Refresh")}</button></div>
      ${cx.connecte ? "" : `<p class="muet petit">${t("Connect this computer to GitHub first (step 1).")}</p>`}</div>`;
  const cls = !d ? "" : d.resultat === "ok" ? "ok" : d.resultat === "attente" ? "muet" : "bloque";
  const quand = d && d.quand ? String(d.quand).replace("T", " ").slice(0, 16) : "";
  const test = etat.ghTest && etat.ghTest.projet === etat.projet ? `<p class="petit ${etat.ghTest.ok ? "ok" : "bloque"}">${etat.ghTest.ok ? ic("ok") : ic("croix")} ${h(t(etat.ghTest.message_key || "", etat.ghTest.args || []))}</p>${!etat.ghTest.ok && etat.ghTest.detail ? `<p class="muet petit"><code>${h(etat.ghTest.detail)}</code></p>` : ""}` : "";
  return `<h2>GitHub</h2>${manque}
    <p class="gh-statut"><span class="ok">${ic("ok")}</span> ${t("Linked to")} <b>${h(g.depot)}</b> · ${t("branch")} <code>${h(g.branche)}</code>${g.compte ? ` · ${t("account")} ${h(g.compte)}` : ""} <button class="btn btn-petit" data-gh="ouvrir">${t("Open on GitHub")}</button></p>
    <div class="ligne"><button class="btn" data-gh="tester">${t("Test the connection")}</button><button class="btn" data-gh="pousser">${t("Push now")}</button><button class="btn btn-primaire" data-gh="wip" title="${h(t("Commits what is in the folder now (“M3: … (in progress)”) and pushes it, without Claude: someone else can take over, even with no quota left."))}">${t("Save and push the work in progress")}</button>${d && d.resultat === "bloque" && d.sha ? `<button class="btn btn-danger" data-gh="malgre" data-sha="${h(d.sha)}">${t("Push anyway")}</button>` : ""}</div>
    <p class="muet petit">${t("Commits what is in the folder now (“M3: … (in progress)”) and pushes it, without Claude: someone else can take over, even with no quota left.")}</p>
    ${g.equipe ? "" : `<div class="ligne mt-1"><button class="btn" data-gh="recuperer">${t("Get GitHub's work")}</button></div>
    <p class="muet petit">${t("Working on this repository in turns with someone else: brings in what they pushed (as git pull would), before you start the pilot. Athanor also checks it when you press Start.")}</p>`}
    ${test}
    ${(d && d.resultat === "rejete" && /has commits the project does not have/.test(d.modele || "")) || (etat.ghTest && etat.ghTest.projet === etat.projet && /has commits the project does not have/.test(etat.ghTest.message_key || "")) ? `<div class="ligne mt-1"><button class="btn btn-primaire" data-gh="resoudre">${t("Sort it out with GitHub's branch…")}</button></div>` : ""}
    ${d ? `<div class="gh-dernier"><b class="${cls}">${h(t(LIBELLES_GH[d.resultat] || d.resultat))}</b> <span class="muet petit">${h(quand)}${d.commit ? " · " + h(d.commit) : ""}</span>
      <div class="petit">${h(t(d.modele || d.message || "", d.args || []))}</div>
      ${(d.fichiers || []).length ? `<ul class="petit">${d.fichiers.map((x) => `<li><code>${h(x.f)}</code> — ${h(t(x.genre))}</li>`).join("")}</ul>` : ""}</div>`
      : `<p class="muet petit">${t("Nothing pushed yet.")}</p>`}
    ${caseAuto("data-gh-auto", g.auto)}
    ${caseAtelier("data-gh-atelier", g.atelier)}
    ${rendreAuteur(g.identite)}
    <label class="champ mt-2"><span>${t("GitHub branch")}</span><div class="ligne"><input type="text" id="gh-branche" value="${h(g.branche)}"><button class="btn btn-petit" data-gh="branche">${t("Change")}</button></div></label>
    <p class="muet petit">${g.connexion ? t("Athanor pushes with this computer's connection to GitHub ({0}), out of Claude's reach (Settings › Options › GitHub). It never overwrites what is on GitHub and checks every push for secrets (keys, tokens, .env files).", [h((g.connexion_pc || {}).login || g.compte || "")]) : g.cle_compte ? t("The key Athanor pushes with is on your GitHub account (you are a collaborator of this repository): it stays out of Claude's reach, and you can remove it in GitHub's Settings › SSH and GPG keys. Athanor never overwrites what is on GitHub and checks every push for secrets (keys, tokens, .env files).") : t("The key Athanor pushes with works for this repository only and stays out of Claude's reach. Athanor never overwrites what is on GitHub and checks every push for secrets (keys, tokens, .env files).")}</p>
    ${g.connexion ? "" : `<div class="gh-ancienne-cle"><p class="attention petit m0">${t("This project still pushes with a key of its own, from an older version of Athanor. Move it to this computer's connection to GitHub: one key for every project, nothing to link again.")}</p>
      <div class="ligne">${cx.connecte ? `<button class="btn btn-petit btn-primaire" data-gh="connexion">${t("Use my GitHub connection")}</button>` : `<button class="btn btn-petit btn-primaire" data-connexion-gh="connecter">${t("Connect to GitHub")}</button>`}</div></div>`}
    <div class="ligne"><button class="btn btn-petit" data-gh="actualiser">${t("Refresh")}</button><button class="btn btn-petit btn-danger" data-gh="delier">${t("Unlink")}</button></div>`;
}
// the GitHub block: the last state known is shown at once (WSL can take a while to answer), then updated
function blocGitHubInitial() {
  const c = (etat.ghCache || {})[etat.projet];
  if (c) return rendreGitHub(c) + `<p class="muet petit gh-maj">${t("Updating…")}</p>`;
  return `<h2>GitHub</h2><p class="muet petit gh-maj">${t("Loading…")}</p><button class="btn btn-petit" data-gh="actualiser">${t("Refresh")}</button>`;
}
async function majGitHub(jusqua) {
  clearTimeout(etat.ghMinuteur);
  // a later call (another page render, another click) takes over; a running follow-up is kept
  const n = etat.ghNumero = (etat.ghNumero || 0) + 1;
  if (!jusqua && etat.ghSuivi && etat.ghSuivi.projet === etat.projet && Date.now() < etat.ghSuivi.jusqua) jusqua = etat.ghSuivi.jusqua;
  // the page is still being built (its other blocks are awaited): the block comes a moment later
  for (let i = 0; i < 100 && !$("#gh-bloc") && etat.page === "projet" && n === etat.ghNumero; i++) await new Promise((r) => setTimeout(r, 100));
  if (!$("#gh-bloc") || etat.page !== "projet" || n !== etat.ghNumero) return;
  const nom = etat.projet;
  // WSL slow to answer: say so, with the Refresh button already there
  const lent = setTimeout(() => { const m = $("#gh-bloc .gh-maj"); if (m && n === etat.ghNumero) m.textContent = t("Still waiting for WSL (it may be starting)…"); }, 12000);
  const r = await api("github").catch((e) => ({ erreur: e.message }));
  clearTimeout(lent);
  if (!r.erreur) { etat.ghCache = etat.ghCache || {}; etat.ghCache[nom] = r; if (r.github && r.github.connexion_pc) etat.ghConnexion = r.github.connexion_pc; }
  const bloc = $("#gh-bloc");
  if (n !== etat.ghNumero || !bloc || etat.projet !== nom || etat.page !== "projet") return;
  const saisis = {}; bloc.querySelectorAll("input[id]").forEach((i) => { saisis[i.id] = i.type === "checkbox" ? i.checked : i.value; });
  const choix = (bloc.querySelector("input[name=gh-gh]:checked") || {}).value;
  bloc.innerHTML = rendreGitHub(r);
  bloc.querySelectorAll("input[id]").forEach((i) => { if (i.id in saisis && i.id !== "gh-branche") { if (i.type === "checkbox") i.checked = saisis[i.id]; else i.value = saisis[i.id]; } });
  if (choix) { const c = bloc.querySelector(`input[name=gh-gh][value="${choix}"]`); if (c) c.checked = true; }
  const g = r.github || {};
  // after "Link": the window is the user's; the block follows until the link and its first push are there
  if (jusqua && Date.now() < jusqua && !(g.lie && g.dernier)) etat.ghMinuteur = setTimeout(() => majGitHub(jusqua), 4000);
  else etat.ghSuivi = null;
}
function lireAuteur() {
  const sel = $("#gh-auteur-email");
  return { nom: ($("#gh-auteur-nom") || {}).value || "", email: (sel && sel.value) || ($("#gh-auteur-autre") || {}).value || "", sans_coauteur: !!(document.querySelector("[data-gh-coauteur]") || {}).checked };
}
async function actionGitHub(act, b) {
  if (act === "actualiser") return majGitHub();
  if (act === "recuperer") {
    b.disabled = true; b.textContent = t("Getting GitHub's work…");
    const r = await recupererGitHub();
    if (r && r.resultat === "bloque" && r.sans_lien) { await majGitHub(); return resoudreBrancheGitHub(); }
    if (r) annoncerRecuperation(r);
    return majGitHub();
  }
  if (act === "resoudre") return resoudreBrancheGitHub();
  if (act === "tester") {
    b.disabled = true; b.textContent = t("Testing…");
    const r = await api("github", "POST", { action: "tester" }).catch((e) => { toast(e.message, "erreur"); return null; });
    if (r) { etat.ghTest = Object.assign({ projet: etat.projet }, r); toast(t(r.message_key || "", r.args || []), r.ok ? "ok" : "erreur"); }
    return majGitHub();
  }
  const corps = { action: act };
  if (act === "lier") { const c = lireChoixGitHub("gh", etat.projet); if (!c) return; Object.assign(corps, c); }
  if (act === "branche") corps.valeur = $("#gh-branche").value;
  if (act === "malgre") corps.valeur = b.dataset.sha || "";
  if (act === "identite") Object.assign(corps, lireAuteur());
  if (act === "malgre" && !(await confirmer(t("Push anyway? What Athanor flagged becomes readable on GitHub, in the history, even if it is deleted later. Only do it if these are not real secrets."), { ok: t("Push anyway"), danger: true }))) return;
  if (act === "delier" && !(await confirmer(t("Unlink “{0}” from GitHub? Nothing is deleted on GitHub: Athanor deletes its key and stops pushing.", [etat.projet]), { ok: t("Unlink"), danger: true }))) return;
  b.disabled = true;
  if (act === "pousser" || act === "malgre" || act === "wip") b.textContent = t("Pushing…");
  if (act === "lier" || act === "connexion") b.textContent = t("Linking…");
  const r = await action(api("github", "POST", corps));
  b.disabled = false;
  if (r && r.lie_compte) { await resultatLierCompte(r, corps); return majGitHub(); }
  if (r && r.cree) { toast(t("Private repository created and linked: {0}", [r.cree]), "ok"); return majGitHub(); }
  if (r && r.enregistre) toast(t("Saved: {0}", [r.enregistre]), "ok");
  if (r && r.github && r.github.dernier) { const d = r.github.dernier; toast(t(d.modele || d.message || "", d.args || []), d.resultat === "ok" ? "ok" : "erreur"); }
  if (act === "lier" && r) etat.ghSuivi = { projet: etat.projet, jusqua: Date.now() + 5 * 60000 };
  majGitHub();
}

// joining a project other computers already build (pcs.go): its repository, a new folder, one window
function formulaireRejoindre() {
  return `<div class="bloc"><h2>${t("Join a project")}</h2>
      <p class="intro petit">${t("This computer joins a project other computers already build through its GitHub repository: it gets its request, its plan and its work, then builds milestones with them.")} ${lienGuide("pcs")}</p>
      <label class="champ"><span>${t("GitHub repository")}</span><input type="text" id="rj-depot" placeholder="${h(t("OWNER/NAME, e.g. octocat/my-site"))}" autocomplete="off"></label>
      <label class="champ"><span>${t("Branch")}</span><input type="text" id="rj-branche" value="main" autocomplete="off"></label>
      <label class="champ"><span>${t("Name")}</span><input type="text" id="np-nom" placeholder="${h(t("the repository's name"))}"></label>
      <label class="champ"><span>${t("Folder of the project on this computer")}</span>${champDossier("np-dossier", "", t("e.g. D:\\Dev\\watch-store"), true)}</label>
      <p class="muet petit">${t("A new or empty folder: the team's files arrive in it.")}</p>
      ${(etat.ghConnexion || {}).connecte ? `<p class="ok petit">${ic("ok")} ${t("This computer is connected to GitHub as {0}: the project arrives at once.", [h(etat.ghConnexion.login)])}</p>`
        : `<p class="attention petit" data-avis-connexion>${t("First, connect this computer to GitHub (once): with the account the repository's owner added as a collaborator.")} <button class="btn btn-petit" type="button" data-connexion-gh="connecter">${t("Connect to GitHub")}</button></p>`}
      <button class="btn btn-primaire" id="rj-rejoindre" ${(etat.ghConnexion || {}).connecte ? "" : "disabled"}>${t("Join the project")}</button>
    </div>`;
}
const ongletsNouveau = () => `<div class="onglets"><button class="${etat.npRejoindre ? "" : "actif"}" data-np-mode="nouveau">${t("New project")}</button><button class="${etat.npRejoindre ? "actif" : ""}" data-np-mode="rejoindre">${t("Join a project")}</button></div>`;
// the project's settings beside the form (the block of Manage › Working mode): chosen here, sent once the
// project exists
pages.nouveau = async () => {
  connexionConnueGH();
  if (!etat.npMode) { const m = await api("mode?defaut=1").catch(() => null); if (m) etat.npMode = { ...m, duree_max: -1 }; }
  etat.npParent = ((await api("dossiers?neuf=1").catch(() => null)) || {}).chemin || ""; etat.npDossierAuto = "";
  return pageNouveau();
};
// S2 (M317): the folder proposed for a new project, next to the most recent one; it follows the name until the
// folder field is edited
const dossierNeuf = (nom) => { const p = (etat.npParent || "").replace(/[\\/]+$/, ""); return p && nom.trim() ? p + (p.includes("\\") ? "\\" : "/") + nom.trim() : ""; };
// as in 2.x: the form, and this project's settings in their own column beside it (under it on a narrow window)
const pageNouveau = () => `${ongletsNouveau()}<div class="${etat.npRejoindre || !etat.npMode ? "page-etroite" : "np-colonnes"}">
    ${etat.npRejoindre ? formulaireRejoindre() : `<div class="bloc"><h2>${t("New project")}</h2>
      <p class="intro petit">${t("A project = a development folder, anywhere on the PC (existing or new). The tool only adds a .athanor subfolder (request, plan, log, checks): delete it at the end and the project is clean.")}</p>
      <label class="champ"><span>${t("Name")}</span><input type="text" id="np-nom" placeholder="${h(t("e.g. watch-store"))}"></label>
      <label class="champ"><span>${t("Development folder")}</span>${champDossier("np-dossier", "", t("e.g. D:\\Dev\\watch-store"))}</label>
      <label class="champ"><span>${t("What you want (you can complete it later)")}</span><textarea id="np-demande" rows="7" placeholder="${h(t("Describe the expected result, for whom, on which platform. Technologies are free unless you impose one."))}"></textarea></label>
      ${barreAmeliorer("np-demande")}
      ${zonePieces("np")}
      <div class="champ gh-nouveau"><span>GitHub</span>${choixGitHub("np", nomDepot(""))}</div>
      <button class="btn btn-primaire" id="np-creer">${t("Create the project")}</button>
    </div>${etat.npMode ? `<section class="bloc np-reglages" aria-labelledby="np-t-reglages"><h2 class="m0" id="np-t-reglages">${t("Project settings")}</h2>
      <p class="muet petit m0">${t("This project's settings: you can change them later in Manage.")}</p><div id="np-mode">${blocMode(etat.npMode)}</div></section>` : ""}`}
  </div>`;

// champDossier: a folder field with its Browse… button (the system's dialog, or Athanor's picker)
function champDossier(id, valeur, exemple, rejoindre, titre) {
  return `<div class="ligne champ-dossier"><input type="text" id="${id}" value="${h(valeur || "")}" placeholder="${h(exemple || "")}"><button class="btn" type="button" data-parcourir="${id}" ${rejoindre ? "data-parcourir-rejoindre" : ""} ${titre ? `data-titre="${h(titre)}"` : ""}>${t("Browse…")}</button></div>`;
}
// parcourir: the folder chosen goes into the field; to join a project, a folder with files gets a new
// folder inside it, named after the project (the team's files arrive in an empty one)
async function parcourir(b) {
  const champ = $("#" + b.dataset.parcourir); if (!champ || b.disabled) return;
  b.disabled = true;
  let r = null;
  try {
    if (!(etat.vue || {}).distant) r = await api("dossiers/choisir", "POST", { depart: champ.value.trim(), titre: b.dataset.titre || t("Choose the project's folder") }).catch((e) => { toast(e.message, "erreur"); return { annule: true }; });
    if (!r || r.indisponible) r = await selecteurDossier(champ.value.trim(), b.dataset.titre);
  } finally { b.disabled = false; }
  if (!r || !r.chemin) return;
  let chemin = r.chemin;
  if (b.hasAttribute("data-parcourir-rejoindre") && !r.vide) {
    const nom = ($("#np-nom") && $("#np-nom").value.trim()) || nomDepuisDepot(($("#rj-depot") || {}).value) || "project";
    chemin = chemin.replace(/[\\/]+$/, "") + (chemin.includes("\\") ? "\\" : "/") + nom;
  }
  champ.value = chemin;
  champ.dispatchEvent(new Event("input", { bubbles: true }));
}
document.addEventListener("click", (ev) => { const b = ev.target.closest("[data-parcourir]"); if (b) { ev.preventDefault(); parcourir(b); } });
// selecteurDossier: Athanor's own folder picker, in a dialog (no system dialog, or from a phone)
function selecteurDossier(depart, titre) {
  const fond = $("#selecteur-dossier");
  $("#sd-titre").textContent = titre || t("Choose the project's folder");
  fond.querySelector('[data-sd="annuler"]').textContent = t("Cancel");
  fond.querySelector('[data-sd="ok"]').textContent = t("Use this folder");
  fond.querySelector('[data-sd="nouveau"]').textContent = t("New folder");
  fond.querySelector('[data-sd="creer"]').textContent = t("Create");
  const nom = $("#sd-nom"), erreur = $("#sd-erreur");
  nom.placeholder = t("Name of the new folder"); nom.value = "";
  $("#sd-nouveau").hidden = erreur.hidden = true;
  fond.hidden = false;
  let courant = null;
  const montrer = async (chemin) => {
    const r = await api("dossiers?chemin=" + encodeURIComponent(chemin || "")).catch(() => null); if (!r) return;
    courant = r; erreur.hidden = true;
    $("#sd-chemin").textContent = r.chemin;
    $("#sd-racines").innerHTML = r.racines.map((x) => `<button class="btn btn-petit" data-chemin="${h(x.chemin)}">${x.nom === "~" ? t("Home folder") : h(x.nom)}</button>`).join("");
    $("#sd-explorateur").innerHTML = (r.parent ? `<div class="parent" data-chemin="${h(r.parent)}">${ic("haut")} ${t("parent folder")}</div>` : "") + (r.dossiers.map((d) => `<div data-chemin="${h(d.chemin)}">${h(d.nom)}/</div>`).join("") || `<div class="muet">${t("No subfolder.")}</div>`);
  };
  montrer(depart);
  // a new folder in the one shown, then opened: "Use this folder" takes it
  const creer = async () => {
    if (!courant || !nom.value.trim()) return nom.focus();
    const r = await api("dossiers", "POST", { dans: courant.chemin, nom: nom.value.trim() }).catch((e) => { erreur.textContent = e.message; erreur.hidden = false; return null; });
    if (r) { nom.value = ""; $("#sd-nouveau").hidden = true; montrer(r.chemin); }
  };
  return new Promise((resoudre) => {
    const fin = (v) => { fond.hidden = true; fond.onclick = null; document.removeEventListener("keydown", clavier, true); resoudre(v); };
    const clavier = (e) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); fin(null); }
      if (e.key === "Enter" && e.target === nom) { e.preventDefault(); creer(); }
    };
    fond.onclick = (e) => {
      const c = e.target.closest("[data-chemin]"); if (c) return montrer(c.dataset.chemin);
      const b = e.target.closest("[data-sd]");
      if (b && b.dataset.sd === "nouveau") { $("#sd-nouveau").hidden = false; nom.focus(); return; }
      if (b && b.dataset.sd === "creer") return creer();
      if (b) return fin(b.dataset.sd === "ok" && courant ? { chemin: courant.chemin, vide: !!courant.vide } : null);
      if (e.target === fond) fin(null);
    };
    document.addEventListener("keydown", clavier, true);
  });
}

// --- team
// A tree: the project lead and the parallel workers (the Claude sessions of the cycle), each with the
// sub-agents it called. A click on a sub-agent shows the brief it received and the report it handed back.
const ROLES = {
  architect: "Requirements, architecture and the milestone plan",
  creator: "Content: story, world, dialogue, texts, generated assets",
  developer: "One precise development task, with its tests",
  tester: "Automated tests, screenshots, bug reports",
  critic: "Uses the result like a demanding end user",
  executor: "Mechanical work, on the cheap model",
  scout: "Reads and summarises one question for the framing",
};
function modeleLisible(m) {
  if (!m) return "";
  if (String(m).toLowerCase() === "auto") return t("chosen by the lead");
  const n = String(m).replace(/^claude-/, "").replace(/\[.*\]$/, "").replace(/-\d{8}$/, "");
  const [nom, ...v] = n.split("-");
  return nom.charAt(0).toUpperCase() + nom.slice(1) + (v.length ? " " + v.join(".") : "");
}
function dureeLisible(ms) { return ms >= 60000 ? Math.round(ms / 60000) + " min" : Math.max(1, Math.round(ms / 1000)) + " s"; }
const LIBELLES_STATUT = { travaille: "working", attend: "waiting", termine: "finished", disponible: "available", arrete: "stopped" };
const pastille = (st) => `<span class="pastille ${h(st)}">${t(LIBELLES_STATUT[st] || st)}</span>`;

// what an agent did lately, live: its last actions and how long ago the last one was (a long build or
// test run says nothing for minutes: the agent is still at work)
function activiteVivante(a) {
  if (a.statut !== "travaille" && a.statut !== "attend") return "";
  const depuis = a.derniere ? Math.max(0, Math.round(Date.now() / 1000 - a.derniere)) : null;
  const age = depuis === null ? "" : depuis < 60 ? t("last action {0} s ago", [depuis]) : t("last action {0} min ago", [Math.floor(depuis / 60)]);
  const icone = { outil: ic("lecture"), texte: "•", sous_agent: "»" };
  const liste = (a.actions || []).slice(-5).map((x) => `<li><span class="muet">${h(x.heure)}</span> ${icone[x.genre] || "•"} ${h(t(x.texte))}</li>`).join("");
  const long = depuis !== null && depuis >= 120 && a.statut === "travaille" ? ` · ${t("a long command may be running (a build, tests): it is still working")}` : "";
  return `<div class="vivant">${age ? `<div class="muet petit">${age}${long}</div>` : ""}${liste ? `<ul class="actions-agent">${liste}</ul>` : ""}</div>`;
}

function rendreAppel(a) {
  const cle = "agent:" + a.id, ouvert = etat.ouverts.has(cle);
  const meta = [a.duree_ms && dureeLisible(a.duree_ms), modeleLisible(a.modele)].filter(Boolean).join(" · ");
  const chiffres = [a.outils && (a.outils === 1 ? t("1 tool") : t("{0} tools", [a.outils])), a.jetons && fmtTokens(a.jetons) + " tokens"].filter(Boolean).join(" · ");
  return `<div class="appel ${h(a.statut)} ${ouvert ? "ouvert" : ""}" data-agent-cle="${h(cle)}">
    <div class="appel-ligne"><span class="avatar petit">${h((a.nom || "?").charAt(0).toUpperCase())}</span>
      <div class="appel-corps"><div class="appel-tete"><span class="appel-nom">${h(a.nom)}</span> ${pastille(a.statut)}${meta ? ` <span class="appel-meta">· ${h(meta)}</span>` : ""}</div>
        ${a.mission ? `<div class="appel-mission">${h(a.mission)}</div>` : ""}
        ${a.statut === "travaille" && a.activite ? `<div class="activite">${h(t(a.activite))}</div>` : ""}
        ${activiteVivante(a)}</div>
      <span class="jalon-chevron">${ouvert ? ic("bas") : ic("droite")}</span></div>
    ${ouvert ? `<div class="appel-details">
      ${a.bulle && a.statut !== "termine" ? `<div class="bulle">${h(a.bulle.length > 700 ? a.bulle.slice(0, 700) + "…" : a.bulle)}</div>` : ""}
      ${a.consigne ? `<div><div class="muet petit">${t("Brief it was given")}</div><pre class="texte-agent">${h(a.consigne)}</pre></div>` : ""}
      ${a.rapport ? `<div><div class="muet petit">${t("Report it handed back")}</div><pre class="texte-agent">${h(a.rapport)}</pre></div>` : a.statut === "termine" ? "" : `<div class="muet petit">${a.statut === "arrete" ? t("Stopped before handing back a report.") : t("No report yet: it is still working.")}</div>`}
      ${chiffres ? `<div class="muet petit">${h(chiffres)}</div>` : ""}
    </div>` : ""}
  </div>`;
}

function rendreSession(a, appels, nom, mission, avatar) {
  const cleR = "rapport:" + a.id, rapportOuvert = etat.ouverts.has(cleR);
  const meta = [a.statut !== "disponible" && (a.tours === 1 ? t("1 turn") : t("{0} turns", [a.tours || 0])), a.contexte && fmtTokens(a.contexte) + " tokens", modeleLisible(a.modele)].filter(Boolean).join(" · ");
  const fini = a.statut === "termine" && a.rapport, long = fini && a.rapport.length > 600;
  return `<div class="agent ${h(a.genre || "")} ${h(a.statut)}">
    <div class="agent-tete"><div class="avatar">${h(avatar)}</div>
      <div class="agent-identite"><div class="agent-nom">${h(nom)} ${pastille(a.statut)}</div>
        ${mission ? `<div class="agent-mission" title="${h(mission)}">${h(mission)}</div>` : ""}
        ${meta ? `<div class="agent-meta">${h(meta)}</div>` : ""}</div></div>
    ${!fini && a.activite && a.statut !== "disponible" ? `<div class="activite">${h(t(a.activite))}</div>` : ""}
    ${!fini ? activiteVivante(a) : ""}
    ${!fini && a.bulle ? `<div class="bulle">${h(a.bulle.length > 700 ? a.bulle.slice(0, 700) + "…" : a.bulle)}</div>` : ""}
    ${fini ? `<div class="rapport-session" data-agent-cle="${h(cleR)}"><div class="muet petit">${a.genre === "chef" ? t("End of the cycle") : t("Report to the project lead")}</div>
      ${rapportOuvert ? `<pre class="texte-agent">${h(a.rapport)}</pre>` : `<div class="bulle">${h(long ? a.rapport.slice(0, 600) + "…" : a.rapport)}</div>`}
      ${long ? `<span class="rapport-tete petit">${rapportOuvert ? t("Show less") : t("Read it all")}</span>` : ""}</div>` : ""}
    ${appels.length ? `<div class="appels"><div class="appels-titre">${t("Sub-agents called ({0})", [appels.length])}</div>${appels.map(rendreAppel).join("")}</div>` : ""}
  </div>`;
}

// ----------------------------------------------------------------------------- For you: tasks only the user can do
// Claude hands over what it cannot do itself (an account, a payment, a code, a key…); the user answers
// "done" (with a text, files, secret values) or "skip" (Claude finds another way), and sees Claude's verdict.
// Links in Claude's text open in the default browser (POST /api/lien), never inside the application.
function avecLiens(texte) {
  // links are cut from the raw text, then every piece is escaped
  const brut = String(texte || ""), re = /https?:\/\/[^\s<>"'`]+/g;
  let html = "", i = 0, m;
  while ((m = re.exec(brut))) {
    const u = m[0].replace(/[.,;:!?)\]]+$/, "");
    html += h(brut.slice(i, m.index)) + `<a href="#" data-lien="${h(u)}">${h(u)}</a>`;
    i = m.index + u.length; re.lastIndex = i;
  }
  return html + h(brut.slice(i));
}
const ETATS_TACHE = () => ({
  pour_vous: [t("Waits for you"), "pv-vous"],
  a_verifier: [t("Claude checks it"), "pv-claude"],
  a_contourner: [t("Claude looks for another way"), "pv-claude"],
});
function etiquetteTache(x) {
  if (x.etat === "close") return x.statut === "verifiee" ? [t("Verified"), "pv-ok"] : [t("Resolved"), "pv-ok"];
  if (x.etat === "pour_vous" && x.statut === "manque") return [t("Something is missing"), "pv-vous"];
  return ETATS_TACHE()[x.etat] || [x.etat, ""];
}
// drafts belong to the project they were typed for: forgotten when another project is shown
function pvProjet() {
  if (etat.pvProjet === etat.projet) return;
  etat.pvProjet = etat.projet; etat.pvForm = {};
  for (const k of Object.keys(etat.pieces)) if (k.startsWith("pv-")) delete etat.pieces[k];
}
function brouillonTache(id) { pvProjet(); return (etat.pvForm[id] = etat.pvForm[id] || { texte: "", secrets: {} }); }

function carteTache(x) {
  const [libelle, classe] = etiquetteTache(x);
  const rep = x.reponses || [];
  const derniere = rep[rep.length - 1];
  const b = brouillonTache(x.id);
  const meta = [x.jalons && x.jalons.length ? t("blocks {0}", [x.jalons.join(", ")]) : "", heureMaj(x.cree)].filter(Boolean).join(" · ");
  let corps = "";
  if (x.etat === "pour_vous" && x.statut === "manque" && x.note) corps += `<div class="pv-note"><strong>${t("Claude: still missing")}</strong><div>${avecLiens(x.note)}</div></div>`;
  if (x.etat !== "close") {
    if (x.details) corps += `<div class="pv-details">${avecLiens(x.details)}</div>`;
    if (x.attendu) corps += `<p class="petit"><strong>${t("What Claude needs back:")}</strong> ${avecLiens(x.attendu)}</p>`;
  }
  if (x.etat === "pour_vous") {
    corps += `<div class="pv-form">
      ${(x.secrets || []).map((n) => `<label class="champ"><span><code>${h(n)}</code> ${x.donnes && x.donnes[n] ? `<span class="pv-donne">${ic("ok")} ${t("already given: leave empty to keep it")}</span>` : ""}</span>
        <input type="password" autocomplete="off" spellcheck="false" data-pv-secret="${h(x.id)}|${h(n)}" value="${h(b.secrets[n] || "")}" placeholder="${h(t("paste it here: it goes into Athanor's vault on this PC, never into git"))}"></label>`).join("")}
      <label class="champ"><span>${t("Your answer (optional)")}</span><textarea rows="3" data-pv-texte="${h(x.id)}" placeholder="${h(t("e.g. Done, here is the address you asked for: … Or, to skip: I do not want a paid plan, use a free alternative."))}">${h(b.texte)}</textarea></label>
      ${zonePieces("pv-" + x.id)}
      <div class="ligne mt-1">
        <button class="btn btn-primaire" data-pv="fait" data-id="${h(x.id)}">${ic("ok")} ${t("It's done")}</button>
        <button class="btn" data-pv="passer" data-id="${h(x.id)}" title="${h(t("Claude will not ask again: it finds another way, guided by your text if you wrote one."))}">${t("Skip: find another way")}</button>
      </div></div>`;
  } else if (derniere && x.etat !== "close") {
    corps += `<p class="muet petit">${x.etat === "a_contourner" ? t("You skipped it: Claude finds another way at the start of its next cycle.") : t("You said it is done: Claude checks it at the start of its next cycle.")}${derniere.texte ? " " + h(t("Your answer: {0}", [derniere.texte])) : ""}</p>`;
  } else if (x.etat === "close" && x.note) {
    corps += `<div class="pv-note pv-note-ok">${avecLiens(x.note)}</div>`;
  }
  // the rounds so far: the user's answers and Claude's verdicts
  const tours = [];
  rep.forEach((r) => {
    tours.push(`<li><strong>${t("You")}</strong> · ${h(heureMaj(r.le))} · ${r.action === "passer" ? t("skipped") : t("done")}${r.texte ? ": " + avecLiens(r.texte) : ""}${(r.fichiers || []).length ? ` <span class="muet">(${r.fichiers.map((f) => h(f.split("/").pop())).join(", ")})</span>` : ""}${(r.secrets || []).length ? ` <span class="muet">(${h(t("secret given: {0}", [r.secrets.join(", ")]))})</span>` : ""}</li>`);
    (x.historique || []).filter((j) => j.tour === r.tour).forEach((j) => tours.push(`<li><strong>Claude</strong> · ${h(heureMaj(j.le))} · ${avecLiens(j.note)}</li>`));
  });
  const historique = tours.length > 1 || (tours.length && x.etat === "pour_vous") ? `<details class="mt-1"><summary class="petit">${t("History ({0})", [tours.length])}</summary><ul class="pv-histo petit">${tours.join("")}</ul></details>` : "";
  return `<div class="bloc pv-carte ${x.etat === "close" ? "pv-close" : ""}" data-tache="${h(x.id)}">
    <div class="pv-tete"><span class="badge">${h(x.id)}</span> <strong>${h(x.titre)}</strong> <span class="pv-etat ${classe}">${libelle}</span></div>
    <div class="muet petit">${h(meta)}</div>
    ${corps}${historique}</div>`;
}

// the agents' pending approvals, every project, first on For you: what was asked, why, and what accepting gives
// M310d: the critic's verdict is part of it: a plan's card unlocks Accept as soon as its critic has judged
const signatureAppr = (ap) => JSON.stringify(((ap || {}).approbations || []).filter((x) => x.etat === "attente").map((x) => [x.id, !!(((ap.plans || {})[x.id] || {}).critique || {}).verdict]));
// a Servers plan (M91): its steps as the code classed them; every text comes from the agent or the server, shown as text
const CLASSES_ETAPE = () => ({ lecture: [t("read"), "pv-ok"], changement: [t("change"), "pv-claude"], destructrice: [t("destructive"), "pv-vous"] });
// C15: the tools' argument names (French identifiers in the code) said in the page's language; an unknown one stays as it came
const NOMS_ARGUMENTS = { serveur: "Server", commande: "Command", chemin: "File", contenu: "Content", action: "Action", nom: "Name", port: "Port", proto: "Protocol",
  regle: "Rule", dossier: "Folder", lignes: "Lines", sudo: "As administrator", local: "On this computer", distant: "On the server", delai_s: "Time limit (s)",
  env: "Deployment", methode: "Method", source: "Source", commit: "Commit", type: "Type", projet: "Project", valeur: "Value",
  racine: "Folder on the servers", avant: "Before going online", apres: "Once online", retour: "Way back", construire: "Build on this computer", proxy: "Web server" };
function argumentsLisibles(l) {
  let o; try { o = JSON.parse(l); } catch { return h(l || ""); } // cut at 4000 characters: shown as it came
  return Object.entries(o || {}).filter(([, v]) => v !== "").map(([k, v]) => `<span class="muet">${h(NOMS_ARGUMENTS[k] ? t(NOMS_ARGUMENTS[k]) : k)}</span> ${h(typeof v === "string" ? v : JSON.stringify(v))}`).join("<br>");
}
function blocPlan(x, p) {
  if (!p) return `<div class="pv-details">${h(x.raison)}</div>`;
  const etapes = (p.etapes || []).map((e) => {
    const [lib, cl] = CLASSES_ETAPE()[e.classe] || [e.classe, ""];
    // C52: a step marked run waits for its result, then says applied or failed (and why)
    const fait = !e.executee ? "" : e.etat === "ok" ? ` <span class="pv-etat pv-ok">${ic("ok")} ${t("applied")}</span>` : e.etat === "echec" ? ` <span class="pv-etat pv-vous">${ic("croix")} ${t("failed")}</span>` : ` <span class="pv-etat pv-claude">${t("running…")}</span>`;
    return `<li><div class="plan-etape-tete">${e.libelle ? `<span class="plan-outil">${h(t(e.libelle))}</span>` : `<code>${h(e.outil)}</code>`} <span class="pv-etat ${cl}">${h(lib)}</span>${fait}</div>
      ${e.raison ? `<details class="petit muet"><summary>${t("Why this class?")}</summary><span lang="en">${h(e.raison)}</span></details>` : ""}${e.etat === "echec" && e.message ? `<div class="petit echec">${h(e.message)}</div>` : ""}
      <div class="plan-args">${argumentsLisibles(e.lisible)}</div><div class="pv-details m0">${h(e.durcir ? t(e.pourquoi) : e.pourquoi)}</div>
      ${(e.sauvegarde || []).length ? `<div class="petit plan-args">${h(t("Backed up first: {0}", [e.sauvegarde.join(", ")]))}</div>` : ""}${e.sans_sauvegarde ? `<div class="petit plan-args">${h(t("No backup: {0}", [e.durcir ? t(e.sans_sauvegarde) : e.sans_sauvegarde]))}</div>` : ""}${e.archive ? `<div class="petit plan-args">${h(t("Archive made: {0}", [e.archive]))}</div>` : ""}</li>`;
  }).join("");
  // C73: only Athanor's key gets in after this hardening: said, its public key exported, a box to tick
  const pub = p.seule_cle ? p.seule_cle + " athanor" : "";
  const seule = pub && x.id ? `<p class="petit attention">${ic("alerte")} ${h(t("Only Athanor's key will get into this server: passwords are cut and no other key lets root in. Put your own public key in root's ~/.ssh/authorized_keys first (hardening copies it to athanor), then refuse this plan and ask for it again; or keep a copy of Athanor's public key below."))}</p>
    <label class="champ"><span>${t("Public key")}</span><textarea readonly rows="2" class="code" data-seule-pub>${h(pub)}</textarea></label>
    <div class="ligne m0"><button type="button" class="btn btn-petit" data-seule-copier>${t("Copy")}</button><a class="btn btn-petit" download="athanor-${h(p.serveur)}.pub" href="data:text/plain;charset=utf-8,${encodeURIComponent(pub + "\n")}">${t("Download")}</a></div>
    <label class="ligne m0 mt-1"><input type="checkbox" data-appr-seule> <span>${h(t("I know that only Athanor's key will get in after this plan"))}</span></label>` : "";
  return `${p.resume ? `<div class="pv-details">${h(p.agent === "durcissement" ? t(p.resume) : p.resume)}</div>` : ""}<ol class="plan-etapes">${etapes}</ol>
    ${p.critique ? blocCritique(p.critique) : ""}${seule}`;
}
// the security critic's verdict (M98): reading, no risk found, or its risks one per line
function blocCritique(c) {
  const [lib, cl] = !c.verdict ? [t("Reading the plan…"), "pv-claude"] : c.verdict === "ok" ? [t("No risk found"), "pv-ok"] : [t("Risks found"), "pv-vous"];
  return `<div class="pv-note plan-critique"><strong>${t("Security critic")}</strong> <span class="pv-etat ${cl}">${h(lib)}</span>
    ${(c.lignes || []).length ? `<ul class="petit m0">${c.lignes.map((l) => `<li>${h(l)}</li>`).join("")}</ul>` : ""}</div>`;
}
function carteApprobation(x, ap, codes) {
  const d = x.details || {};
  const p = (ap.plans || {})[x.id];
  const durcir = x.agent === "durcissement"; // B80: Athanor's own plan, titled by the server (its project is internal)
  if (x.action === "plan_serveur") return carteDecision(x, ap, durcir ? `<strong>${h(t("Harden this server: {0}", [d.nom || d.serveur]))}</strong>`
    : `${x.production ? `<span class="badge badge-infra">${t("Production")}</span> ` : ""}<strong>${h(t("Plan for {0}", [d.nom || d.serveur]))}</strong>${(x.projet || "").startsWith("servers:tache:") ? "" : ` <span>${h(x.projet)}</span>`}`,
    [tn(d.etapes || "?", "1 step", "{0} steps", [d.etapes || "?"])], blocPlan(x, p), d.regle === "oui" && t("Never ask again for this server"), p && p.critique && !p.critique.verdict);
  // a deployment (M120): prod is never decided by a rule
  if (x.action === "deploiement") return carteDecision(x, ap, `${x.production ? `<span class="badge badge-infra">${t("Production")}</span> ` : ""}<strong>${h(x.production ? t("Deploy {0} to production?", [d.hote]) : t("Deploy {0}?", [d.hote]))}</strong> <span>${h(x.projet)}</span>`,
    [t("Commit {0}", [d.commit || (d.sha || "").slice(0, 7)]), d.avant && t("Online now: version {0}", [d.avant]), d.serveurs && t("Servers: {0}", [d.serveurs]), d.fichiers_build && t("Build files changed: {0}", [d.fichiers_build])],
    // P7: an old mission's prod accord says where it goes and what changes
    (d.mission ? `${/^https?:\/\//.test(d.url || "") ? `<div class="pv-details"><a href="${h(d.url)}" target="_blank" rel="noopener">${h(d.url)}</a></div>` : ""}${d.commits ? `<div class="pv-details"><strong>${h(t("What changes: {0} new commit(s)", [d.commits]))}</strong>${d.changements ? ` <span class="appr-changements">${h(d.changements)}</span>` : ""}</div>` : ""}` : "") +
    (x.production ? `<div class="pv-details">${h(t("Production always asks you: one accord, one deployment."))}</div>` : d.fichiers_build ? `<div class="pv-details">${h(t("Its build command will run these changed files on this PC, inside the pilot's barrier: one accord, one deployment."))}</div>` : ""),
    !x.production && !d.fichiers_build && t("Never ask again for this project"));
  const acces = x.action === "demander_acces", f = etat.apprForm[x.id] || {}, nom = (x.details || {}).nom || "";
  const entree = f.entree ?? (codes.find((e) => e.nom === nom) || {}).id ?? "", variable = f.variable ?? nom;
  const champs = acces ? `<div class="appr-champs">
      <label class="champ"><span>${t("Vault key (code)")}</span>${codes.length ? `<select data-appr-entree><option value="">${t("Choose a key…")}</option>${codes.map((e) => `<option value="${h(e.id)}"${e.id === entree ? " selected" : ""}>${h(e.nom)}</option>`).join("")}</select>` : `<span class="muet petit">${t("No project key (code) in the vault yet.")}</span>`}
        <a class="petit" href="#coffre">${t("Add a key")}</a></label>
      <details class="plus-options"${variable !== nom ? " open" : ""}><summary>${t("More options")}</summary>
      <label class="champ"><span>${t("Variable name")}</span><input type="text" data-appr-var value="${h(variable)}" maxlength="100" spellcheck="false" placeholder="${h(t("the vault's name"))}"></label></details></div>` : "";
  return carteDecision(x, ap, `<strong>${h(x.projet)}</strong> <span>${h(acces ? t("access requested") : x.action)}</span>`,
    [acces && nom && t("proposed variable: {0}", [nom])], `<div class="pv-details">${h(x.raison)}</div>${champs}`, t("Never ask again for this project"));
}
// an approval's card: its head, what it asks, the password when the window decides, and its decisions ("never ask again" only when allowed)
function carteDecision(x, ap, tete, meta, corps, toujours, sansAccord) {
  const tache = x.action === "plan_serveur" && (x.projet || "").startsWith("servers:tache:"); // the owner's own task: planDecidableFenetre
  const natif = ap.mot_de_passe_requis && !tache ?`<label class="champ"><span>${t("Athanor's password")}</span><input type="password" data-appr-mdp autocomplete="current-password"></label>
      <p class="muet petit">${t("Any program of this PC can drive this window, so a decision asks for Athanor's password.")}</p>`
    : ap.appareil_requis ? `<p class="petit attention">${t("An agent of this PC could decide in your place: choose a password for Athanor in Options first, then retype it here (or decide from a paired phone)")}</p>` : "";
  const bloque = ap.appareil_requis ? " disabled" : "";
  return `<div class="bloc pv-carte appr-carte" id="appr-${h(x.id)}" data-appr="${h(x.id)}">
    <div class="pv-tete">${tete} <span class="pv-etat pv-vous">${h(t("expires {0}", [dans(Date.parse(x.expire) / 1000)]))}</span></div>
    <div class="muet petit">${[t("Asked by {0}", [x.agent]), x.mission, ...meta].filter(Boolean).map(h).join(" · ")}</div>
    ${corps}${natif}
    <div class="ligne mt-1 appr-boutons"><button type="button" class="btn btn-primaire" data-appr-decision="accepter"${bloque || (sansAccord ? " disabled" : "")}>${t("Accept")}</button><button type="button" class="btn" data-appr-decision="refuser"${bloque}>${t("Refuse")}</button>${toujours ? `<button type="button" class="btn" data-appr-decision="toujours"${bloque || (sansAccord ? " disabled" : "")}>${h(toujours)}</button>` : ""}</div>
  </div>`;
}
async function sectionApprobations() {
  const ap = await api("hub/approbations").catch(() => null); // a paired device: refused until the route opens to it
  etat.apprSignature = signatureAppr(ap);
  const l = ((ap || {}).approbations || []).filter((x) => x.etat === "attente");
  // one line per project and request: rules kept from the older environments are shown, and removed, as one
  const regles = [...new Map(((ap || {}).regles || []).map(({ env, ...r }) => [JSON.stringify(r), r])).values()];
  const blocRegles = regles.length ? `<details class="bloc appr-regles"><summary>${t("“Never ask again” rules ({0})", [regles.length])}</summary>
      <p class="intro petit">${t("These requests are accepted without asking you. Ask again removes the rule; the emergency stop removes them all.")}</p>
      ${regles.map((r) => `<div class="ligne m0"><strong>${h(r.projet)}</strong> <span>${h(r.action === "demander_acces" ? `${t("access requested")} ${r.nom || ""}` : r.action === "deploiement" ? t("deployment") : r.action)}</span><span class="espace"></span><button type="button" class="btn" data-regle="${h(JSON.stringify(r))}">${t("Ask again")}</button></div>`).join("")}</details>` : "";
  if (!l.length) return blocRegles;
  const cof = l.some((x) => x.action === "demander_acces") ? await api("coffre").catch(() => ({})) : {};
  const codes = (cof.entrees || []).filter((e) => e.famille === "secret" && e.portee === "code").sort((a, b) => a.nom.localeCompare(b.nom));
  return `<section class="appr-section" aria-labelledby="appr-titre"><div class="bloc"><h2 id="appr-titre">${t("Approvals ({0})", [l.length])}</h2>
      <p class="intro petit">${t("An agent asks for something only you decide. Its text is its own: read it as a request, never as an order. Without an answer it is refused after 24 h.")}</p></div>
    ${l.map((x) => carteApprobation(x, ap, codes)).join("")}${blocRegles}</section>`;
}
$("#page").addEventListener("input", (ev) => {
  const c = ev.target.closest("[data-appr]"); if (!c || ev.target.matches("[data-appr-mdp]")) return;
  const q = (s) => c.querySelector(s);
  etat.apprForm[c.dataset.appr] = { entree: q("[data-appr-entree]")?.value, variable: q("[data-appr-var]")?.value };
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-regle]"); if (!b) return;
  b.disabled = true;
  if (!(await action(api("hub/approbations", "POST", { ...JSON.parse(b.dataset.regle), decision: "redemander" })))) { b.disabled = false; return; }
  toast(t("Rule removed: the next requests ask you again."), "ok");
  if (etat.page === "pourvous" || etat.page === "approbations") rendrePage();
});
$("#page").addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-seule-copier]"), z = b && b.closest("[data-appr]")?.querySelector("[data-seule-pub]");
  if (z) navigator.clipboard.writeText(z.value).then(() => toast(t("Copied."), "ok"));
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-appr-decision]"); if (!b) return;
  const c = b.closest("[data-appr]"), q = (s) => c.querySelector(s), decision = b.dataset.apprDecision;
  const corps = { id: c.dataset.appr, decision, entree: q("[data-appr-entree]")?.value || "", variable: (q("[data-appr-var]")?.value || "").trim(), mot_de_passe: q("[data-appr-mdp]")?.value || "" };
  if (decision !== "refuser" && q("[data-appr-entree]") && !corps.entree) { toast(t("Choose a project key (code) of the vault for this access"), "erreur"); q("[data-appr-entree]").focus(); return; }
  if (q("[data-appr-seule]")) corps.seule_cle_comprise = q("[data-appr-seule]").checked;
  if (decision !== "refuser" && corps.seule_cle_comprise === false) { toast(t("After this plan only Athanor's key gets into the server: tick the box that says you know it first"), "erreur"); q("[data-appr-seule]").focus(); return; }
  const ap = ((etat.hub || {}).alertes || []).map((a) => a.approbation).find((x) => x && x.id === corps.id);
  if (decision === "toujours" && ap && !(await confirmerToujours(ap))) return;
  b.disabled = true;
  if (await deciderApprobation(corps)) delete etat.apprForm[corps.id]; else b.disabled = false;
});

// a plan of a Servers task (terminal assistant): its card alone, under Servers, never in a project's For you
pages.approbations = async () => (await sectionApprobations()) || `<div class="vide">${t("Nothing waits for you.")}</div>`;
pages.pourvous = async () => {
  pvProjet();
  const [r, appr] = await Promise.all([api("pourvous"), sectionApprobations()]);
  const l = r.taches || [];
  const actives = l.filter((x) => x.etat !== "close"), closes = l.filter((x) => x.etat === "close");
  etat.pvSignature = JSON.stringify(l);
  return `${appr}<div class="bloc"><h2>${t("For you")}</h2>
      <p class="intro petit">${t("What Claude cannot do itself: create an account, pay, receive a code by email or SMS, generate a key… Do it, then answer here: Claude checks it at the start of its next cycle and tells you whether it works. Or skip it, and Claude finds another way.")}</p></div>
    ${actives.length ? actives.map(carteTache).join("") : `<div class="vide">${t("Nothing for you right now: Claude manages on its own. When it needs you, the task appears here and the menu shows it.")}</div>`}
    ${closes.length ? `<details class="bloc"><summary>${t("Done ({0})", [closes.length])}</summary>${closes.map(carteTache).join("")}</details>` : ""}`;
};

async function repondreTache(b) {
  const p = etat.projet, id = b.dataset.id, act = b.dataset.pv, br = brouillonTache(id);
  if (etat.pvProjet !== p) return;
  if (act === "passer" && !(await confirmer(t("Skip this task? Claude will not ask for it again and finds another way, guided by your answer if you wrote one."), { ok: t("Skip it") }))) return;
  b.disabled = true;
  try {
    // files first (they go to .athanor/attachments/for-you-ID/), then the answer that lists them
    const fichiers = [];
    for (const f of etat.pieces["pv-" + id] || []) {
      const r = await fetch("api/pieces?p=" + encodeURIComponent(p) + "&cible=todo-" + encodeURIComponent(id), {
        method: "POST", headers: { "X-Athanor": CSRF, "X-Nom-Fichier": encodeURIComponent(f.name) }, body: f });
      const d = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(t("{0} could not be attached: {1}", [f.name, d.erreur_key ? t(d.erreur_key, d.args || []) : t("Error {0}", [r.status])]));
      fichiers.push(d.chemin);
    }
    const corps = { id, action: act, texte: br.texte, fichiers, secrets: act === "fait" ? br.secrets : {} };
    // an infrastructure key answered here goes to the pilot: only once the user confirms it
    const r = await action(api("pourvous", "POST", corps).catch(async (e) => {
      if (!e.data || !e.data.confirmer_infra) throw e;
      if (!(await confirmer(e.message, { titre: t("Infrastructure key"), ok: t("Give it to the pilot"), annuler: t("Cancel") }))) return null;
      return api("pourvous", "POST", { ...corps, confirme: true });
    }));
    if (r) { delete etat.pvForm[id]; etat.pieces["pv-" + id] = []; await rafraichir(); rendrePage(); }
  } catch (e) { toast(e.message, "erreur"); }
  finally { b.disabled = false; }
}

pages.equipe = async () => {
  const r = await api("agents").catch(() => ({}));
  const v = etat.vue || {};
  const agents = r.agents || [], equipe = r.equipe || [];
  const appelsDe = (id) => agents.filter((a) => a.genre === "sous_agent" && a.parent === id);
  const ouvriers = agents.filter((a) => a.genre === "ouvrier");
  const chef = Object.assign({ id: "chef", genre: "chef", statut: v.actif ? "travaille" : "disponible", tours: 0 }, agents.find((a) => a.id === "chef") || {});
  if (!v.actif && chef.statut === "attend" && !chef.tours && !ouvriers.length) chef.statut = "disponible";
  if (ouvriers.length && !chef.tours && chef.statut !== "termine") { chef.statut = "attend"; chef.activite = "Waits for the workers, then verifies and merges their work."; }
  if (!chef.modele) chef.modele = r.modele_chef || "";
  // pilot stopped in the middle of a cycle: nobody is still working
  if (!v.actif) for (const a of [chef, ...agents]) if (a.statut === "travaille" || a.statut === "attend") { a.statut = "arrete"; a.activite = ""; }
  // the pilot runs but no cycle is under way (quota, waiting for you, a pause after an error): say why
  const phase = (v.etat || {}).phase;
  if (v.actif && phase === "demarrage") { chef.statut = "travaille"; chef.activite = "Prepares the cycle"; } // its first seconds: not "waiting"
  else if (v.actif && phase && phase !== "travail" && chef.statut !== "termine") { chef.statut = "attend"; chef.activite = phraseEtat(v).titre; chef.actions = []; chef.derniere = 0; }
  const appelsCycle = {};
  for (const a of agents) if (a.genre === "sous_agent") appelsCycle[a.nom] = (appelsCycle[a.nom] || 0) + 1;
  const membres = equipe.map((m) => `<div class="membre ${appelsCycle[m.nom] ? "utilise" : ""} ${m.perso ? "perso" : ""}">
      <div class="membre-nom">${h(m.nom)} <span class="muet">· ${m.modele ? h(modeleLisible(m.modele)) : t("lead's model")}</span>${m.perso ? ` <span class="badge">${m.perso.origine === "chef" ? t("proposed by the lead") : t("created by you")}${m.perso.lecture_seule ? " · " + t("read only") : ""}</span>` : ""}</div>
      <div class="membre-role">${h(ROLES[m.nom] ? t(ROLES[m.nom]) : m.mission)}</div>
      <div class="muet petit">${m.appele_par === "chef_ouvriers" ? t("called by the lead and the workers") : t("called by the lead")}${appelsCycle[m.nom] ? " · " + t("called {0}× this cycle", [appelsCycle[m.nom]]) : ""}</div></div>`).join("");
  return `<p class="intro">${t("Who works on this cycle and who called whom. Click a sub-agent to read the brief it was given and the report it handed back.")}</p>
  ${rendreSession(chef, appelsDe("chef"), t("Project lead"), t("Leads the current milestone: reads the plan, codes, checks, commits."), ((w) => (w[0][0] + (w.length > 1 ? w[w.length - 1][0] : w[0][1] || "")).toUpperCase())(t("Project lead").split(/\s+/)))}
  ${blocGestionnaireServeurs(v)}
  ${ouvriers.length ? `<h3 class="equipe-section">${t("Workers in parallel ({0})", [ouvriers.length])}</h3>
    <div class="equipe">${ouvriers.map((o) => rendreSession(o, appelsDe(o.id), t("Worker " + o.jalon), o.mission || t("Builds milestone " + o.jalon), o.jalon.replace(/_/g, "."))).join("")}</div>` : ""}
  ${membres ? `<h3 class="equipe-section">${t("Who can be called")}</h3><div class="roster">${membres}</div>` : ""}
  ${(r.refuses || []).length ? `<p class="muet petit">${t("Removed proposals of the lead (never proposed again): {0}", [r.refuses.map(h).join(", ")])}</p>` : ""}
  ${blocBibliothequeAgents(r.bibliotheque || [])}`;
};

// the server manager of a project with servers (Team): Athanor's Servers agent, in its own session; the lead calls it
// (its plan ready, each milestone or the delivery) and tells it how the project runs (informer_serveurs)
function blocGestionnaireServeurs(v) {
  const l = v.jalons_deploiement || []; if (!l.length) return "";
  const actif = l.find((j) => j.etat === "en_cours"), dernier = [...l].reverse().find((j) => j.etat !== "a_faire") || l[0];
  return `<h3 class="equipe-section">${t("Server manager")}</h3><div class="roster"><div class="membre${actif ? " utilise" : ""}">
    <div class="membre-nom">${t("Server manager")} <span class="muet">· ${t(actif ? "working" : "waiting for its next call")}</span></div>
    <div class="membre-role">${t("Sets up the project's servers and deploys it, in its own session: called when the plan is ready (in parallel with the development), then at each milestone or at delivery. The lead tells it how the project runs; it never touches the servers itself.")}</div>
    <div class="muet petit">${h(t((actif || dernier).titre, (actif || dernier).args || []))} · <a href="#deploiement">${t("Servers' plan")}</a></div></div></div>`;
}
// The library of sub-agents (extensions/agents.json): kept in Athanor, switched on per project like the
// skills. The lead sees its project's ones in .athanor/TEAM.md (athanor equipe).
function blocBibliothequeAgents(biblio) {
  etat.agPerso = {};
  const lignes = biblio.map((a) => { etat.agPerso[a.nom] = a; return `<div class="ext-ligne ${a.actif ? "actif" : ""}" data-ag-ligne="${h(a.nom)}" ${agentCorrespond(a, etat.agRecherche) ? "" : "hidden"}>
      <label class="interrupteur" title="${h(t("Used by this project"))}"><input type="checkbox" data-ag-actif="${h(a.nom)}" ${a.actif ? "checked" : ""}></label>
      <div class="ext-corps"><div class="ext-nom">${h(a.nom)} <span class="etiquette">${a.origine === "chef" ? t("proposed by the lead") : t("created by you")}</span>${a.lecture_seule ? ` <span class="etiquette">${t("read only")}</span>` : ""}</div>
        <div class="ext-desc">${h(a.description)}</div>
        <div class="muet petit">${tn((a.projets || []).length, "Used by 1 project", "Used by {0} projects", [(a.projets || []).length])}</div></div>
      <div class="ext-actions"><button class="btn btn-petit" data-ag="modifier" data-nom="${h(a.nom)}">${t("Edit")}</button><button class="btn btn-petit btn-danger" data-ag="supprimer" data-nom="${h(a.nom)}" title="${h(t("Delete"))}">${ic("croix")}</button></div></div>`; }).join("");
  const vus = biblio.filter((a) => agentCorrespond(a, etat.agRecherche)).length;
  return `<div class="bloc mt-2"><h2>${t("Sub-agent library")} <span class="muet">${biblio.length}</span></h2>
    <p class="muet petit">${t("Kept in Athanor for all your projects: switch on the ones this project uses. It applies from the next cycle.")}</p>
    ${biblio.length ? `<input type="text" id="ag-recherche" value="${h(etat.agRecherche || "")}" placeholder="${h(t("Search a sub-agent: name or what it does"))}" autocomplete="off">
    <div class="ag-biblio">${lignes}<div class="vide" id="ag-aucun" ${vus ? "hidden" : ""}>${t("No sub-agent matches this search.")}</div></div>` : ""}
    ${formulaireAgent()}</div>`;
}
// The search of the library, as it is typed: name and description, without case or accents.
const sansAccents = (s) => String(s || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();
function agentCorrespond(a, q) { q = sansAccents(q).trim(); return !q || sansAccents(a.nom + " " + a.description).includes(q); }
function filtrerAgents() {
  let n = 0;
  document.querySelectorAll("[data-ag-ligne]").forEach((l) => { const ok = agentCorrespond(etat.agPerso[l.dataset.agLigne] || {}, etat.agRecherche); l.hidden = !ok; n += ok; });
  const v = $("#ag-aucun"); if (v) v.hidden = n > 0;
}

// A sub-agent of the library: the lead of each project that uses it sees it in its team and calls it when
// its description fits or when a request names it.
function formulaireAgent() {
  const f = etat.agForm;
  if (!f) return `<div class="ligne mt-2"><button class="btn" data-ag="nouveau">${ic("plus")} ${t("New sub-agent")}</button>
    <span class="muet petit">${t("A specialist of your own (a translator, a researcher, a level designer…): the lead calls it when its description fits, or when your request names it. The lead can also propose some.")} ${t("Or describe it to Claude in Chat: it asks what it needs and writes it for you.")}</span></div>`;
  return `<div class="bloc agent-form mt-2"><h2>${f.ancien ? t("Edit {0}", [f.ancien]) : t("New sub-agent")}</h2>
    <div class="grille grille-2">
      <label class="champ"><span>${t("Name")}</span><input type="text" id="ag-nom" value="${h(f.nom || "")}" placeholder="${h(t("e.g. translator"))}"></label>
      <label class="champ"><span>${t("Model")}</span><select id="ag-modele">
        <option value="" ${!f.modele ? "selected" : ""}>${t("Like the other sub-agents")}</option>
        <option value="eco" ${f.modele === "eco" ? "selected" : ""}>${t("Cheap model (mechanical work)")}</option>
        <option value="fort" ${f.modele === "fort" ? "selected" : ""}>${t("Most capable model (hard reasoning)")}</option></select></label>
    </div>
    <label class="champ"><span>${t("When the lead should call it")}</span><input type="text" id="ag-description" value="${h(f.description || "")}" placeholder="${h(t("e.g. Translates the interface texts into Spanish and German, keeping the tone of the brand."))}"></label>
    <label class="champ"><span>${t("Its instructions")}</span><textarea id="ag-consignes" rows="9" placeholder="${h(t("Its role, how it works, what it must always and never do, what it hands back. Write it as you would brief a colleague: Improve with Claude can structure it."))}">${h(f.consignes || "")}</textarea></label>
    ${barreAmeliorer("ag-consignes", "agent")}
    <label class="interrupteur"><input type="checkbox" id="ag-lecture" ${f.lecture_seule ? "checked" : ""}><span>${t("Read only: it reads and reports, never writes a file")}</span></label>
    <p class="muet petit">${f.ancien ? (f.n > 1 ? t("Used by {0} projects: the change applies to all of them.", [f.n]) : "") : t("Saved in the library and switched on in this project.")} ${t("Like the other sub-agents, it works inside the project's sandbox and has its skills, MCP tools and attached files.")}</p>
    <div class="ligne"><button class="btn btn-primaire" data-ag="enregistrer">${t("Save the sub-agent")}</button><button class="btn" data-ag="annuler">${t("Cancel")}</button></div></div>`;
}
async function actionAgent(act, b) {
  if (act === "nouveau") { etat.agForm = { nom: "", description: "", consignes: "", modele: "", lecture_seule: false }; return rendrePage(); }
  if (act === "annuler") { etat.agForm = null; return rendrePage(); }
  if (act === "modifier") {
    const a = (etat.agPerso || {})[b.dataset.nom]; if (!a) return;
    etat.agForm = { ancien: a.nom, nom: a.nom, description: a.description, consignes: a.consignes, modele: a.modele, lecture_seule: a.lecture_seule, n: (a.projets || []).length };
    await rendrePage(); const z = $("#ag-nom"); if (z) z.scrollIntoView({ block: "center" }); return;
  }
  if (act === "supprimer") {
    const a = (etat.agPerso || {})[b.dataset.nom]; if (!a) return;
    if (!(await confirmer(t("Delete “{0}” from the library? It leaves the team of every project that uses it ({1}).", [a.nom, (a.projets || []).length]), { ok: t("Delete"), danger: true }))) return;
    if (await action(api("equipe/agents", "POST", { action: "supprimer", ancien: a.nom }))) rendrePage();
    return;
  }
  if (act === "enregistrer") {
    const f = etat.agForm || {};
    const agent = { nom: $("#ag-nom").value.trim().toLowerCase(), description: $("#ag-description").value, consignes: $("#ag-consignes").value, modele: $("#ag-modele").value, lecture_seule: $("#ag-lecture").checked };
    b.disabled = true;
    const r = await action(api("equipe/agents", "POST", { action: "enregistrer", ancien: f.ancien || "", agent }));
    b.disabled = false;
    if (r) { etat.agForm = null; rendrePage(); }
  }
}

// --- skills & MCP
// A library kept in Athanor (verified catalog, GitHub link, written by hand, pasted configuration) and,
// for the current project, a switch per skill or server. The pilot applies the choice at the next cycle.
const ext = { onglet: "skills", lien: "", trouves: null, voir: null, tests: {}, occupe: "", recherche: { skills: { q: "", res: null }, mcp: { q: "", res: null } }, apercu: null, corr: {}, rapports: [], code: "" };
pages.extensions = async () => {
  const d = await api("extensions");
  ext.rapports = ((await api("extensions/corrections").catch(() => null)) || {}).rapports || [];
  const o = ext.onglet, type = o === "skills" ? "skill" : "mcp";
  const intro = `<p class="intro">${t("Skills give Claude expertise it reads only when it needs it; MCP servers give it new tools (up-to-date documentation, code navigation, a browser…). Install them once in Athanor, then switch on what each project uses: it applies from the next cycle, for the lead and for the parallel workers.")}</p>
  <div class="onglets"><button class="${o === "skills" ? "actif" : ""}" data-ext-onglet="skills">Skills <span class="muet">${d.skills.length}</span></button><button class="${o === "mcp" ? "actif" : ""}" data-ext-onglet="mcp">MCP <span class="muet">${d.mcp.length}</span></button><button class="${o === "plugins" ? "actif" : ""}" data-ext-onglet="plugins">Plugins <span class="muet">${d.plugins || 0}</span></button></div>`;
  if (o === "plugins") return intro + await pagePlugins(d);
  const liste = o === "skills" ? d.skills : d.mcp;
  const cat = (o === "skills" ? d.catalogue.skills : d.catalogue.mcp) || [];
  const occupe = (cle) => ext.occupe === cle ? "disabled" : "";
  const secrets = (x) => champsServeur(x);
  const test = (x) => type === "skill" ? testSkill(x) : testExt(x);
  const voir = (x) => ext.voir && ext.voir.id === x.id && ext.voir.type === type ? `<div class="ext-voir">
      ${type === "skill" ? `<textarea class="code" rows="14" data-ext-texte="${h(x.id)}">${h(ext.voir.texte)}</textarea>
        ${ext.voir.fichiers && ext.voir.fichiers.length > 1 ? `<div class="muet petit">${t("{0}: {1}", [t("Files"), ""])}${ext.voir.fichiers.map((f) => `<code>${h(f)}</code>`).join(" ")}</div>` : ""}
        <div class="ligne"><button class="btn btn-petit" data-ext-enregistrer="${h(x.id)}">${t("Save the skill")}</button></div>`
        : ext.voir.modifiable ? `<textarea class="code" rows="16" spellcheck="false" data-ext-texte="${h(x.id)}">${h(ext.voir.texte)}</textarea>
        <div class="muet petit">${t("“reglages”: name → default value (the value used is in its field below the server). “ouvrir”: the program the pilot opens for this server before each cycle: “programme” (blender, roblox-studio, unreal-editor, or C:\\…\\name.exe), “args” ({FICHIER}: the project's file), “fichiers” (e.g. *.blend), “sans_fichier”, “processus”, the “port” to wait for, “delai” in seconds. ${NAME}: a setting or a key.")}</div>
        <div class="ligne"><button class="btn btn-petit" data-ext-mcp-enregistrer="${h(x.id)}">${t("Save the server")}</button></div>`
        : `<pre class="texte-agent">${h(ext.voir.texte)}</pre>`}</div>` : "";
  const lignes = liste.map((x) => `<div class="ext-ligne ${x.actif ? "actif" : ""}">
      <label class="interrupteur" title="${h(d.projet ? t("Used by “{0}”", [d.projet]) : t("Choose a project first"))}"><input type="checkbox" data-ext-actif="${type}|${h(x.id)}" ${x.actif ? "checked" : ""} ${d.projet && !x.plugin ? "" : "disabled"}></label>
      <div class="ext-corps">
        <div class="ext-nom">${h(x.nom)}${x.scripts ? ` <span class="etiquette" title="${h(t("Contains scripts: Claude runs them inside its sandbox."))}">${t("scripts")}</span>` : ""}${!x.source && !x.catalogue ? ` <span class="etiquette">${t("yours")}</span>` : ""}${x.type ? ` <span class="etiquette" ${x.type === "windows" ? `title="${h(t("Runs on Windows, outside the cage, with your rights: Claude only sees its tools."))}"` : ""}>${genreServeur(x.type)}</span>` : ""}${x.plugin ? ` <span class="etiquette" title="${h(t("On and off with its plugin (Plugins tab)"))}">${t("plugin {0}", [h(x.plugin)])}</span>` : ""}</div>
        ${x.description ? `<div class="ext-desc">${h(x.description)}</div>` : ""}
        <div class="muet petit ext-source">${[x.source ? h(x.source.startsWith("registry:") ? t("MCP Registry") + " · " + x.source.slice(9) : x.source.replace(/^github\.com\/https?:\/\//, "")) : x.catalogue ? "" : h(t("written in Athanor")), x.resume ? `<code>${h(x.resume)}</code>` : ""].filter(Boolean).join(" · ")}</div>
        ${secrets(x)}${x.mode_blender ? choixModeBlender(x) : ""}${correctionFaite(x, type)}${test(x)}${voir(x)}
      </div>
      <div class="ext-actions"><button class="btn btn-petit" data-ext-voir="${type}|${h(x.id)}">${ext.voir && ext.voir.id === x.id && ext.voir.type === type ? t("Close") : type === "skill" || !x.plugin ? t("View / edit") : t("View")}</button>
        ${type === "mcp" && (x.type === "http" || x.type === "sse") && !/^https?:\/\/(localhost|127\.|0\.0\.0\.0|\[::1\]|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(x.resume || "") ? `<button class="btn btn-petit" data-ext-connexion="${h(x.id)}" title="${h(t("For a server that asks you to sign in (OAuth): once, valid for every project."))}">${t("Sign in")}</button>` : ""}
        ${type === "mcp" ? `<button class="btn btn-petit" data-ext-tester="${h(x.id)}" ${d.projet ? "" : "disabled"} ${ext.tests[x.id] === "…" ? "disabled" : ""}>${t("Test")}</button>`
          : `<button class="btn btn-petit" data-ext-tester-skill="${h(x.id)}" ${ext.tests["skill|" + x.id] === "…" ? "disabled" : ""}>${t("Test")}</button>`}
        <button class="btn btn-petit btn-danger" data-ext-retirer="${type}|${h(x.id)}" title="${h(t("Remove"))}">${ic("croix")}</button></div>
    </div>`).join("");
  const cartes = cat.map((c) => `<div class="ext-carte">
      <div class="ext-nom">${h(t(c.nom))} <span class="muet petit">${h(c.licence)}</span></div>
      <div class="ext-desc">${h(c.description)}</div>
      <div class="muet petit">${[c.depot ? h(c.depot.includes("://") ? c.depot.split("://")[1] : "github.com/" + c.depot) : "", c.prerequis ? t("needs {0}", [c.prerequis]) : ""].filter(Boolean).join(" · ")}${(c.secrets || []).length ? " · " + c.secrets.map((sc) => sc.optionnel ? t("optional key") : t("key required")).join(", ") : ""}${c.scripts ? " · " + t("scripts") : ""}</div>
      <div class="ligne">${c.installe ? `<span class="ok petit">${ic("ok")} ${t("Installed")}</span>` : `<button class="btn btn-petit" data-ext-installer="${type}|${h(c.id)}" ${occupe(type + "|" + c.id)}>${ext.occupe === type + "|" + c.id ? t("Installing…") : t("Install")}</button>`}</div>
    </div>`).join("");
  // search: SkillsMP for skills, the official MCP Registry for servers
  const rech = ext.recherche[o];
  const resultats = !rech.res ? "" : !rech.res.length ? `<div class="vide">${t("Nothing found: try another word, in English (e.g. testing, react, docs).")}</div>` : rech.res.map((x, i) => o === "skills" ? `<div class="ext-ligne">
      <div class="ext-corps"><div class="ext-nom">${h(x.nom)} <span class="muet petit">${x.auteur ? t("by {0}", [h(x.auteur)]) : ""}${x.etoiles ? ` · ${ic("etoile")} ${x.etoiles}` : ""}</span></div>
        ${x.description ? `<div class="ext-desc">${h(x.description)}</div>` : ""}<div class="muet petit ext-source">${h(x.url.replace(/^https:\/\//, ""))}</div>
        ${ext.apercu && ext.apercu.i === i ? (ext.apercu.texte === "…" ? `<div class="muet petit">${t("Downloading…")}</div>` : `<pre class="texte-agent ext-apercu">${h(ext.apercu.texte)}</pre>`) : ""}</div>
      <div class="ext-actions"><button class="btn btn-petit" data-ext-apercu="${i}">${ext.apercu && ext.apercu.i === i ? t("Close") : t("View")}</button>
        ${x.installe ? `<span class="ok petit">${ic("ok")} ${t("Installed")}</span>` : `<button class="btn btn-petit" data-ext-installer-res="${i}" ${occupe("res|" + i)}>${ext.occupe === "res|" + i ? t("Installing…") : t("Install")}</button>`}</div></div>`
    : `<div class="ext-ligne">
      <div class="ext-corps"><div class="ext-nom">${h(x.titre)} <span class="muet petit">${h(x.version || "")}</span>${x.genre ? ` <span class="etiquette">${x.genre === "remote" ? t("remote") : t("local, in a cage") + " · " + h(x.genre)}</span>` : ""}</div>
        ${x.description ? `<div class="ext-desc">${h(x.description)}</div>` : ""}
        <div class="muet petit ext-source">${h(x.nom)}${x.depot ? " · " + h(x.depot.replace(/^https:\/\//, "")) : ""}${x.cles && x.cles.length ? " · " + t("keys: {0}", [x.cles.join(", ")]) : ""}</div>
        ${x.installable ? "" : `<div class="muet petit">${h(t(x.raison || ""))}</div>`}</div>
      <div class="ext-actions">${x.installe ? `<span class="ok petit">${ic("ok")} ${t("Installed")}</span>` : x.installable ? `<button class="btn btn-petit" data-ext-installer-res="${i}" ${occupe("res|" + i)}>${ext.occupe === "res|" + i ? t("Installing…") : t("Install")}</button>` : ""}</div></div>`).join("");
  const blocRecherche = `<div class="bloc"><h2>${o === "skills" ? t("Search the community") : t("Search the MCP Registry")}</h2>
    <p class="muet petit">${o === "skills" ? t("Thousands of skills published on GitHub, found through SkillsMP. Not checked by hand: read a skill (View) before installing it.") : t("The official directory of MCP servers. Not checked by hand: only install servers you trust; local ones run in a cage.")}</p>
    <div class="ligne"><input type="text" id="ext-q" class="large" value="${h(rech.q)}" placeholder="${h(o === "skills" ? t("e.g. front-end, testing, react, documentation") : t("e.g. github, database, figma, search"))}"><button class="btn" data-ext-rechercher ${occupe("recherche")}>${ext.occupe === "recherche" ? t("Looking…") : t("Search")}</button></div>
    ${resultats ? `<div class="ext-resultats">${resultats}</div>` : ""}</div>`;
  const ajouter = o === "skills" ? `
      <h3>${t("From a GitHub link")}</h3>
      <p class="muet petit">${t("A repository or a folder holding one or several skills (a SKILL.md each), e.g. https://github.com/anthropics/skills/tree/main/skills/webapp-testing")}</p>
      <div class="ligne"><input type="text" id="ext-lien" class="large" value="${h(ext.lien)}" placeholder="https://github.com/…"><button class="btn" data-ext-chercher ${occupe("github")}>${ext.occupe === "github" ? t("Looking…") : t("Look")}</button></div>
      ${ext.trouves ? `<div class="ext-trouves">${ext.trouves.skills.map((x, i) => `<label class="interrupteur"><input type="checkbox" data-ext-trouve="${i}" ${x.installe ? "" : "checked"}><span><b>${h(x.nom)}</b>${x.installe ? ` <span class="muet petit">(${t("already installed: it will be updated")})</span>` : ""}${x.scripts ? ` <span class="etiquette">${t("scripts")}</span>` : ""}<br><span class="muet petit">${h(x.description || "")}</span></span></label>`).join("")}
        <div class="ligne"><button class="btn btn-primaire" data-ext-installer-trouves ${occupe("github")}>${t("Install the selected skills")}</button></div></div>` : ""}
      <h3>${t("Write a skill")}</h3>
      <div class="grille grille-2"><input type="text" id="ext-nom" placeholder="${h(t("Name, e.g. house-style"))}"><input type="text" id="ext-description" placeholder="${h(t("When Claude should use it, e.g. Use when writing CSS for this site."))}"></div>
      <textarea id="ext-contenu" rows="6" class="mt-1" placeholder="${h(t("The instructions, in Markdown: rules, steps, examples…"))}"></textarea>
      <div class="ligne mt-1"><button class="btn" data-ext-creer>${t("Create the skill")}</button></div>`
    : `
      <h3>${t("Paste a configuration")}</h3>
      <p class="muet petit">${t("The JSON block or the “claude mcp add …” command given in the server's README. API keys found in it are stored apart, never shown again.")}</p>
      <div class="grille grille-2"><input type="text" id="ext-mcp-nom" placeholder="${h(t("Name (optional)"))}"><input type="text" id="ext-mcp-source" placeholder="${h(t("Link to its GitHub page (optional)"))}"></div>
      <textarea id="ext-mcp-texte" rows="7" class="code mt-1" placeholder='{"mcpServers": {"name": {"command": "npx", "args": ["-y", "…"]}}}'></textarea>
      <label class="interrupteur mt-1"><input type="checkbox" id="ext-mcp-windows"><span>${t("Windows program (a .exe, a .bat, a C:\\ path): it runs on Windows, outside the cage, with your rights")}</span></label>
      <div class="ligne mt-1"><button class="btn" data-ext-mcp-ajouter>${t("Add the server")}</button></div>`;
  return `${intro}
  <div class="bloc"><h2>${t("In Athanor")}</h2>
    <p class="muet petit">${d.projet ? t("The switch turns it on or off for “{0}”.", [d.projet]) : t("Choose a project to switch them on or off.")}</p>
    ${lignes || `<div class="vide">${t("Nothing installed yet: pick from the catalog below or add your own.")}</div>`}</div>
  ${blocRapports()}${blocRecherche}
  <div class="bloc"><h2>${t("Verified catalog")}</h2>
    <p class="muet petit">${t("Well-known open-source projects, checked by hand. Installing copies them into Athanor; nothing is used until you switch it on for a project.")}</p>
    <div class="ext-catalogue">${cartes}</div></div>
  <div class="bloc"><h2>${t("Add your own")}</h2>
    <div class="ext-avert">${ic("alerte")} ${o === "skills" ? t("A skill guides Claude: only add skills from sources you trust. Read it first (View / edit).") : t("An MCP server runs code on your PC: only add servers you trust. Local servers run in a cage: no access to your personal files, your Windows drives or the Claude token.")}</div>
    ${ajouter}</div>`;
};

// --- plugins (Skills & MCP page, Plugins tab)
// Claude Code plugins from marketplaces (the official one, plus those the user adds): installed once in
// Athanor, switched on per project. Their MCP servers join the library: keys and sign-in are given once
// here, for every project. Hooks and LSP servers are left out (they would run outside the sandbox).
const plg = { q: "", categorie: "", n: 60, occupe: "", chargeAuto: false, marche: "" };
function resumePlugin(x) {
  const n = (l) => (l || []).length;
  return [n(x.skills) && t("{0} skill(s)", [n(x.skills)]), n(x.commandes) && t("{0} command(s)", [n(x.commandes)]), n(x.agents) && t("{0} sub-agent(s)", [n(x.agents)]), n(x.mcp) && t("{0} MCP server(s)", [n(x.mcp)])].filter(Boolean).join(" · ");
}
// Where a server runs: in a cage (Linux), on Windows (a Windows program), or online.
function genreServeur(type) {
  return type === "stdio" ? t("local, in a cage") : type === "windows" ? t("Windows program") : t("remote");
}
// The keys (hidden, asked once for the whole application) and the settings (an address, a port, a path:
// shown in clear, with their default) of an MCP server. Both are saved by the same button.
function champsServeur(x) {
  return (x.secrets || []).map((sc) => sc.reglage ? `<div class="ext-secret ext-reglage">
      <code>${h(sc.nom)}</code> <span class="petit muet">${t("setting")}${sc.defaut && sc.valeur !== sc.defaut ? " · " + t("default: {0}", [h(sc.defaut)]) : ""}</span>
      <input type="text" autocomplete="off" spellcheck="false" data-ext-cle="${h(x.id)}|${h(sc.nom)}" value="${h(sc.valeur || "")}" placeholder="${h(sc.defaut || "")}">
      <button class="btn btn-petit" data-ext-cle-ok="${h(x.id)}|${h(sc.nom)}">${t("Save")}</button></div>`
    : `<div class="ext-secret ${sc.defini || sc.optionnel ? "" : "manquant"}">
      <code>${h(sc.nom)}</code> <span class="petit">${sc.defini ? (ic("ok") + " ") + t("key saved") : sc.optionnel ? t("optional key: better limits") : t("key required: the server is skipped without it")}</span>
      <input type="password" autocomplete="off" data-ext-cle="${h(x.id)}|${h(sc.nom)}" placeholder="${h(sc.defini ? t("Replace the key") : t("Paste the key"))}">
      <button class="btn btn-petit" data-ext-cle-ok="${h(x.id)}|${h(sc.nom)}">${t("Save")}</button>${sc.lien ? ` <span class="muet petit">${h(sc.lien.replace(/^https:\/\//, ""))}</span>` : ""}</div>`).join("");
}
function serveurPlugin(x, d) {
  const sc = champsServeur(x);
  const distant = x.type === "http" || x.type === "sse";
  return `<div class="plg-serveur"><div class="ligne"><span><b>${h(x.nom)}</b> <span class="etiquette">${genreServeur(x.type)}</span></span>
      <span class="espace"></span>${distant ? `<button class="btn btn-petit" data-ext-connexion="${h(x.id)}" title="${h(t("For a server that asks you to sign in (OAuth): once, valid for every project."))}">${t("Sign in")}</button>` : ""}
      <button class="btn btn-petit" data-ext-tester="${h(x.id)}" ${d.projet && ext.tests[x.id] !== "…" ? "" : "disabled"}>${t("Test")}</button></div>${sc}${testExt(x)}</div>`;
}
function testExt(x) {
  const r = ext.tests[x.id], c = ext.corr["mcp|" + x.id];
  if (c) return etatCorrection(c, "mcp", x);
  if (!r) return "";
  if (r === "…") return `<div class="muet petit">${x.type === "windows" ? t("Starting the Windows program…") : t("Starting the server in its cage… (the first time, it downloads it: up to two minutes)")}</div>`;
  const cle = /^missing key/.test(r.erreur || "");
  return r.ok ? `<div class="ext-test ok">${ic("ok")} ${r.outils && r.outils.length ? t("Works: {0} tools ({1})", [r.outils.length, h(r.outils.slice(0, 8).join(", ")) + (r.outils.length > 8 ? "…" : "")]) : t(r.note || "Works.")}</div>`
    : `<div class="ext-test echec">${ic("croix")} ${h(t(r.erreur || "Failed"))}${r.details && r.details.length ? `<pre class="texte-agent">${h(r.details.join("\n"))}</pre>` : ""}
      ${cle ? "" : boutonCorriger("mcp", x.id)}</div>`;
}
// Blender's server: how Claude works with it (blender_apercu.go)
function choixModeBlender(x) {
  const modes = [["apercu", t("Background + preview window"), t("Claude works in the background (no MCP tools: the cheapest); each run is shown in a Blender window that reloads by itself, one per folder Claude works in (on Claude's desktop when that option is on).")],
    ["arriere-plan", t("Background only"), t("Claude works in the background, no window opens.")],
    ["direct", t("In Blender's window (MCP)"), t("The pilot opens Blender before each cycle and Claude drives it through the MCP server: you see each step, it costs more.")]];
  if (!x.apercu_possible) modes.shift(); // a Mac: Claude runs Blender itself, no preview window
  const m = x.mode_blender || "apercu", choisi = modes.find((y) => y[0] === m) || modes[0];
  return `<div class="ext-mode-blender"><span class="petit">${t("How Claude works with Blender:")}</span>
    <div class="segments">${modes.map((y) => `<button class="btn btn-petit ${y[0] === m ? "btn-primaire" : ""}" data-ext-mode-blender="${h(x.id)}|${y[0]}">${y[1]}</button>`).join("")}</div>
    <div class="muet petit">${choisi[2]}</div></div>`;
}
// --- "Fix with Claude" (ext_corriger.go, ext_skill.go): an extension whose test fails here
function boutonCorriger(type, id) {
  return `<div class="ligne mt-1"><button class="btn btn-petit btn-primaire" data-ext-corriger="${type}|${h(id)}">${t("Fix with Claude")}</button>
    <span class="muet petit">${type === "mcp" ? t("Claude looks for a configuration that works on this system; it is tested before it is kept, and written for everyone.") : t("Claude rewrites a copy of the skill so that it runs on every system; you see the changes before they replace anything.")}</span></div>`;
}
function testSkill(x) {
  const c = ext.corr["skill|" + x.id]; if (c) return etatCorrection(c, "skill", x);
  const r = ext.tests["skill|" + x.id]; if (!r) return "";
  if (r === "…") return `<div class="muet petit">${t("Checking the skill and its scripts…")}</div>`;
  if (r.erreur) return `<div class="ext-test echec">${ic("croix")} ${h(t(r.erreur))}</div>`;
  const pb = r.problemes || [];
  const liste = pb.length ? `<ul class="m0 petit">${pb.map((p) => `<li>${p.grave ? ic("croix") : ic("alerte")} <code>${h(p.fichier)}</code> ${h(t(p.cle || p.message, p.args || []))}</li>`).join("")}</ul>` : "";
  if (r.ok && !pb.length) return `<div class="ext-test ok">${ic("ok")} ${t("Runs here: {0} script(s) checked", [r.scripts || 0])}</div>`;
  return `<div class="ext-test ${r.ok ? "ok" : "echec"}">${r.ok ? (ic("ok") + " ") + t("Runs here; may fail on another system:") : (ic("croix") + " ") + t("Will not run as it is on this computer:")}${liste}${boutonCorriger("skill", x.id)}</div>`;
}
function etatCorrection(c, type, x) {
  const etapes = { test: c.essai ? t("testing Claude's fix ({0}/3)…", [c.essai]) : t("testing it as it is…"), claude: type === "mcp" ? t("Claude looks for the cause and a fix ({0}/3)…", [c.essai || 1]) : t("Claude rewrites a copy of the skill…") };
  if (c.encours) return `<div class="ext-test"><span class="chat-points"><i></i><i></i><i></i></span> ${etapes[c.etape] || t("Working…")} <span class="muet petit">${t("It takes a few minutes: you can go on meanwhile.")}</span></div>`;
  const r = c.resultat || {};
  const fermer = `<button class="btn btn-petit" data-ext-corr-fermer="${type}|${h(x.id)}">${t("Close")}</button>`;
  const athanor = r.athanor ? `<div class="petit mt-1">${t("Athanor's own way of running it is at fault: {0}", [h(r.athanor)])} <span class="muet">${t("(written for the next version of Athanor)")}</span></div>` : "";
  if (r.deja) return `<div class="ext-test ok">${ic("ok")} ${t("It works already: nothing to fix.")} ${fermer}</div>`;
  if (r.manque) return `<div class="ext-test echec">${ic("croix")} ${t("A program is missing on this computer: {0}", [h(r.manque)])}${r.explication ? `<div class="petit">${h(r.explication)}</div>` : ""}
    <div class="ligne mt-1"><a class="btn btn-petit" href="#sante">${t("Setup & health")}</a>${fermer}</div></div>`;
  if (type === "mcp" && r.ok) return `<div class="ext-test ok">${ic("ok")} ${t("Fixed by Claude: it works now ({0} tools).", [(r.outils || []).length])}${r.explication ? `<div class="petit">${h(r.explication)}</div>` : ""}
    <div class="muet petit">${t("Kept in this computer's library (Undo puts back the previous one) and written for everyone in logs/corrections.")}</div>${athanor}<div class="ligne mt-1">${fermer}</div></div>`;
  if (type === "skill" && r.fichiers && r.fichiers.length) {
    const reste = (r.apres || []).filter((p) => p.grave);
    return `<div class="ext-test ${r.ok ? "ok" : "echec"}">${r.ok ? (ic("ok") + " ") + t("Claude's fix passes the test. Look at the changes, then apply them.") : (ic("alerte") + " ") + t("Claude's fix still fails the test: {0}", [h(reste.map((p) => p.fichier + ": " + t(p.cle || p.message, p.args || [])).join("; "))])}
      ${r.explication ? `<div class="petit">${h(r.explication)}</div>` : ""}
      <div class="muet petit">${t("Files changed: {0}", [r.fichiers.map((f) => h(f)).join(", ")])}</div>
      <pre class="texte-agent diff">${diffColore(r.diff || "")}</pre>${athanor}
      <div class="ligne mt-1"><button class="btn btn-petit btn-primaire" data-ext-corr-appliquer="${h(x.id)}">${t("Apply the fix")}</button>${fermer}</div></div>`;
  }
  const essais = (r.essais || []).map((e, i) => `<li>${h(e.explication || t("Try {0}", [i + 1]))} → <span class="erreur">${h(t(e.erreur || ""))}</span></li>`).join("");
  return `<div class="ext-test echec">${ic("croix")} ${h(t(r.erreur || "No fix found"))}${r.explication ? `<div class="petit">${h(r.explication)}</div>` : ""}${essais ? `<ul class="m0 petit">${essais}</ul>` : ""}${athanor}
    <div class="ligne mt-1"><button class="btn btn-petit" data-ext-corriger="${type}|${h(x.id)}">${t("Try again")}</button>${fermer}</div></div>`;
}
function diffColore(d) {
  return h(d).split("\n").map((l) => l.replace(/\r$/, "␍")).map((l) => /^\+(?!\+\+)/.test(l) ? `<span class="ajout">${l}</span>` : /^-(?!--)/.test(l) ? `<span class="retrait">${l}</span>` : /^@@/.test(l) ? `<span class="muet">${l}</span>` : l).join("\n");
}
function correctionFaite(x, type) {
  if (!x.correction) return "";
  return `<div class="muet petit ext-corrige">${x.correction.le ? t("Fixed by Claude on {0}", [h(x.correction.le)]) : t("Fixed by Claude")}${x.correction.explication ? ": " + h(x.correction.explication) : ""}
    <button class="btn btn-petit" data-ext-corr-annuler="${type}|${h(x.id)}">${t("Undo the fix")}</button></div>`;
}
// the fixes written for everyone (logs/corrections): into a copy of Athanor's code, then commit and push
function blocRapports() {
  const l = ext.rapports || []; if (!l.length) return "";
  const lignes = l.slice(0, 12).map((r) => `<li><b>${h(r.nom || r.id)}</b> <span class="etiquette">${h(r.genre === "skill" ? "skill" : "MCP")}</span> <span class="muet">${h(r.systeme)} · ${h(r.le)}</span>
      ${r.catalogue ? ` <span class="etiquette">${t("verified catalog")}</span>` : ""}${r.apres || (r.fichiers || []).length ? "" : ` <span class="muet">${t("no fix found")}</span>`}
      ${r.explication ? `<div class="petit">${h(r.explication)}</div>` : ""}${r.athanor ? `<div class="petit">${h(r.athanor)}</div>` : ""}</li>`).join("");
  return `<div class="bloc"><h2>${t("Fixes for everyone")} <span class="muet">${l.length}</span></h2>
    <p class="muet petit">${t("What Claude fixed or found on this computer, kept in logs/corrections of Athanor's folder. The verified catalog's fixes can be written into your copy of Athanor's code: commit and push it, and every Athanor gets them.")}</p>
    <ul class="ext-rapports">${lignes}</ul>
    <label class="champ mt-1"><span>${t("Your copy of Athanor's code")}</span>${champDossier("ext-code", ext.code || "", "", false, t("Choose the folder of Athanor's code"))}</label>
    <div class="ligne mt-1"><button class="btn" data-ext-rapports-appliquer>${t("Write the catalog's fixes into it")}</button></div></div>`;
}
async function suivreCorrection(cle) {
  const [type, id] = cle.split("|");
  for (;;) {
    await new Promise((ok) => setTimeout(ok, 2500));
    const c = await api("extensions/corriger?type=" + encodeURIComponent(type) + "&id=" + encodeURIComponent(id)).catch(() => null);
    if (!c) continue;
    ext.corr[cle] = c;
    if (etat.page === "extensions") rendrePage();
    if (!c.encours) {
      if (type === "mcp" && c.resultat && c.resultat.ok && !c.resultat.deja) { delete ext.tests[id]; toast(t("Fixed by Claude: it works now ({0} tools).", [(c.resultat.outils || []).length]), "ok"); }
      return;
    }
  }
}
async function pagePlugins(d) {
  let p = await api("plugins");
  const officiel = (p.marches || [])[0];
  if (officiel && !officiel.charge && !officiel.erreur && !plg.chargeAuto) {
    // the first visit: the official catalog is downloaded once (then on "Refresh")
    plg.chargeAuto = true;
    await api("plugins/marche", "POST", { action: "actualiser", id: officiel.id }).catch(() => {});
    p = await api("plugins");
  }
  const occ = (c) => plg.occupe === c ? "disabled" : "";
  const serveurs = {}; for (const x of d.mcp || []) if (x.plugin) (serveurs[x.plugin] = serveurs[x.plugin] || []).push(x);
  const installes = (p.plugins || []).map((x) => `<div class="ext-ligne ${x.actif ? "actif" : ""}">
      <label class="interrupteur" title="${h(d.projet ? t("Used by “{0}”", [d.projet]) : t("Choose a project first"))}"><input type="checkbox" data-plg-actif="${h(x.id)}" ${x.actif ? "checked" : ""} ${d.projet ? "" : "disabled"}></label>
      <div class="ext-corps">
        <div class="ext-nom">${h(x.nom)} ${x.version ? `<span class="muet petit">${h(x.version)}</span>` : ""} ${x.auteur ? `<span class="muet petit">· ${t("by {0}", [h(x.auteur)])}</span>` : ""}</div>
        ${x.description ? `<div class="ext-desc">${h(x.description)}</div>` : ""}
        <div class="muet petit ext-source">${h(resumePlugin(x))}${x.source ? " · " + h(x.source) : ""}</div>
        ${(x.ecartes || []).length ? `<div class="muet petit">${ic("alerte")} ${t("Left out, they would run outside Claude's sandbox: {0}", [x.ecartes.join(", ")])}</div>` : ""}
        ${(serveurs[x.id] || []).map((s) => serveurPlugin(s, d)).join("")}
      </div>
      <div class="ext-actions"><button class="btn btn-petit" data-plg-maj data-plg-installer="${h(x.marche)}|${h(x.entree || x.id)}" ${occ("i|" + x.marche + "|" + (x.entree || x.id))} title="${h(t("Download its latest version"))}">${plg.occupe === "i|" + x.marche + "|" + (x.entree || x.id) ? t("Updating…") : t("Update")}</button>
        <button class="btn btn-petit btn-danger" data-plg-retirer="${h(x.id)}" title="${h(t("Remove"))}">${ic("croix")}</button></div></div>`).join("");
  // the catalog: every plugin of every marketplace, filtered here
  const q = plg.q.toLowerCase(), cat = p.catalogue || [];
  const categories = [...new Set(cat.map((x) => x.categorie).filter(Boolean))].sort();
  const filtres = cat.filter((x) => (!plg.categorie || x.categorie === plg.categorie) && (!plg.marche || x.marche === plg.marche)
    && (!q || (x.nom + " " + x.description + " " + (x.auteur || "")).toLowerCase().includes(q)));
  const cartes = filtres.slice(0, plg.n).map((x) => `<div class="ext-carte">
      <div class="ext-nom">${h(x.nom)} ${x.categorie ? `<span class="etiquette">${h(x.categorie)}</span>` : ""}</div>
      <div class="ext-desc">${h(x.description)}</div>
      <div class="muet petit">${[x.auteur && t("by {0}", [h(x.auteur)]), x.source && h(x.source)].filter(Boolean).join(" · ")}</div>
      ${x.raison ? `<div class="muet petit">${h(t(x.raison))}</div>` : ""}
      <div class="ligne">${x.installe ? `<span class="ok petit">${ic("ok")} ${t("Installed")}</span>` : x.raison ? "" : `<button class="btn btn-petit btn-primaire" data-plg-installer="${h(x.marche)}|${h(x.nom)}" ${occ("i|" + x.marche + "|" + x.nom)}>${plg.occupe === "i|" + x.marche + "|" + x.nom ? t("Installing…") : t("Install")}</button>`}
        ${x.homepage && /^https:\/\//.test(x.homepage) ? `<a href="#" class="petit" data-lien="${h(x.homepage)}">${t("Web page")}</a>` : ""}</div></div>`).join("");
  const marches = (p.marches || []).map((m) => `<div class="ligne petit"><span><b>${h(m.nom)}</b> <span class="muet">${m.depot ? "github.com/" + h(m.depot) : h(m.url || "")} · ${m.charge ? t("{0} plugin(s)", [m.n]) : m.erreur ? h(t(m.erreur)) : t("not loaded yet")}${m.maj ? " · " + t("updated {0}", [h(m.maj)]) : ""}</span></span><span class="espace"></span>
      <button class="btn btn-petit" data-plg-marche="actualiser|${h(m.id)}" ${occ("m|" + m.id)}>${plg.occupe === "m|" + m.id ? t("Loading…") : t("Refresh")}</button>
      ${m.id === "claude-plugins-official" ? "" : `<button class="btn btn-petit btn-danger" data-plg-marche="retirer|${h(m.id)}" title="${h(t("Remove"))}">${ic("croix")}</button>`}</div>`).join("");
  return `<div class="bloc"><h2>${t("In Athanor")}</h2>
      <p class="muet petit">${d.projet ? t("The switch turns it on or off for “{0}”.", [d.projet]) : t("Choose a project to switch them on or off.")} ${t("A plugin brings skills, commands, sub-agents and MCP servers at once. Keys and sign-ins are given once here, for every project.")}</p>
      ${installes || `<div class="vide">${t("No plugin installed yet: pick one from the catalog below.")}</div>`}</div>
    <div class="bloc"><h2>${t("Catalog")} <span class="muet petit">${cat.length}</span></h2>
      <p class="muet petit">${t("The plugins of Claude Code's official marketplace and of the marketplaces you add. Not checked by Athanor: install what you trust. Their hooks and LSP servers are always left out; their MCP servers run like the others (local ones in a cage).")}</p>
      <div class="ligne"><input type="text" id="plg-q" class="large" value="${h(plg.q)}" placeholder="${h(t("Search: shopify, stripe, notion, figma, database…"))}">
        <select id="plg-categorie"><option value="">${t("All categories")}</option>${categories.map((c) => `<option value="${h(c)}" ${plg.categorie === c ? "selected" : ""}>${h(c)}</option>`).join("")}</select>
        ${(p.marches || []).length > 1 ? `<select id="plg-marche"><option value="">${t("All marketplaces")}</option>${p.marches.map((m) => `<option value="${h(m.id)}" ${plg.marche === m.id ? "selected" : ""}>${h(m.nom)}</option>`).join("")}</select>` : ""}</div>
      <div class="muet petit mt-1">${t("{0} plugin(s) found", [filtres.length])}</div>
      <div class="ext-catalogue mt-1">${cartes || `<div class="vide">${cat.length ? t("Nothing found: try another word.") : t("The catalog is not loaded: Refresh below.")}</div>`}</div>
      ${filtres.length > plg.n ? `<div class="ligne mt-1"><button class="btn" data-plg-plus>${t("Show more")}</button></div>` : ""}</div>
    <div class="bloc"><h2>${t("Marketplaces")}</h2>${marches}
      <h3>${t("Add a marketplace")}</h3>
      <p class="muet petit">${t("A GitHub repository holding .claude-plugin/marketplace.json (owner/repo or its link), or the https address of a marketplace.json.")}</p>
      <div class="ligne"><input type="text" id="plg-marche-texte" class="large" placeholder="owner/repo"><button class="btn" data-plg-marche="ajouter|" ${occ("m|")}>${plg.occupe === "m|" ? t("Loading…") : t("Add")}</button></div></div>`;
}
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "extensions") return;
  const b = ev.target.closest("[data-plg-installer], [data-plg-retirer], [data-plg-marche], [data-plg-plus], [data-ext-connexion]"); if (!b) return;
  const d = b.dataset;
  if (d.plgPlus !== undefined) { plg.n += 60; return rendrePage(); }
  if (d.extConnexion) return action(api("extensions/connexion", "POST", { id: d.extConnexion }));
  if (d.plgInstaller) {
    const [marche, ...nom] = d.plgInstaller.split("|");
    plg.occupe = "i|" + d.plgInstaller; await rendrePage();
    // an update first reads the marketplace again: it gives the plugin's latest commit
    if (d.plgMaj !== undefined) await api("plugins/marche", "POST", { action: "actualiser", id: marche }).catch(() => {});
    await action(api("plugins/installer", "POST", { marche, nom: nom.join("|") })); plg.occupe = ""; return rendrePage();
  }
  if (d.plgRetirer) {
    if (!(await confirmer(t("Remove the plugin “{0}” from Athanor? It is switched off in every project, with its MCP servers and their keys.", [d.plgRetirer]), { ok: t("Remove"), danger: true }))) return;
    if (await action(api("plugins/retirer", "POST", { id: d.plgRetirer }))) rendrePage(); return;
  }
  if (d.plgMarche) {
    const [act, id] = d.plgMarche.split("|");
    if (act === "retirer" && !(await confirmer(t("Remove this marketplace? The plugins installed from it stay."), { ok: t("Remove"), danger: true }))) return;
    const texte = act === "ajouter" ? $("#plg-marche-texte").value.trim() : "";
    if (act === "ajouter" && !texte) return;
    plg.occupe = "m|" + (id || ""); await rendrePage();
    await action(api("plugins/marche", "POST", { action: act, id, texte })); plg.occupe = ""; return rendrePage();
  }
});
$("#page").addEventListener("input", (ev) => {
  if (ev.target.id !== "plg-q") return;
  plg.q = ev.target.value; plg.n = 60;
  clearTimeout(plg.minuterie); plg.minuterie = setTimeout(async () => { const pos = ev.target.selectionStart; await rendrePage(); const z = $("#plg-q"); if (z) { z.focus(); z.setSelectionRange(pos, pos); } }, 250);
});
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target;
  if (i.id === "plg-categorie") { plg.categorie = i.value; plg.n = 60; return rendrePage(); }
  if (i.id === "plg-marche") { plg.marche = i.value; plg.n = 60; return rendrePage(); }
  if (!i.dataset.plgActif) return;
  const r = await action(api("plugins/projet", "POST", { id: i.dataset.plgActif, actif: i.checked }));
  if (!r) i.checked = !i.checked; else rendrePage();
});

$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "extensions") return;
  const b = ev.target.closest("[data-ext-rechercher], [data-ext-apercu], [data-ext-installer-res], [data-ext-onglet], [data-ext-installer], [data-ext-chercher], [data-ext-installer-trouves], [data-ext-creer], [data-ext-mcp-ajouter], [data-ext-voir], [data-ext-enregistrer], [data-ext-mcp-enregistrer], [data-ext-tester], [data-ext-retirer], [data-ext-cle-ok], [data-ext-corriger], [data-ext-corr-fermer], [data-ext-corr-appliquer], [data-ext-corr-annuler], [data-ext-tester-skill], [data-ext-rapports-appliquer], [data-ext-mode-blender]");
  if (!b) return;
  const d = b.dataset;
  if (d.extOnglet) { ext.onglet = d.extOnglet; ext.voir = null; ext.apercu = null; return rendrePage(); }
  if (d.extRechercher !== undefined) {
    const o = ext.onglet, q = $("#ext-q").value.trim(); if (!q) return;
    ext.recherche[o].q = q; ext.occupe = "recherche"; ext.apercu = null; await rendrePage();
    const r = await action(api("extensions/recherche", "POST", { type: o === "skills" ? "skill" : "mcp", q }));
    ext.occupe = ""; ext.recherche[o].res = r ? r.resultats : ext.recherche[o].res; return rendrePage();
  }
  if (d.extApercu !== undefined) {
    const i = Number(d.extApercu), x = ext.recherche.skills.res[i];
    if (ext.apercu && ext.apercu.i === i) { ext.apercu = null; return rendrePage(); }
    ext.apercu = { i, texte: "…" }; await rendrePage();
    const r = await action(api("extensions/github", "POST", { url: x.url, nom: x.nom, apercu: true }));
    ext.apercu = r ? { i, texte: r.texte || "" } : null; return rendrePage();
  }
  if (d.extInstallerRes !== undefined) {
    const o = ext.onglet, i = Number(d.extInstallerRes), x = ext.recherche[o].res[i];
    ext.occupe = "res|" + i; await rendrePage();
    const r = o === "skills" ? await action(api("extensions/github", "POST", { url: x.url, nom: x.nom })) : await action(api("extensions/registre", "POST", { nom: x.nom }));
    ext.occupe = ""; if (r) x.installe = true; return rendrePage();
  }
  if (d.extInstaller) {
    const [type, id] = d.extInstaller.split("|"); ext.occupe = d.extInstaller; await rendrePage();
    await action(api("extensions/catalogue", "POST", { type, id })); ext.occupe = ""; return rendrePage();
  }
  if (d.extChercher !== undefined) {
    ext.lien = $("#ext-lien").value.trim(); if (!ext.lien) return;
    ext.occupe = "github"; ext.trouves = null; await rendrePage();
    const r = await action(api("extensions/github", "POST", { url: ext.lien }));
    ext.occupe = ""; ext.trouves = r && r.skills ? r : null; return rendrePage();
  }
  if (d.extInstallerTrouves !== undefined && ext.trouves) {
    const chemins = [...document.querySelectorAll("[data-ext-trouve]")].filter((c) => c.checked).map((c) => ext.trouves.skills[Number(c.dataset.extTrouve)].chemin);
    if (!chemins.length) return;
    ext.occupe = "github"; await rendrePage();
    const r = await action(api("extensions/github", "POST", { url: ext.lien, chemins }));
    ext.occupe = ""; if (r) { ext.trouves = null; ext.lien = ""; } return rendrePage();
  }
  if (d.extCreer !== undefined) {
    const r = await action(api("extensions/skill", "POST", { nom: $("#ext-nom").value, description: $("#ext-description").value, contenu: $("#ext-contenu").value }));
    if (r) rendrePage(); return;
  }
  if (d.extMcpAjouter !== undefined) {
    const r = await action(api("extensions/mcp", "POST", { nom: $("#ext-mcp-nom").value, source: $("#ext-mcp-source").value, texte: $("#ext-mcp-texte").value, windows: $("#ext-mcp-windows").checked }));
    if (r) rendrePage(); return;
  }
  if (d.extVoir) {
    const [type, id] = d.extVoir.split("|");
    if (ext.voir && ext.voir.id === id && ext.voir.type === type) { ext.voir = null; return rendrePage(); }
    const r = await action(api(`extensions/voir?type=${type}&id=${encodeURIComponent(id)}`));
    if (r) { ext.voir = { type, id, texte: r.texte, fichiers: r.fichiers, modifiable: !!r.modifiable }; rendrePage(); } return;
  }
  if (d.extMcpEnregistrer) {
    const texte = document.querySelector(`[data-ext-texte="${CSS.escape(d.extMcpEnregistrer)}"]`).value;
    const r = await action(api("extensions/mcp/modifier", "POST", { id: d.extMcpEnregistrer, texte }));
    if (r) { ext.voir = null; rendrePage(); } return;
  }
  if (d.extEnregistrer) {
    const texte = document.querySelector(`[data-ext-texte="${CSS.escape(d.extEnregistrer)}"]`).value;
    const r = await action(api("extensions/skill", "POST", { id: d.extEnregistrer, contenu: texte }));
    if (r) { ext.voir = null; rendrePage(); } return;
  }
  if (d.extCorriger) {
    const [type, id] = d.extCorriger.split("|");
    const r = await action(api("extensions/corriger", "POST", { type, id }));
    if (r) { ext.corr[d.extCorriger] = { encours: true, etape: "test", essai: 0 }; rendrePage(); suivreCorrection(d.extCorriger); }
    return;
  }
  if (d.extModeBlender) {
    const [id, mode] = d.extModeBlender.split("|");
    const r = await action(api("extensions/mode-blender", "POST", { id, mode }));
    if (r) rendrePage();
    return;
  }
  if (d.extCorrFermer) { delete ext.corr[d.extCorrFermer]; return rendrePage(); }
  if (d.extCorrAppliquer) {
    b.disabled = true;
    const r = await action(api("extensions/correction/appliquer", "POST", { id: d.extCorrAppliquer }));
    if (r && r.ok) { delete ext.corr["skill|" + d.extCorrAppliquer]; delete ext.tests["skill|" + d.extCorrAppliquer]; toast(t("The fix is applied."), "ok"); }
    else if (r) toast(t(r.erreur || "Failed"), "erreur");
    return rendrePage();
  }
  if (d.extCorrAnnuler) {
    const [type, id] = d.extCorrAnnuler.split("|");
    if (!(await confirmer(t("Undo Claude's fix of “{0}”? What it replaced comes back.", [id]), { ok: t("Undo the fix") }))) return;
    const r = await action(api("extensions/correction/annuler", "POST", { type, id }));
    if (r && r.ok === false) toast(t(r.erreur || "Failed"), "erreur");
    delete ext.tests[id]; delete ext.tests["skill|" + id];
    return rendrePage();
  }
  if (d.extTesterSkill) {
    const cle = "skill|" + d.extTesterSkill; ext.tests[cle] = "…"; delete ext.corr[cle]; await rendrePage();
    ext.tests[cle] = await api("extensions/tester-skill", "POST", { id: d.extTesterSkill }).catch((e) => ({ ok: false, erreur: e.message, problemes: [] }));
    return rendrePage();
  }
  if (d.extRapportsAppliquer !== undefined) {
    ext.code = ($("#ext-code") || {}).value || "";
    b.disabled = true;
    const r = await action(api("extensions/corrections/appliquer", "POST", { dossier: ext.code }));
    b.disabled = false;
    if (r) await confirmer(r.texte || "", { titre: t("Fixes for everyone"), ok: t("OK"), annuler: "" });
    return rendrePage();
  }
  if (d.extTester) {
    const id = d.extTester; ext.tests[id] = "…"; delete ext.corr["mcp|" + id]; await rendrePage();
    ext.tests[id] = await api("extensions/tester", "POST", { id }).catch((e) => ({ ok: false, erreur: e.message }));
    return rendrePage();
  }
  if (d.extCleOk) {
    const [id, nom] = d.extCleOk.split("|"); const champ = document.querySelector(`[data-ext-cle="${CSS.escape(d.extCleOk)}"]`);
    const r = await action(api("extensions/secret", "POST", { id, nom, valeur: champ.value })); if (r) rendrePage(); return;
  }
  if (d.extRetirer) {
    const [type, id] = d.extRetirer.split("|");
    if (!(await confirmer(t("Remove “{0}” from Athanor? It is switched off in every project.", [id]), { ok: t("Remove"), danger: true }))) return;
    const r = await action(api("extensions/retirer", "POST", { type, id })); if (r) { delete ext.tests[id]; rendrePage(); } return;
  }
});
$("#page").addEventListener("change", async (ev) => {
  const ag = ev.target.closest("[data-ag-actif]");
  if (ag) { const r = await action(api("equipe/agents", "POST", { action: "activer", ancien: ag.dataset.agActif, actif: ag.checked })); if (!r) ag.checked = !ag.checked; else rendrePage(); return; }
  const c = ev.target.closest("[data-ext-actif]"); if (!c) return;
  const [type, id] = c.dataset.extActif.split("|");
  const r = await action(api("extensions/projet", "POST", { type, id, actif: c.checked }));
  if (!r) c.checked = !c.checked; else c.closest(".ext-ligne").classList.toggle("actif", c.checked);
});
$("#page").addEventListener("keydown", (ev) => {
  if (ev.key === "Enter" && ev.target.id === "ext-lien") { ev.preventDefault(); document.querySelector("[data-ext-chercher]").click(); }
  if (ev.key === "Enter" && ev.target.id === "ext-q") { ev.preventDefault(); document.querySelector("[data-ext-rechercher]").click(); }
});

// --- requests
// --- attached files: kept in the browser until the request is saved, then sent to the workshop
// (.athanor/attachments/), listed in the request for Claude
const TAILLE_PIECE_MAX = 50 * 1024 * 1024;
function tailleCourte(n) { return n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : n >= 1024 ? Math.ceil(n / 1024) + " KB" : n + " B"; }
function zonePieces(id) {
  return `<div class="pieces" data-pieces="${id}">
    <input type="file" multiple hidden id="${id}-fichiers">
    <div class="ligne"><button type="button" class="btn btn-petit" data-choisir-pieces="${id}">${t("Attach files")}</button>
      <span class="muet petit">${t("or drop them here: images, PDF, text, documents, data (50 MB at most each)")}</span></div>
    <ul class="pieces-liste" id="${id}-liste">${listePieces(id)}</ul></div>`;
}
function listePieces(id) {
  return (etat.pieces[id] || []).map((f, i) => `<li><span>${h(f.name)}</span> <span class="muet petit">${h(tailleCourte(f.size))}</span> <button type="button" class="btn-lien" data-retirer-piece="${id}|${i}" title="${h(t("Remove"))}">${ic("croix")}</button></li>`).join("");
}
function ajouterPieces(id, fichiers) {
  if (id === "hc") return ajouterPiecesHub(fichiers); // the home conversation: its own types and size
  const l = etat.pieces[id] = etat.pieces[id] || [];
  for (const f of fichiers) {
    if (f.size > TAILLE_PIECE_MAX) { toast(t("{0} is too large (50 MB at most).", [f.name]), "erreur"); continue; }
    if (!l.some((x) => x.name === f.name && x.size === f.size)) l.push(f);
  }
  const ul = $("#" + id + "-liste"); if (ul) ul.innerHTML = listePieces(id);
}
// one file into the workshop ({nom, chemin, taille}); cible: "demande", a queue file or "chat" (api_pieces.go)
async function envoyerPiece(f, cible, projet) {
  const r = await fetch("api/pieces?p=" + encodeURIComponent(projet) + "&cible=" + encodeURIComponent(cible), {
    method: "POST", headers: { "X-Athanor": CSRF, "X-Nom-Fichier": encodeURIComponent(f.name) }, body: f });
  const d = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(d.erreur_key ? t(d.erreur_key, d.args || []) : t("Error {0}", [r.status]));
  return d;
}
// cible: "demande" (REQUEST.md) or a queue file; projet: the project's name
async function envoyerPieces(id, cible, projet) {
  const fichiers = etat.pieces[id] || [];
  let ok = 0;
  for (const f of fichiers) {
    try { await envoyerPiece(f, cible, projet); ok++; } catch (e) { toast(t("{0} could not be attached: {1}", [f.name, e.message]), "erreur"); }
  }
  etat.pieces[id] = [];
  const ul = $("#" + id + "-liste"); if (ul) ul.innerHTML = "";
  if (ok) toast(t("{0} file(s) attached to the request.", [ok]), "ok");
}

// S12 (M317): the buttons of the one request form: a note (Right away), or a request (a stopped project can start on it)
const actionsDemande = () => etat.ndVite ? `<button class="btn btn-primaire" id="nd-ajouter">${t("Add the note")}</button>`
  : etat.vue && etat.vue.projet && etat.vue.kit_valide && !etat.vue.actif
    ? `<button class="btn btn-primaire" id="nd-demarrer">${t("Add and start")}</button><button class="btn" id="nd-ajouter">${t("Add without starting")}</button>`
    : `<button class="btn btn-primaire" id="nd-ajouter">${t("Add to the queue")}</button>`;
document.addEventListener("change", (ev) => { // the typed text stays: only the title and the buttons change
  if (ev.target.name !== "nd-quand") return;
  etat.ndVite = ev.target.value === "vite";
  $("#nd-titre-champ").hidden = etat.ndVite; $("#nd-actions").innerHTML = actionsDemande();
});
pages.demandes = async () => {
  const d = suivreDonnees("demandes", await api("demandes"));
  const planTexte = (await api("plan").catch(() => ({ texte: "" }))).texte || "";
  const plan = d.plan || [];
  const enCours = d.demande && !/^\s*$/.test(d.demande.replace(/^#.*$/gm, "").replace(/^\(.*\)$/gm, ""));
  const titreDemande = (d.demande.match(/^#\s*(.+)$/m) || [])[1] || t("Current request");
  return `
  <div class="grille grille-2">
    <div class="colonne">
      <div class="bloc"><h2>${t("New request")}</h2>
        <p class="intro petit">${t("A request changes the project. To ask a question without changing anything, use the Chat tab.")}</p>
        <div class="nd-quand" role="radiogroup" aria-label="${h(t("When"))}">
          <label class="radio srv-facon"><input type="radio" name="nd-quand" value=""${etat.ndVite ? "" : " checked"}> <span><b>${t("After the current request")}</b><br><span class="muet petit">${t("It is time-stamped and queued. Claude takes it when the current request is finished; you can change the order.")}</span></span></label>
          <label class="radio srv-facon"><input type="radio" name="nd-quand" value="vite"${etat.ndVite ? " checked" : ""}> <span><b>${t("Right away")}</b><br><span class="muet petit">${t("To correct without waiting: Claude reads it at the start of the next cycle, during the current request.")}</span></span></label>
        </div>
        <label class="champ" id="nd-titre-champ"${etat.ndVite ? " hidden" : ""}><span>${t("Short title")}</span><input type="text" id="nd-titre" placeholder="${h(t("e.g. ten levels, each with its own music"))}"></label>
        <label class="champ"><span>${t("What you want")}</span><textarea id="nd-texte" rows="6" placeholder="${h(t("Describe the expected result, for whom, on which platform. Technologies are free unless you impose one."))}"></textarea></label>
        ${barreAmeliorer("nd-texte")}
        ${zonePieces("nd")}
        <div class="ligne" id="nd-actions">${actionsDemande()}</div>
      </div>
      <div class="bloc"><details><summary>${t("Edit the request")}</summary>
        <textarea id="dm-texte" class="code" rows="18">${h(d.demande)}</textarea>
        <div class="ligne mt-1"><button class="btn" id="dm-enregistrer">${t("Save the file")}</button><button class="btn" data-ouvrir="demande">${t("Open in the editor")}</button></div></details></div>
      <div class="bloc"><details><summary>${t("Edit the plan")}</summary>
        <p class="muet petit">${t("Claude's working document: milestones, files, dependencies, acceptance criteria. Edit it here when the buttons on the milestones are not enough; Claude follows it from the next cycle.")}</p>
        <textarea id="pl-texte" class="code" rows="18">${h(planTexte)}</textarea>
        <div class="ligne mt-1"><button class="btn" id="pl-enregistrer">${t("Save the plan")}</button><button class="btn" data-ouvrir="plan">${t("Open in the editor")}</button></div></details></div>
    </div>
    <div class="colonne colonne-etat">
      <div class="bloc"><h2>${t("Where things stand")}</h2>
      <div class="flux">
        ${[...d.faites.filter((f) => f.livree), ...d.faites.filter((f) => !f.livree)].map((f) => `<div class="carte-demande ${f.livree ? "faite" : "integree"}"><div class="num">${f.livree ? ic("ok") : "+"}</div><div class="corps"><div class="titre">${h(f.titre)}</div><div class="meta">${f.livree ? t("done") : t("added to the plan")}${f.date ? " · " + h(f.date) : ""}</div></div></div>`).join("")}
        ${enCours ? `<div class="carte-demande en-cours"><div class="num">${ic("lecture")}</div><div class="corps"><div class="titre">${h(titreDemande)}</div><div class="meta">${etat.vue && etat.vue.actif ? t("in progress") : t("current request, pilot stopped")}</div>
          ${plan.length ? `<ul class="plan jalons-mini">${listePlan(plan, true)}</ul>` : ""}
          </div></div>` : `<div class="vide">${t("No current request. Write the first one on the left: it becomes the project's request.")}</div>`}
        ${d.attente.map((a, i) => `<div class="carte-demande" data-fichier="${h(a.fichier)}"><div class="num">${i + 1}</div><div class="corps"><div class="titre">${h(a.apercu || a.nom)}</div><div class="meta">${t("queued")}</div></div>
          <div class="tools"><button class="btn btn-petit" data-monter title="${h(t("Move up"))}" ${i === 0 ? "disabled" : ""}>${ic("haut")}</button><button class="btn btn-petit" data-descendre title="${h(t("Move down"))}" ${i === d.attente.length - 1 ? "disabled" : ""}>${ic("descendre")}</button><button class="btn btn-petit btn-danger" data-retirer title="${h(t("Remove"))}">${ic("croix")}</button></div></div>`).join("")}
      </div></div>
    </div>
  </div>`;
};

async function reordonner(fichier, sens) {
  const d = await api("demandes");
  const ordre = d.attente.map((a) => a.fichier);
  const i = ordre.indexOf(fichier), j = i + sens;
  if (i < 0 || j < 0 || j >= ordre.length) return;
  [ordre[i], ordre[j]] = [ordre[j], ordre[i]];
  await action(api("demandes/ordre", "POST", { ordre }));
  rendrePage();
}

// --- M292: the Deployment tab: the project's one deployment (server, address, API, plan, moment), saved by
// POST /api/projets/{nom}/deploiement in any state of the project. M293: above the form, the state of the site
// (never red while its first deployment is to prepare or in progress), its health, its history and the way back;
// an older project with several sites has one sheet per address, and any of them can become its deployment
const dep = { projet: "", f: null, dispo: [] }; // f: the form as typed, kept until Save or Cancel; dispo: the servers of this PC
const MOMENTS_DEPLOIEMENT = [["jalon", "After each milestone"], ["livraison", "At delivery"], ["", "Only when I ask"]];
const formDep = () => dep.f; // the form of the Deployment tab
const pucesDeploiement = (cle, pre = "dep") => formDep(pre)[cle].map((m, i) => `<span class="puce-mention puce-${m.type}">${typeMention(m)}${h(m.nom)}${pre === "dep" && (etat.vue || {}).distant ? "" : `<button type="button" class="puce-x" data-dep-retirer="${cle}:${i}" aria-label="${h(t("Remove {0}", [m.nom]))}">×</button>`}</span>`).join("")
  // S6 (M317): the servers not chosen yet are offered at once, one click each (the field still searches)
  + (cle !== "serveurs" || pre === "dep" && (etat.vue || {}).distant ? "" : dep.dispo.filter((x) => !formDep(pre).serveurs.some((m) => m.ref === x.id)).slice(0, 6).map((x) => `<button type="button" class="btn btn-petit puce-sugg" data-dep-sugg="${h(x.id)}" title="${h(x.hote || "")}">+ ${h(x.nom)}</button>`).join(""))
  || `<span class="muet petit">${t(cle === "serveurs" ? "No server chosen yet." : "No API chosen yet.")}</span>`;
const actionsDeploiement = () => `<button type="submit" class="btn btn-primaire"${dep.f.modifie ? "" : " disabled"}>${t("Save")}</button>${dep.f.modifie ? `<button type="button" class="btn" data-dep-annuler>${t("Cancel")}</button>` : ""}`;
function ficheSite(d, nom, nomSrv, distant) {
  const e = d.sites[nom], courant = nom === d.courant, r = courant && d.relais, web = /^https?:\/\//.test(e.url || "");
  return `<section class="env-carte${courant ? " dep-courant" : ""}" data-env="${h(nom)}" data-titre="${h(e.url || d.projet)}" data-protection="${h(e.protection || "aucune")}"${(d.prudence || []).includes(nom) ? " data-prudence" : ""} aria-label="${h(e.url || t("No address yet."))}">
    <h3>${web ? `<a href="${h(e.url)}" target="_blank" rel="noopener">${h(e.url)}</a>` : `<span class="muet">${t("No address yet.")}</span>`}</h3>
    ${r ? `<div class="dep-relais">${ligneRelais(r, false)}</div>` : ""}
    ${r && r.etat === "a_preparer" ? `<p class="petit">${t("The first deployment is still to be made: an agent will read the project and your plan, set up the server and put the project online.")}</p>
      ${distant ? "" : `<button type="button" class="btn btn-primaire btn-petit" data-dep-preparer>${t("Prepare now")}</button>`}`
    : courant && !e.deploiement && (e.serveurs || []).length && !(r && r.etat === "preparation") && ((d.deploiements || {})[nom] || []).length ? `<p class="petit">${t("The first deployment did not go through. Relaunch it: an agent reads your plan for the servers again, installs what is missing and puts the project online.")}</p>
      ${distant ? "" : `<button type="button" class="btn btn-primaire btn-petit" data-dep-preparer>${t("Relaunch the first deployment")}</button>`}` : ""}
    ${courant ? "" : `<p class="muet petit">${(e.serveurs || []).length ? h(t("Servers") + " " + e.serveurs.map(nomSrv).join(", ")) : t("No server chosen yet.")}</p>`}
    ${!courant && (d.anciens || []).includes(nom) ? `<p class="petit dep-ancien" role="note">${h(t("Athanor no longer updates {0}: make it the project's deployment to go on deploying it.", [e.url || nom]))}</p>` : ""}
    <p class="petit attention env-erreur" role="alert" hidden></p>
    ${blocSante((d.sante || {})[nom], e, d.projet + "/" + nom)}
    ${blocDeploiements(nom, e, (d.deploiements || {})[nom] || [], distant || !courant)}
    ${courant || distant ? "" : `<button type="button" class="btn btn-petit" data-dep-courant="${h(nom)}">${t("Make this site the project's deployment")}</button>`}
  </section>`;
}
// M295b: the fields of a deployment, on the Deployment tab (pre "dep")
function champsDeploiement(pre, f, moments, distant) {
  const dis = distant ? " disabled" : "";
  return `<div class="reglage"><span class="nom-reglage" id="${pre}-srv-titre">${t("Server")}</span><div class="dep-champ">
      <div class="ligne m0 mis-res-puces" id="${pre}-serveurs-puces" role="group" aria-labelledby="${pre}-srv-titre">${pucesDeploiement("serveurs", pre)}</div>
      ${distant ? "" : `<label for="${pre}-srv-q" class="petit">${t("Find a server")}</label>
      <input type="text" id="${pre}-srv-q" autocomplete="off" spellcheck="false" role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="${pre}-srv-liste">
      <ul id="${pre}-srv-liste" class="liste-mentions mis-res-liste" role="listbox" aria-label="${h(t("Find a server"))}" hidden></ul>`}</div></div>
    <div class="reglage"><label for="${pre}-url" class="nom-reglage">${t("Address")}</label><div>
      <input type="text" inputmode="url" id="${pre}-url" value="${h(f.url)}" placeholder="https://app.example.com" autocomplete="off" spellcheck="false" aria-describedby="${pre}-url-aide"${dis}>
      <p class="muet petit" id="${pre}-url-aide">${t("Where the project will answer. Leave it empty if it has no address yet.")}</p></div></div>
    <div class="reglage"><span class="nom-reglage" id="${pre}-api-titre">${t("API")}</span><div class="dep-champ">
      <div class="ligne m0 mis-res-puces" id="${pre}-apis-puces" role="group" aria-labelledby="${pre}-api-titre">${pucesDeploiement("apis", pre)}</div>
      ${distant ? "" : choixAPI(pre + "-api-q", "Find an API")}</div></div>
    <div class="reglage"><label for="${pre}-plan" class="nom-reglage">${t("Plan for the servers")}</label><div>
      <textarea id="${pre}-plan" rows="5" maxlength="4000" aria-describedby="${pre}-plan-aide"${dis}>${h(f.plan)}</textarea>${distant ? "" : barreAmeliorer(pre + "-plan", "serveurs")}
      <p class="muet petit" id="${pre}-plan-aide">${t("Say in your own words what to set up, for example: nginx on a port, an uptime script, a certificate, the domain.")} ${t("A real site (real users or data, a public launch)? Say so here: Claude is then told to wait for your agreement before putting it online for the first time (in every mode but Ignore permissions).")}</p></div></div>
    <div class="reglage" role="radiogroup" aria-labelledby="${pre}-moment-titre"><span class="nom-reglage" id="${pre}-moment-titre">${t("When to deploy")}</span>
      <div>${moments.map(([v, l]) => `<label class="radio"><input type="radio" name="${pre}-moment" value="${v}"${f.moment === v ? " checked" : ""}${dis}> ${t(l)}</label>`).join("")}</div></div>`;
}
// The Delivery tab (3.3.7): each final report kept at its delivery, read and arranged; why the project was reopened and
// what was done since the previous delivery. Nothing asks Claude: the report, the plan and git (livraisons.go).
const dateLivraison = (iso, longue) => { const d = new Date(iso); return isNaN(d) ? "" : d.toLocaleString(document.documentElement.lang || "en", longue ? { weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }); };
const travailLivraison = (s) => { const m = Math.round((s || 0) / 60); return !s ? "—" : m >= 60 ? t("{0} h {1}", [Math.floor(m / 60), String(m % 60).padStart(2, "0")]) : t("{0} min", [m]); }; // a tile: "6 h 20"
const nbJalons = (n) => n === 1 ? t("1 milestone") : t("{0} milestones", [n]);
const nbCommits = (n) => n === 1 ? t("1 commit") : t("{0} commits", [n]);
const nbFichiers = (n) => n === 1 ? t("1 file") : t("{0} files", [n]);
const citations = (l) => l && l.length ? ` (${l.slice(0, 3).map((x) => `<q>${h(x.length > 80 ? x.slice(0, 80) + "…" : x)}</q>`).join(", ")}${l.length > 3 ? ", …" : ""})` : "";
const jalonCourt = (j) => { const s = String(j || "").replace(/\*\*/g, "").trim(); return s.length > 48 ? s.slice(0, 47) + "…" : s; };
// why it was reopened: the requests taken, the lines added to the request, the milestones, the answers of For you
function raisonLivraison(r) {
  if (!r) return "";
  const p = [], d = r.demandes || [], a = r.ajouts || [];
  if (d.length) p.push(h(d.length === 1 ? t("1 new request") : t("{0} new requests", [d.length])) + citations(d));
  if (a.length) p.push(h(a.length === 1 ? t("1 line added to the request") : t("{0} lines added to the request", [a.length])) + citations(a));
  if (r.modifiee) p.push(h(t("the request edited")));
  if (r.plan) p.push(h(r.plan === 1 ? t("1 milestone added to the plan") : t("{0} milestones added to the plan", [r.plan])));
  if (r.reponses) p.push(h(r.reponses === 1 ? t("1 answer in For you") : t("{0} answers in For you", [r.reponses])));
  return p.join(", ");
}
function depuisLivraison(dp) {
  if (!dp) return "";
  const p = [], j = dp.jalons || [];
  if (j.length) p.push(h(nbJalons(j.length)) + ` (${j.slice(0, 4).map((x) => h(jalonCourt(x))).join(", ")}${j.length > 4 ? ", …" : ""})`);
  if (dp.nb_commits) p.push(h(nbCommits(dp.nb_commits)));
  if (dp.nb_fichiers) p.push(h(nbFichiers(dp.nb_fichiers)));
  return p.join(", ");
}
const chiffresLivraison = (x) => [nbJalons(x.jalons || 0), x.tests ? t("{0} tests", [x.tests]) : "", x.commits ? nbCommits(x.commits) : ""].filter(Boolean).join(", ");
// a report's text: its code blocks with a Copy button, the rest as notes; what is new since the previous delivery in green
function rapportHtml(texte, nouveaux, n) {
  const neufs = nouveaux && nouveaux.length ? { l: new Set(nouveaux.map((x) => x.trim())), n } : null;
  let html = "", bloc = null, hors = [];
  const vider = () => { if (hors.length) html += notesHtml(hors.join("\n"), neufs); hors = []; };
  const code = (c) => `<div class="bloc-commande"><pre><code>${h(c)}</code></pre><button type="button" class="btn btn-petit" data-copier-code>${t("Copy")}</button></div>`;
  for (const l of String(texte || "").split("\n")) {
    if (/^\s*```/.test(l)) { if (bloc === null) { vider(); bloc = []; } else { html += code(bloc.join("\n")); bloc = null; } continue; }
    (bloc === null ? hors : bloc).push(l);
  }
  if (bloc !== null) html += code(bloc.join("\n"));
  vider();
  return html;
}
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-copier-code]"), c = b && b.parentElement.querySelector("pre");
  if (c) navigator.clipboard.writeText(c.textContent).then(() => toast(t("Copied."), "ok"));
});
const elementsListe = (s) => String(s || "").split("\n").filter((l) => /^\s*(?:[-*]|\d+[.)]) /.test(l)).length;
pages.livraison = async () => {
  const projet = (etat.vue && etat.vue.projet && etat.vue.projet.nom) || etat.projet;
  if (!projet) return `<div class="vide">${t("Choose a project")}</div>`;
  const vue = etat.livraisonVue && etat.livraisonVue.projet === projet ? etat.livraisonVue.n : 0;
  const chemin = "projets/" + encodeURIComponent(projet) + "/livraisons" + (vue ? "?n=" + vue : "");
  const d = suivreDonnees(chemin, await api(chemin));
  etat.livraisonDonnees = d;
  const l = d.livraisons || [], x = d.detail;
  if (!x) return `<div class="bloc"><h2>${t("Delivery")}</h2><div class="vide">${t("No delivery yet. When the pilot has finished the request, its final report shows here: what was built, how to launch and test it, and each later delivery.")}</div></div>`;
  const s = x.sections || {}, distant = !!(etat.vue || {}).distant;
  const section = (titre, texte, copier) => texte ? `<section class="livraison-section"><div class="ligne"><h3 class="m0">${h(titre)}</h3>${copier && !/```/.test(texte) ? `<span class="espace"></span><button type="button" class="btn btn-petit" data-copier-section="lancer">${t("Copy")}</button>` : ""}</div>${rapportHtml(texte, null)}</section>` : "";
  const repliee = (titre, texte) => { if (!texte) return ""; const n = elementsListe(texte); return `<details class="livraison-repliee"><summary>${h(titre)}${n ? " · " + n : ""}</summary>${rapportHtml(texte, null)}</details>`; };
  const enLigne = d.en_ligne, url = enLigne && (/^https?:\/\//.test(enLigne.url) ? enLigne.url : "https://" + enLigne.url);
  const hote = url ? url.replace(/^https?:\/\//, "").replace(/\/$/, "") : "";
  const tuiles = [[String(x.jalons || 0), x.jalons === 1 ? t("milestone") : t("milestones")], [x.tests || "—", t("tests")], [x.commits ? String(x.commits) : "—", t("commits")], [travailLivraison(x.travail), t("of work")]];
  const gauche = `<div class="bloc livraison">
    <div class="ligne livraison-tete"><h2 class="m0">${h(t("Delivery {0}", [x.n]))}</h2><span class="badge ok">${t("delivered")}</span>${x.n > 1 ? `<span class="badge badge-relivraison">${t("redelivery")}</span>` : ""}
      <span class="espace"></span><span class="muet petit">${h(dateLivraison(x.le, true))}${x.commit ? " · " + h(t("commit {0}", [x.commit.slice(0, 7)])) : ""}</span></div>
    <div class="chiffres">${tuiles.map(([v, lib]) => `<div class="chiffre"><b>${h(v)}</b><span>${h(lib)}</span></div>`).join("")}</div>
    <div class="ligne livraison-actions">${url ? `<a href="#" class="btn btn-primaire" data-lien="${h(url)}">${ic("globe")} ${t("See online")}</a>` : ""}${distant ? "" : `<button type="button" class="btn" data-ouvrir="projet">${t("Open the folder")}</button>`}<button type="button" class="btn" data-livraison-rapport>${t("Full report")}</button>
      ${url ? `<span class="muet petit">${h(enLigne.a_la_livraison ? t("{0}, deployed at this delivery", [hote]) : t("{0}, commit {1} online", [hote, String(enLigne.commit || "").slice(0, 7)]))}</span>` : ""}</div>
    ${section(t("In short"), s.bref)}${section(t("How to launch and test"), s.lancer, true)}
    ${s.construit ? `<section class="livraison-section"><h3 class="m0">${t("What was built")}</h3>${rapportHtml(s.construit, x.nouveaux, x.n)}</section>` : ""}
    <div class="livraison-replies">${repliee(t("Deviations from the request"), s.ecarts)}${repliee(t("Known limits"), s.limites)}${repliee(t("Decisions"), s.decisions)}${repliee(t("Ideas for later"), s.idees)}${(x.autres || []).map((a) => repliee(a.titre, a.texte)).join("")}</div>
  </div>`;
  const ec = d.en_cours, pct = ec && ec.total ? Math.round((100 * ec.faits) / ec.total) : null, idJalon = ec && ((ec.jalon || "").match(/^([A-Za-z]+\d+(?:[.\-_]?[A-Za-z0-9]+)?)/) || [])[1];
  const enCours = ec ? `<li class="frise-en-cours"><div class="ligne"><b>${t("Redelivery in progress")}</b><span class="espace"></span>${pct !== null ? `<span class="badge badge-relivraison">${h((idJalon ? idJalon + " · " : "") + pct + " %")}</span>` : ""}</div>
      <p class="muet petit m0">${ec.raison ? `${h(t("Reopened {0}:", [dateLivraison(ec.raison.le)]))} ${raisonLivraison(ec.raison)}. ` : ""}${h(t("The result will be delivery {0}.", [ec.n]))}${ec.actif ? "" : " " + h(t("The pilot is stopped: start it to go on."))}</p></li>` : "";
  const items = l.map((y) => {
    const affichee = y.n === x.n, pourquoi = affichee && raisonLivraison(x.raison), depuis = affichee && depuisLivraison(x.depuis);
    return `<li class="${affichee ? "affichee" : ""}"><div class="ligne"><a href="#" class="ok" data-livraison-n="${y.n}"><b>${h(t("Delivery {0}", [y.n]))}</b></a><span class="muet petit">${h(dateLivraison(y.le))}</span><span class="espace"></span>
      ${affichee ? `<span class="badge">${t("shown")}</span>` : `<button type="button" class="btn btn-petit" data-livraison-n="${y.n}">${t("See this report")}</button>`}</div>
      ${affichee ? `${pourquoi ? `<p class="petit m0"><b>${t("Why:")}</b> ${pourquoi}.</p>` : ""}${depuis ? `<p class="petit m0"><b>${h(t("Since delivery {0}:", [y.n - 1]))}</b> ${depuis}.</p>` : ""}${x.depuis && (x.depuis.nb_commits || (x.depuis.jalons || []).length) ? `<button type="button" class="btn btn-petit" data-livraison-changements>${t("See the changes")}</button>` : ""}`
        : `<p class="muet petit m0">${h(chiffresLivraison(y))}.</p>`}</li>`;
  }).join("");
  return `<div class="grille grille-2 livraison-page">${gauche}<div class="bloc"><h2>${t("The deliveries of this project")}</h2><ol class="frise-livraisons">${enCours}${items}</ol></div></div>`;
};
async function modaleLivraison(quoi) {
  const d = etat.livraisonDonnees, x = d && d.detail;
  if (!x) return;
  if (quoi === "rapport") return modaleSftp(t("Delivery {0}", [x.n]) + " · " + t("Full report"), `<div class="changelog notes-version">${rapportHtml(x.rapport, null)}</div>`, [{ id: "", texte: t("Close") }], { large: true, init: (el) => el.classList.add("changelog-modale") });
  const dp = x.depuis || {}, j = dp.jalons || [], c = dp.commits || [], f = dp.fichiers || [];
  const plus = (n, vus) => n > vus ? `<p class="muet petit m0">${h(t("and {0} more", [n - vus]))}</p>` : "";
  const corps = `<div class="changelog livraison-changements"><p class="muet m0">${h(t("What was done between delivery {0} and delivery {1}: the milestones, the commits and the files touched.", [x.n - 1, x.n]))}</p>
    ${j.length ? `<h4 class="m0">${h(t("Milestones"))} · ${j.length}</h4><ul>${j.map((y) => `<li>${h(y)}</li>`).join("")}</ul>` : ""}
    ${dp.nb_commits ? `<h4 class="m0">${h(t("Commits"))} · ${dp.nb_commits}</h4><ul class="liste-code">${c.map((y) => { const i = y.indexOf(" "); return `<li><code>${h(i > 0 ? y.slice(0, i) : y)}</code> ${h(i > 0 ? y.slice(i + 1) : "")}</li>`; }).join("")}</ul>${plus(dp.nb_commits, c.length)}` : ""}
    ${dp.nb_fichiers ? `<h4 class="m0">${h(t("Files touched"))} · ${dp.nb_fichiers}</h4><ul class="liste-code">${f.map((y) => `<li><code>${h(y)}</code></li>`).join("")}</ul>${plus(dp.nb_fichiers, f.length)}` : ""}</div>`;
  return modaleSftp(t("Changes since delivery {0}", [x.n - 1]), corps, [{ id: "", texte: t("Close") }], { large: true, init: (el) => el.classList.add("changelog-modale") });
}
document.addEventListener("click", (ev) => {
  if (etat.page !== "livraison") return;
  const b = ev.target.closest("[data-livraison-n], [data-livraison-rapport], [data-livraison-changements], [data-copier-section]");
  if (!b) return;
  ev.preventDefault();
  if (b.dataset.livraisonN) { etat.livraisonVue = { projet: (etat.vue && etat.vue.projet && etat.vue.projet.nom) || etat.projet, n: Number(b.dataset.livraisonN) }; return rendrePage(); }
  if (b.hasAttribute("data-livraison-rapport")) return modaleLivraison("rapport");
  if (b.hasAttribute("data-livraison-changements")) return modaleLivraison("changements");
  const s = ((etat.livraisonDonnees || {}).detail || {}).sections || {};
  navigator.clipboard.writeText(s.lancer || "").then(() => toast(t("Copied."), "ok"));
});

pages.deploiement = async () => {
  const projet = (etat.vue && etat.vue.projet && etat.vue.projet.nom) || etat.projet;
  if (!projet) return `<div class="vide">${t("Choose a project")}</div>`;
  const distant = !!(etat.vue || {}).distant, chemin = "projets/" + encodeURIComponent(projet);
  const [d, sv, c, rp] = await Promise.all([api(chemin + "/deploiement"), api("serveurs").catch(() => ({})), api("coffre").catch(() => ({})), api(chemin + "/reglages").catch(() => ({})), lireCategories()]);
  suivreDonnees(chemin + "/deploiement", d);
  const e = d.deploiement || {}, nom = (l, id) => ((l || []).find((x) => x.id === id) || {}).nom || id;
  if ((d.anciens || []).length) marquerInfosVues(projet); // its note is on this page
  if (dep.projet !== projet || !dep.f || !dep.f.modifie) dep.f = { url: e.url || "", plan: e.plan || "", moment: e.moment || "", modifie: false, // the saved one, unless this project's form is being typed
    serveurs: (e.serveurs || []).map((id) => ({ type: "serveur", ref: id, nom: nom(sv.serveurs, id) })), apis: (e.apis || []).map((id) => ({ type: "api", ref: id, nom: nom(c.entrees, id) })) };
  dep.projet = projet; dep.dispo = sv.serveurs || [];
  const f = dep.f, dis = distant ? " disabled" : "", perm = (rp.reglages || []).find((r) => r.cle === "permission");
  const moments = MOMENTS_DEPLOIEMENT.filter(([v]) => v || !e.moment); // "Only when I ask": an older project that already has it
  const sites = d.sites || {}, autres = Object.keys(sites).filter((n) => n !== d.courant).sort(), nomSrv = (id) => nom(sv.serveurs, id);
  return `<div class="deploiement"><div class="dep-colonnes"><div class="colonne">
    ${blocJalonsDeploiement(d.jalons, false)}
    <div class="bloc"><h2>${t("Online")}</h2>
    ${sites[d.courant] ? `<div id="dep-etat">${ficheSite(d, d.courant, nomSrv, distant)}${blocCleDeploiement(sites, distant)}</div>` : `<p class="intro petit m0">${t("This project is not online yet. Choose a server and say how to put it online: Athanor prepares the server, then deploys at the moment you choose.")}</p>`}</div></div>
  <form id="dep-form" class="bloc"><h2>${t("Deployment settings")}</h2>
    ${distant ? `<p class="muet petit">${t("The deployment is changed from the computer.")}</p>` : ""}
    ${champsDeploiement("dep", f, moments, distant)}
    ${e.notes_chef ? `<div class="reglage"><span class="nom-reglage">${t("The project lead's notes")}</span><div><p class="muet petit m0">${t("How the project is built and run, as the lead told the server manager.")}</p><div class="petit dep-notes">${mdChat(e.notes_chef)}</div></div></div>` : ""}
    ${perm ? `<div class="reglage"><span class="nom-reglage">${t("Permissions")}</span><p class="m0">${badgePermission(perm.valeur)} <a class="petit" href="#projet@rp">${t("This project's settings")}</a></p><p class="muet petit m0">${t("The project's permission, chosen in Manage: its pilot and this deployment follow it.")}</p></div>` : ""}
    ${distant ? "" : `<div class="ligne mt-3" id="dep-actions">${actionsDeploiement()}</div>`}
  </form></div>
  ${autres.length ? `<div class="bloc" id="dep-autres"><h2>${t("Other sites of this project")}</h2>
    <p class="intro petit">${t("This project was set up with several sites. This tab changes the one above; any other one can take its place.")}</p>
    <div class="env-cartes">${autres.map((n) => ficheSite(d, n, nomSrv, distant)).join("")}</div></div>` : ""}</div>`;
};
function majDeploiement(cle, pre = "dep") { // after a change: the chips of that list, and Save (the tab)
  if (cle) $(`#${pre}-${cle}-puces`).innerHTML = pucesDeploiement(cle, pre);
  if (pre !== "dep") return;
  dep.f.modifie = true;
  const z = $("#dep-actions"); if (z) garderFocus(z, () => { z.innerHTML = actionsDeploiement(); });
}
function choisirDeploiement(m, champ) {
  const cle = m.type === "api" ? "apis" : "serveurs", pre = champ.id.split("-")[0];
  formDep(pre)[cle].push({ type: m.type, ref: m.ref, nom: m.nom }); champ.value = "";
  fermerListeMentions(champ.id); majDeploiement(cle, pre);
}
const champDeploiement = (x) => /^dep-(srv|api)-q$/.test(x.id);
document.addEventListener("focusin", (ev) => { if (champDeploiement(ev.target)) chercherMentions(ev.target).then(() => { if (document.activeElement !== ev.target) fermerListeMentions(ev.target.id); }); }); // the whole list at once (few servers and API); an answer that comes after the field was left opens nothing
document.addEventListener("focusout", (ev) => { if (champDeploiement(ev.target)) fermerListeMentions(ev.target.id); });
document.addEventListener("change", (ev) => { if (ev.target.id === "dep-api-q-cat") $("#" + ev.target.id.slice(0, -4)).focus(); }); // the filtered list opens under its field
document.addEventListener("input", (ev) => {
  const [, pre, cle] = /^(dep)-(url|plan|moment)$/.exec(ev.target.name || ev.target.id) || [];
  if (cle && formDep(pre)) { formDep(pre)[cle] = ev.target.value; majDeploiement("", pre); }
});
document.addEventListener("click", (ev) => {
  const x = ev.target.closest("[data-dep-retirer]"), sg = ev.target.closest("[data-dep-sugg]");
  if (sg) { const pre = sg.closest("[id$=-puces]").id.split("-")[0], sv = dep.dispo.find((y) => y.id === sg.dataset.depSugg); formDep(pre).serveurs.push({ type: "serveur", ref: sv.id, nom: sv.nom }); majDeploiement("serveurs", pre); ($(`#${pre}-serveurs-puces [data-dep-sugg]`) || $(`#${pre}-srv-q`)).focus(); }
  else if (x) { const [cle, i] = x.dataset.depRetirer.split(":"), pre = x.closest("[id$=-puces]").id.split("-")[0]; formDep(pre)[cle].splice(+i, 1); majDeploiement(cle, pre); $(`#${pre}-${cle === "apis" ? "api" : "srv"}-q`).focus(); }
  else if (ev.target.closest("[data-dep-annuler]")) { dep.f = null; rendrePage(); }
});
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-dep-preparer], [data-dep-courant]"); if (!b) return;
  const url = "projets/" + encodeURIComponent(dep.projet);
  if (b.dataset.depCourant) {
    const q = t("Make {0} this project's deployment? This tab then shows and changes that site; the others stay as they are.", [b.closest("[data-env]").dataset.titre]);
    if (!(await confirmer(q + (dep.f && dep.f.modifie ? " " + t("Your unsaved changes are dropped.") : ""), { ok: t("Make it the deployment") }))) return;
    if (!(await action(api(url + "/deploiement", "POST", { courant: b.dataset.depCourant })))) return;
    dep.f = null; toast(t("This site is now the project's deployment."), "ok");
  } else {
    b.disabled = true;
    const r = await lancerSansBarriere(url + "/preparer-deploiement", {}).finally(() => { b.disabled = false; });
    if (!r) return;
    toast(t("The first deployment is being prepared."), "ok");
  }
  rendrePage();
});
document.addEventListener("submit", async (ev) => {
  if (ev.target.id !== "dep-form") return;
  ev.preventDefault();
  const f = dep.f; if (!f || !f.modifie) return;
  const r = await action(api("projets/" + encodeURIComponent(dep.projet) + "/deploiement", "POST", { serveurs: f.serveurs.map((m) => m.ref), url: f.url.trim(), plan: f.plan, moment: f.moment, apis: f.apis.map((m) => m.ref) }));
  if (r) { dep.f = null; toast(t("Deployment saved."), "ok"); await rafraichir(); rendrePage(); } // the servers' plan and Overview read the new moment at once
});

// --- log
pages.journal = async () => {
  const f = etat.filtres;
  const casee = (k, lib) => `<label><input type="checkbox" data-filtre="${k}" ${f[k] ? "checked" : ""}> ${lib}</label>`;
  return `<div class="journal-tools">
    ${casee("pilote", t("Pilot"))} ${casee("texte", t("Claude speaks"))} ${casee("outil", t("Tools"))} ${casee("resultat", t("Results"))} ${casee("sous_agent", t("Sub-agents"))}
    <span class="espace"></span>
    <input type="text" id="jr-recherche" placeholder="${h(t("filter…"))}" value="${h(etat.recherche)}">
    <label><input type="checkbox" data-filtre="brut" ${f.brut ? "checked" : ""}> ${t("Raw (JSON)")}</label>
    <span class="muet petit" id="jr-fichier"></span>
    ${boutonDefil("journal")}
  </div>
  <div class="journal" id="journal"></div>`;
};

// M313a2 (R1): the pilot writes its log in English (pilot.log); the lines of an ordinary run are said in the page's
// language: each key is the pilot's own format, {n} standing for what it fills in (the most precise key first)
const LIGNES_PILOTE = ["=== Athanor starting ===", "Helpers: Go ({0}).", "Skills & MCP: skills: {0} · plugins: {1} · MCP: {2}", "Commits by {0}.",
  "Cycle {0}: Claude is working with {1}, framing (time box {2} min) (log: {3})", "Cycle {0}: Claude is working with {1}, framing (log: {2})",
  "Cycle {0}: Claude is working with {1} (log: {2})", "Cycle {0}: Claude is working (log: {1})",
  "Ponytail {0} on: Claude builds each milestone with the smallest complete change (never less than the request and the plan). Settings: PONYTAIL.",
  "Framing done in {0} min: {1} milestones in the plan.", "Framing time box reached: the plan as it stands goes ahead ({0} milestones).",
  "Cycle {0} succeeded: {1}", "(cycle closed by the pilot after the milestone: the next one starts with a fresh context)",
  "Cycle {0} finished without a new commit ({1}/{2}).",
  "DONE: the deliverable and FINAL_REPORT.md are in the project folder. To go on: add a request or a note, then start again.",
  "Pilot stopped.", "Stop requested (STOP file).", "The pilot stays on standby. To stop it: stop",
  "REQUEST.md has changed: Claude will take it into account on the next cycle.", "Request done: moving on to {0} (queue: {1} remaining).",
  "You answered {0} task(s): Claude checks them first.", "Waiting for you: {0} task(s) on the For you page. The pilot resumes as soon as you answer one.",
  "Resuming: an answer arrived (or the request changed).", "Quota reached: pausing until about {0}, then resuming automatically.",
  "Quota threshold reached: {0}. Pausing until about {1}, then resuming automatically.", "Quota threshold: resuming.",
  "Quota of {0} reached: switching to {1} until about {2}.", "Main model quota reopened: back to {0}.",
  "Smart quota: quota checked on {0}.", "Smart quota: could not check {0}; the pilot goes on with what it knows.",
  "Smart quota: less than {0} % left on its keys, the cycles run with {1} until there is more.", "Smart quota: quota back, the cycles run with the main model again.",
  "Cycle {0}: context full ({1}k tokens). A fresh session takes over the milestone now, from the relay notes.",
  "Error on cycle {0} (code {1}, {2} in a row). Retrying in {3} min.",
  "Cycle {0} stopped by the watchdog ({1}). The work already done stays in the folder; resuming in {2} min.",
  "Warning: milestone ticked without a visible successful full check; Claude will recheck first on the next cycle.",
  "No request: write it in the application (or in .athanor/REQUEST.md), Claude will start on its own.",
  "Uncommitted changes of the lead committed before the cycle.", "End of cycle: {0} turns, {1} min, {2} $ — {3}"];
let motifsPilote;
function lignePilote(l) {
  const [, tete, corps] = /^((?:\[[^\]]+\] )*)(.*)$/s.exec(String(l ?? "")); // "[date] " and a worker's "[M4] " are kept
  motifsPilote ||= LIGNES_PILOTE.map((k) => [k, new RegExp("^" + k.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/\\\{\d\\\}/g, "(.*?)") + "$", "s")]);
  // the cycle's log file path is for support: shown in "Raw" only (any language: the parenthesis that ends with .jsonl)
  const sansChemin = (x) => (etat.filtres.brut ? x : x.replace(/ \([^()]*\.jsonl\)$/, ""));
  for (const [k, re] of motifsPilote) { const a = re.exec(corps); if (a) return sansChemin(tete + t(k, a.slice(1).map((x) => dictionnaireCourant[x] ?? x))); }
  return t(l);
}
console.assert(lignePilote("[2026-11-19 10:58:58] Cycle 1: Claude is working with m, framing (time box 30 min) (log: .athanor/logs/c.jsonl)") !== undefined && motifsPilote[4][1].exec("Cycle 1: Claude is working with m, framing (time box 30 min) (log: c.jsonl)")?.[3] === "30", "lignePilote");

function rendreJournal() {
  const el = $("#journal"); if (!el) return;
  const f = etat.filtres, q = etat.recherche.toLowerCase();
  const items = etat.evenements.filter((e) => {
    if (q && !(e.titre + " " + e.detail).toLowerCase().includes(q)) return false;
    if (f.brut) return true;
    const ok = { pilote: f.pilote, texte: f.texte, outil: f.outil, resultat: f.resultat, erreur: true, sous_agent: f.sous_agent, fin: true, quota: true, system: true }[e.genre];
    return ok && (!e.sous_agent || f.sous_agent);
  });
  const haut = el.scrollTop;
  etat.rendJournal = true; setTimeout(() => { etat.rendJournal = false; }, 0);
  el.innerHTML = items.slice(-1500).map((e) => f.brut
    ? `<div class="ev g-${h(e.genre)}"><span class="h">${h(e.heure)}</span><span class="m"></span><span class="t">${h(e.brut)}</span></div>`
    : `<div class="ev g-${h(e.genre)} ${e.sous_agent ? "sous" : ""} ${e.detail ? "cliquable" : ""}" data-n="${e.n}"><span class="h">${h(e.heure)}</span><span class="m"></span><span class="t">${e.sous_agent ? (ic("sous") + " ") : ""}${h(lignePilote(e.titre))}</span></div>${etat.ouverts.has(e.n) && e.detail ? `<div class="ev-detail">${h(e.detail)}</div>` : ""}`
  ).join("") || `<div class="vide">${t(etat.evenements.length ? "Nothing matches." : "No log yet: it fills in once the pilot runs.")}</div>`;
  el.classList.toggle("journal-vide", !items.length);
  if (etat.defilAuto.journal) el.scrollTop = el.scrollHeight;
  else el.scrollTop = Math.min(haut, el.scrollHeight);
  if (!el.dataset.suivi) {
    // scrolling up pauses the auto-scroll, back at the end resumes it (the switch shows it)
    el.dataset.suivi = "1";
    el.addEventListener("scroll", () => {
      if (etat.rendJournal) return;
      const auBout = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
      if (auBout !== etat.defilAuto.journal) { etat.defilAuto.journal = auBout; ecrireDefilAuto(); majBoutonDefil("journal"); }
    }, { passive: true });
  }
}
function majBoutonDefil(quoi) { const b = document.querySelector(`[data-defil="${quoi}"]`); if (b) b.outerHTML = boutonDefil(quoi); }

// the log is read for its page only: a project's first read can weigh megabytes (the server reads on with /api/etat).
// One read at a time (two would add the same events twice); an answer for a project left meanwhile is dropped.
let lectureJournal = null;
function lireJournal() { return lectureJournal ||= lireJournalUneFois().finally(() => { lectureJournal = null; }); }
async function lireJournalUneFois() {
  const projet = etat.projet, apres = etat.dernierJournal;
  const r = await api("journal?apres=" + apres).catch(() => null);
  if (!r || projet !== etat.projet || apres !== etat.dernierJournal) return;
  if (r.evenements.length) {
    etat.evenements.push(...r.evenements);
    etat.dernierJournal = r.evenements[r.evenements.length - 1].n;
    if (etat.evenements.length > 6000) etat.evenements.splice(0, etat.evenements.length - 5000);
    if (etat.page === "journal") rendreJournal();
  }
  const fj = $("#jr-fichier"); if (fj) fj.textContent = r.fichier || "";
}

// --- setup & health
// the checks' list alone: refreshed in place while a check or a repair runs (majSante), so the fields
// below keep what is typed in them and the output keeps its scroll
function listeSante(verifs) {
  const ico = (v) => v.statut === "ok" ? ["ok", "ok"] : v.statut === "en_cours" ? ["attente", "en_cours"] : v.statut === "echec" ? (v.facultatif ? ["alerte", "facultatif"] : ["croix", "echec"]) : ["cercle", ""];
  return verifs.map((v) => { const [i, c] = ico(v); return `
    <div class="verif v-${h(v.statut)} ${v.facultatif ? "v-facultatif" : ""} ${etat.verifChoisie === v.id ? "choisi" : ""}" data-id="${h(v.id)}" data-tache="${h(v.tache_id)}">
      <div class="v-ico ${c}">${ic(i)}</div>
      <div><div class="titre" data-voir="${h(v.tache_id)}" title="${h(t(v.explication))}">${h(t(v.titre))}</div><div class="resume">${h(v.en_reparation ? t("repair in progress…") : v.resume || t(v.explication))}</div></div>
      <div class="ligne">
        ${v.statut === "echec" && !v.en_reparation ? `${v.reparation_auto ? `<button class="btn btn-petit" data-reparer title="${h(t(v.reparation_info))}">${t("Repair")}</button>` : ""}<button class="btn btn-petit" data-claude>${t("Ask Claude")}</button>` : ""}
        <button class="btn btn-petit" data-verifier ${v.statut === "en_cours" ? "disabled" : ""}>${t("Check")}</button>
      </div></div>`; }).join("");
}
async function majSante() {
  const verifs = await api("sante").catch(() => null);
  const el = $(".bloc-liste");
  if (verifs && el && etat.page === "sante") { const html = listeSante(verifs); if (html !== etat.santeListe) { etat.santeListe = html; el.innerHTML = html; } }
  await rendreSortie();
}

// the tools of tools/ no project used for 30 days (outils_usage.go): offered, removed only on a click
async function majOutilsInutilises() {
  const r = await api("sante/outils-inutilises").catch(() => null);
  const el = $("#st-outils"); if (!el || !r) return;
  const l = r.outils || [];
  el.hidden = false;
  el.innerHTML = `<div class="ligne"><h2 class="m0">${t("Shared tools")}</h2><span class="espace"></span><button class="btn btn-petit" data-ouvrir="tools">${t("Open the folder")}</button></div>
    <p class="muet petit mt-1"><code>${h(r.dossier || "")}</code></p>
    ${l.length ? `<h3 class="mt-2">${t("Unused tools")}</h3><p class="intro petit">${t("Shared by your projects in tools/: no project used these for 30 days. Removing one frees its space; it is downloaded again the day a project needs it.")}</p>
    <div class="tableau mt-1"><table class="tab"><thead><tr><th>${t("Name")}</th><th>${t("Size")}</th><th>${t("Not used since")}</th><th></th></tr></thead><tbody>
    ${l.map((o) => `<tr><td><b>${h(o.nom)}</b></td><td>${h(goOctets(o.taille))}</td><td>${h(new Date(o.depuis * 1000).toLocaleDateString())}</td><td class="droite"><button class="btn btn-petit" data-supprimer-outil="${h(o.nom)}">${t("Remove")}</button></td></tr>`).join("")}
    </tbody></table></div>` : `<p class="muet petit">${t("No tool of 1 GB or more has gone unused for 30 days.")}</p>`}`;
}

pages.sante = async () => {
  const verifs = await api("sante");
  setTimeout(majOutilsInutilises, 0); // once the page is drawn: its list may take a while (sizes of tens of gigabytes)
  etat.santeListe = listeSante(verifs); etat.sortieSig = "";
  const v = etat.vue || {}, modes = modesSysteme(v);
  const actuel = modes.find((m) => m.actuel) || modes[0];
  const choisi = modes.find((m) => m.id === etat.ongletSante) || actuel;
  const tete = `<div class="onglets">${modes.map((m) => `<button class="${m === choisi ? "actif" : ""}" data-onglet-sante="${m.id}">${t(m.nom)}${m.actuel ? ` <span class="badge">${t("current")}</span>` : ""}</button>`).join("")}</div>`;
  const installer = v.windows ? `<button class="btn" data-installer-mode="${choisi.id}">${t("Install everything")}</button>` : `<button class="btn" data-installer>${t("Install everything")}</button>`;
  if (!choisi.actuel) return tete + `<div class="bloc"><h2>${t(choisi.nom)}</h2><p class="intro">${t(choisi.texte)}</p>
    <div class="ligne"><button class="btn btn-primaire" data-mode-systeme="${choisi.id}">${t("Use this mode")}</button>${installer}</div>
    <p class="muet petit mt-2">${t("“Install everything” also switches to this mode. The checks below the tabs are those of the mode in use ({0}).", [t(actuel.nom)])}</p></div>`;
  return tete + `<p class="intro">${t(choisi.texte)}</p><div class="ligne">
    <button class="btn btn-primaire" id="st-tout">${t("Check everything")}</button>
    ${installer}
    ${v.windows && v.natif ? "" : `<button class="btn" id="st-barriere" title="${h(t("A short Claude session tries to leave the project, read your files, launch cmd.exe: everything must be blocked."))}">${t("Test the sandbox (2 min)")}</button>`}
    <button class="btn" id="st-coffre" title="${h(t(v.windows && v.natif ? "Native Windows mode, no sandbox: the granted test value must be seen, the code key can be opened by DPAPI, the infra value must stay unreadable." : "A short Claude session tries to read three test values of the vault: only the one granted to its project may reach it."))}">${t("Test the vault (2 min)")}</button>
    <button class="btn" id="st-mcp-hub" title="${h(t("A short Claude session uses the hub's tools like a pilot: it asks for a test key, Athanor accepts it as you would, and the session must read it without restarting."))}">${t("Test the hub's MCP (2 min)")}</button>
    <button class="btn" id="st-agent-serveurs" title="${h(t("On Athanor's test container (Docker), a real Claude session gets a Servers task: it reads the sheet, its forbidden attempts must be refused, its plan is accepted for you, the change is made and the RUNBOOK completed."))}">${t("Test the Servers agent (5 min)")}</button>
    <button class="btn" id="st-recompiler" title="${h(t("After a repair of its Go code (app/): shows the change, checks it, rebuilds, runs the autotest, and only then replaces the executable, keeping the previous one."))}">${t("Rebuild Athanor")}</button>
  </div>
  ${v.windows && v.natif ? `<p class="petit attention mt-1" id="st-exception-natif">${t("Native Windows mode: no sandbox keeps Claude away from Athanor's data (settings, vault, modules). The chained audit journal shows any change (Verify), and approvals ask for your password.")}</p>` : ""}
  <div class="bloc bloc-liste">${listeSante(verifs)}</div>
  <div class="bloc" id="st-outils" hidden></div>
  <div class="bloc"><h2>${t("Ask Claude")}</h2>
    <p class="intro petit">${t("A Claude session in the tool folder, outside the sandbox and without sudo: it installs, fixes, then summarizes. Whatever needs sudo or Windows is written to logs\\TODO_FOR_YOU.md.")}</p>
    <div class="ligne"><input type="text" id="st-libre" class="croit" placeholder="${h(t("e.g. install Godot 4 · why does the pilot stop?"))}"><button class="btn" id="st-libre-btn">${t("Send")}</button></div>
    <div class="ligne mt-1"><input type="text" id="st-complement" class="croit" placeholder="${h(t("Detail attached to repairs (optional): what you already tried, since when…"))}"></div>
  </div>
  <div id="st-sortie"></div>`;
};

async function rendreSortie() {
  const el = $("#st-sortie"); if (!el || !etat.tacheChoisie) return;
  const choisie = etat.tacheChoisie;
  const r = await api("tache/" + choisie).catch(() => null); if (!r || choisie !== etat.tacheChoisie) return;
  const tk = r.tache;
  const st = { en_cours: [t("running"), "quota"], ok: [t("finished"), "ok"], echec: [t("failed, code {0}", [tk.code]), "echec"], jamais: ["", ""] }[tk.statut] || ["", ""];
  const duree = $("#st-duree", el);
  // the output is rebuilt only when it changed, and never under a selection (copying a line): a long answer
  // rebuilt every 1.5 s froze the page; it follows the end only when it was already at the end
  const sig = choisie + "|" + tk.statut + "|" + r.evenements.length + "|" + ((r.evenements.at(-1) || {}).titre || "");
  if (sig === etat.sortieSig && duree) { duree.textContent = `${st[0]} · ${tk.duree_s} s`; return; }
  const ancienne = $(".sortie", el);
  if (ancienne && String(window.getSelection() || "") && ancienne.contains(window.getSelection().anchorNode)) return;
  const enBas = !ancienne || ancienne.scrollHeight - ancienne.scrollTop - ancienne.clientHeight < 40, haut = ancienne ? ancienne.scrollTop : 0;
  etat.sortieSig = sig;
  el.innerHTML = `<div class="bloc"><div class="ligne"><h2 class="m0">${h(t(tk.nom))}</h2><span class="${st[1]}" id="st-duree">${st[0]} · ${tk.duree_s} s</span><span class="espace"></span><button class="btn btn-petit" id="st-copier">${t("Copy output")}</button></div>
    <div class="sortie">${r.evenements.map((e) => `<div class="ev g-${h(e.genre)} ${e.sous_agent ? "sous" : ""}"><span class="h"></span><span class="m"></span><span class="t">${h(lignePilote(e.titre))}</span></div>`).join("") || '<div class="ev"><span class="h"></span><span class="m"></span><span class="t muet">…</span></div>'}</div></div>`;
  const s = $(".sortie", el); s.scrollTop = enBas ? s.scrollHeight : haut;
  $("#st-copier").onclick = () => navigator.clipboard.writeText(tk.sortie.join("\n")).then(() => toast(t("Copied."), "ok"));
}

// --- settings (.env)
// --- settings: one page, two tabs. "Claude": the pilot's settings (the kit's .env), grouped, with plain
// names (the variable stays shown small, as in the documentation); "Options": the application's.
// The labels of the settings Athanor knows: [group, name]. Unknown ones go to "Advanced".
const REGLAGES = {
  CLAUDE_AUTH: ["connexion", "Connect with"], CLAUDE_CODE_OAUTH_TOKEN: ["connexion", "Connection token"],
  ANTHROPIC_API_KEY: ["connexion", "API key"], API_BUDGET_USD: ["connexion", "API budget"], API_SPENT_USD: ["connexion", "Already spent"],
  MODEL: ["modeles", "Model of the lead"], FALLBACK_MODEL: ["modeles", "Fallback model"],
  FRAMING_MODEL: ["modeles", "Model of the framing"], WORKER_MODEL: ["modeles", "Model of the parallel workers"],
  SUBAGENT_MODEL: ["modeles", "Model of the sub-agents"], CHEAP_MODEL: ["modeles", "Cheap model"], EFFORT: ["modeles", "Thinking effort"],
  CLOSE_AFTER_MILESTONE: ["marche", "One milestone per cycle"], RELAY_CONTEXT_K: ["marche", "Fresh session beyond"],
  MAX_HOURS: ["marche", "Work time limit"], CYCLE_MAX_MIN: ["marche", "Longest cycle"], IDLE_MAX_MIN: ["marche", "Silent cycle stopped after"],
  FRAMING_MAX_MIN: ["marche", "Longest framing"], RTK: ["marche", "Compressed command outputs"], PONYTAIL: ["marche", "Simplest code (Ponytail)"],
  KEEP_AWAKE: ["marche", "Keep the PC awake"],
  LANGUAGE: ["avance", "Language of Claude's documents"], TZ: ["avance", "Time zone of the logs"],
  QUOTA_WAIT_MIN: ["avance", "Wait when the quota's end is unknown"], ERROR_WAIT_MIN: ["avance", "Wait after an error"],
};
const GROUPES_REGLAGES = [["connexion", "Connection"], ["modeles", "Models"], ["marche", "How the pilot works"]];
// the "i" of a setting: what a lower or a higher value changes (the line under its name stays short)
const DETAILS_REGLAGES = {
  MODEL: ["Stronger (opus): better plans, decisions and fixes; each turn uses more quota.", "Lighter (sonnet): more cycles for the same quota, enough for simpler or well-planned projects."],
  FALLBACK_MODEL: ["Set: when the main model's quota runs out, the pilot carries on with this model until the quota reopens.", "Empty: the pilot pauses until the quota reopens."],
  FRAMING_MODEL: ["The framing writes the plan that every milestone follows: a strong model here pays off for the whole project, for the quota of a single cycle.", "Empty: the lead's model."],
  WORKER_MODEL: ["Each parallel worker carries out one well-written milestone sheet: execution work, where sonnet is usually enough.", "Stronger: fewer mistakes on hard milestones, but every worker uses more quota, and several run at once."],
  SUBAGENT_MODEL: ["Empty: the lead's model. auto: the lead picks one for each call (a light model to read, a strong one to review).", "A lighter model here saves a lot: a sub-agent starts from zero and rereads the project every time."],
  CHEAP_MODEL: ["Used by the executor sub-agent for mechanical work (long outputs, searches, edits repeated over many files): the cheapest model is enough.", "Empty: the same model as the other sub-agents, which uses more quota for the same work."],
  EFFORT: ["Higher (high, xhigh, max): Claude thinks longer before acting; better on hard problems, slower, and it uses more quota.", "Lower (low, medium): faster and cheaper, enough for simple or well-planned work. Empty: the model's normal effort."],
  CLOSE_AFTER_MILESTONE: ["On: the pilot closes the cycle a few minutes after a milestone's commit, and the next milestone starts with a fresh, light context (cheaper turns).", "Off: the session ends when Claude stops on its own, which costs more if it lingers."],
  RELAY_CONTEXT_K: ["Lower: a fresh session takes over more often; cheaper turns, but each new session rereads its notes.", "Higher: longer sessions that keep more in mind, but every turn costs more as the context grows. 0: never; Claude Code may then compact the context by itself and blur the thread.", "auto: Athanor picks it for each project from its own finished milestones (what three in four of them needed, plus a margin, between 110k and 300k), and shows it in the project's Usage."],
  MAX_HOURS: ["Only the time the pilot works counts: a pause, a quota wait, a stopped pilot or Athanor closed do not count. Past the limit, the pilot stops, whatever the project's state.", "Unlimited (0, the default): the pilot works until the project is delivered, which stops it by itself, or until you stop it.", "A limit only caps what a project can use (720 = 30 days of work). A project can have its own: Manage › Working mode."],
  CYCLE_MAX_MIN: ["Lower: a cycle that drags is cut sooner (the work done stays, the milestone resumes), but a long milestone (a big build, a game engine) may be cut before its end.", "Higher: more patience for long milestones; a stuck cycle wastes more time."],
  IDLE_MAX_MIN: ["A cycle with no activity for this long is stopped, then resumed.", "Lower: a frozen session is caught sooner, but a long silent command (a build, tests) may be cut. Higher: the opposite."],
  FRAMING_MAX_MIN: ["Lower: the plan is ready sooner, but less precise on a large project (code skimmed, vaguer milestone sheets, a quick review).", "Higher: a more precise plan. It is a ceiling, not a duration: a framing that ends sooner stops sooner. Past it, one short cycle (15 min at most) finishes the plan.", "Advice: 25 for a small project, 45 to 60 for a large code base or large attached files. A project can have its own: Manage › Working mode."],
  RTK: ["On: command outputs are compressed before Claude reads them; fewer tokens, the signal is kept.", "Off: full outputs, only to investigate a problem; it uses more quota."],
  PONYTAIL: ["On: each milestone is built with the smallest complete change, never less than the request; less code, fewer bugs, less quota.", "Off: Claude may add structure and options nobody asked for."],
  QUOTA_WAIT_MIN: ["Only when Claude does not say when the quota reopens: the pilot waits this long, then tries again.", "Lower: resumes sooner, but may try several times for nothing. Higher: fewer tries, maybe a longer idle time."],
  ERROR_WAIT_MIN: ["After an error or a stopped cycle, the pilot waits this long, then twice as long at each new error in a row, up to a ceiling.", "Lower: retries sooner. Higher: lets a passing outage (network, service) end before the next try."],
};
function detailReglage(cle) {
  const nom = (REGLAGES[cle] || [])[1];
  return choisir((DETAILS_REGLAGES[cle] || []).map((l) => "• " + t(l)).join("\n"), [{ id: "ok", texte: t("OK"), primaire: true }], { titre: nom ? t(nom) : cle });
}
// a work time limit (MAX_HOURS, in hours of work) for its button: 0 is unlimited
const libelleDuree = (n) => n === 0 ? t("Unlimited") : { 72: t("3 days"), 168: t("1 week"), 336: t("2 weeks"), 720: t("30 days") }[n] || t("{0} h", [n]);
const boutonDetail = (cle) => DETAILS_REGLAGES[cle] ? `<button type="button" class="chat-info" data-detail-reglage="${h(cle)}" title="${h(t("What a lower or a higher value changes"))}" aria-label="${h(t("What a lower or a higher value changes"))}">i</button>` : "";
const EFFORTS = ["", "low", "medium", "high", "xhigh", "max"];
// the connection (connexion_claude.go): the subscription's token or an API key; each one's settings shown
// with it only
const ORDRE_CONNEXION = ["CLAUDE_AUTH", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "API_BUDGET_USD", "API_SPENT_USD"];
const MODE_CONNEXION = { CLAUDE_CODE_OAUTH_TOKEN: "subscription", ANTHROPIC_API_KEY: "api", API_BUDGET_USD: "api", API_SPENT_USD: "api" };
function modeConnexion(v) { return String(v || "").toLowerCase() === "api" ? "api" : "subscription"; }
function majModeConnexion(mode) {
  document.querySelectorAll("[data-connexion]").forEach((x) => { x.hidden = x.dataset.connexion !== mode; });
}

// Settings › Claude › Connections (connexions.go): subscriptions and API keys in their order of priority, never a
// secret on the page (its last 4 characters); every change saved at once
const TYPES_CONNEXION = () => ({ subscription: t("Claude subscription (token)"), api: t("API key (paid per use)") });
function rendreConnexions(liste) {
  const types = TYPES_CONNEXION();
  const ligne = (c, i) => `<li class="cx-ligne${c.actif ? "" : " cx-off"}">
    <input type="text" class="cx-nom" data-cx-nom="${h(c.id)}" value="${h(c.nom)}" placeholder="${h(types[c.type])}" aria-label="${h(t("Name"))}" maxlength="60">
    <span class="muet petit">${h(types[c.type])}${c.apercu ? ` <code>${h(c.apercu)}</code>` : ""}</span>
    ${quotaConnexion(c)}
    ${c.utilisee ? `<span class="ok petit">${t("in use")}</span>` : ""}
    ${c.jusqua ? `<span class="attention petit">${t("At its limit until {0}", [h(dateLisible(new Date(c.jusqua * 1000).toISOString()))])}${c.raison ? ` (${h(c.raison)})` : ""}</span><button type="button" class="btn btn-petit" data-cx="liberer" data-id="${h(c.id)}">${t("Use it again now")}</button>` : ""}
    ${c.fichier ? `<span class="muet petit">${t("set outside this list (configure, the terminal)")}</span>` : ""}
    <span class="espace"></span>
    ${limiteConnexion(c)}
    <label class="interrupteur m0"><input type="checkbox" data-cx-actif="${h(c.id)}" ${c.actif ? "checked" : ""}> <span>${c.actif ? t("enabled") : t("disabled")}</span></label>
    <button type="button" class="btn btn-petit" data-cx="monter" data-id="${h(c.id)}" ${i === 0 ? "disabled" : ""} title="${h(t("Move up"))}" aria-label="${h(t("Move up"))}">${ic("haut")}</button>
    <button type="button" class="btn btn-petit" data-cx="descendre" data-id="${h(c.id)}" ${i === liste.length - 1 ? "disabled" : ""} title="${h(t("Move down"))}" aria-label="${h(t("Move down"))}">${ic("descendre")}</button>
    <button type="button" class="btn btn-petit" data-cx="cle" data-id="${h(c.id)}">${t("Change the key")}</button>
    <button type="button" class="btn btn-petit btn-danger" data-cx="supprimer" data-id="${h(c.id)}">${t("Remove")}</button></li>`;
  return `<p class="muet petit">${t("The first connection on is used, by every project that ticks none in Manage; a project that ticks its own uses them, even disabled here. With the quota limit “switch to the next connection”, the next one takes over at its limit, and the first comes back after its reset.")}</p>
  ${liste.some((c) => c.type !== "api") ? `<div class="ligne m0"><span class="espace"></span><button type="button" class="btn btn-petit" data-cx="quotas" title="${h(t("A tiny Haiku session on each subscription gives its quota now."))}">${ic("actualiser")} ${t("Refresh the quotas")}</button></div>` : ""}
  ${liste.length ? `<ol class="cx-liste">${liste.map(ligne).join("")}</ol>` : `<p class="muet petit">${t("No connection yet: Claude Code's own sign-in is used, if any.")}</p>`}
  <div class="ligne cx-ajout"><input type="text" id="cx-nouveau-nom" placeholder="${h(t("Name, e.g. My Max plan"))}" maxlength="60" aria-label="${h(t("Name"))}">
    <select id="cx-nouveau-type" aria-label="${h(t("Connect with"))}">${Object.entries(types).map(([v, l]) => `<option value="${v}">${h(l)}</option>`).join("")}</select>
    <input type="password" id="cx-nouveau-secret" placeholder="${h(t("Token or API key"))}" autocomplete="off" aria-label="${h(t("Token or API key"))}">
    <button type="button" class="btn" data-cx="ajouter">${t("Add")}</button></div>`;
}
// a subscription's quota in short (each window's percent), from its latest cycle or Refresh (connexions.go)
function quotaConnexion(c) {
  if (c.type === "api") return "";
  const q = c.quota, maintenant = Date.now() / 1000;
  if (!q || !(q.fenetres || []).length) return `<span class="muet petit">${t("Quota not known yet")}</span>`;
  const pct = (f) => f.reinit && f.reinit < maintenant ? 0 : f.utilisation == null ? null : Math.round(f.utilisation * 100);
  // the week's reset, its day: one known, even past, gives the next ones (every 7 days); Refresh reads it again
  const semaine = q.fenetres.find((f) => f.nom === "seven_day") || q.fenetres.find((f) => f.nom.startsWith("seven_day"));
  let reinit = semaine && semaine.reinit;
  while (reinit && reinit < maintenant) reinit += 7 * 86400;
  return `<span class="petit cx-quota" title="${h(t("Quota as of {0}", [dateLisible(new Date(q.lu * 1000).toISOString())]))}">${q.fenetres.map((f) => `${h(nomFenetre(f.nom))} ${pct(f) == null ? "—" : pct(f) + " %"}${f === semaine && reinit ? ` (${t("Resets: {0} ({1})", [quandLisible(reinit), dans(reinit)])})` : ""}`).join(" · ")}</span>`;
}
// an API key's own budget (a subscription's limits are its card's, below the list)
function limiteConnexion(c) {
  if (c.type !== "api") return "";
  return `<input type="text" inputmode="decimal" class="cx-budget" data-cx-budget="${h(c.id)}" value="${c.budget || ""}" placeholder="${h(t("Budget of this key ($)"))}" aria-label="${h(t("Budget of this key ($)"))}">
    <span class="muet petit">${t("{0} $ spent", [(c.depense || 0).toFixed(2)])}</span>${c.depense ? `<button type="button" class="btn btn-petit" data-cx="zero" data-id="${h(c.id)}">${t("Count again from now")}</button>` : ""}`;
}
// Quota limits, one card per subscription on (connexions.go, limitesConnexions): for each window a percent and what the
// pilot does at it, or no limit (the whole quota) and what it does when Claude refuses: an action, stored at 100 %, or
// automatic, no rule (the next connection that has some left, else the wait for the reset: actionQuotaPlein).
// Settings › Claude: Settings' own; a project's settings (projet): its own over them.
const FENETRES_LIMITES = ["five_hour", "seven_day", "modele"];
const nomLimite = (f) => f === "modele" ? t("This week, each model") : nomFenetre(f);
const ACTION_AUTO = () => t("automatic: next connection or wait");
const texteRegle = (r) => `${r && r.seuil && r.seuil < 100 ? t("at {0} %", [r.seuil]) : t("No limit (the whole quota)")} → ${r && r.seuil ? (ACTIONS_QUOTA().find(([a]) => a === r.action) || [r.action, r.action])[1] : ACTION_AUTO()}`;
function cartesLimites(cartes, projet) {
  if (!(cartes || []).length) return `<p class="muet petit">${t("No subscription on: these limits are a subscription's (an API key has its budget).")}</p>`;
  return cartes.map((c) => `<div class="carte-limites" data-cx-limites="${h(c.id)}"${projet ? ` data-projet="${h(projet)}"` : ""}><h3>${h(c.nom || (c.id ? TYPES_CONNEXION().subscription : t("Your connection to Claude")))}</h3>
    ${FENETRES_LIMITES.map((f) => ligneLimite(c, f, projet)).join("")}</div>`).join("");
}
function ligneLimite(c, f, projet) {
  const r = (c.regles || {})[f], propre = projet ? (c.propre || {})[f] || "" : "";
  const pourcents = SEUILS_QUOTA.filter((s) => s < 100).map((s) => [String(s), t("at {0} %", [s])]), sans = ["0", t("No limit (the whole quota)")];
  let valeur = projet ? propre.split(":")[0] : r ? String(r.seuil) : "0";
  let action = (projet ? propre.split(":")[1] : "") || (r && r.action) || "apres";
  if (valeur === "100") valeur = "0"; // no limit with an action
  else if (valeur === "0") action = ""; // no limit, automatic
  const choix = projet ? [["", t("As in Settings")], sans, ...pourcents] : [sans, ...pourcents]; // short: a select is as wide as its longest choice
  if (!choix.some(([v]) => v === valeur)) choix.push([valeur, t("at {0} %", [valeur])]);
  const nom = nomLimite(f), actions = valeur === "0" ? [["", ACTION_AUTO()], ...ACTIONS_QUOTA()] : ACTIONS_QUOTA();
  // Settings' value, next to "As in Settings" (out of the select: it made every one of them wide)
  const suite = valeur ? `<span class="muet" aria-hidden="true">→</span><select data-limite-action aria-label="${h(nom)}">${actions.map(([v, l]) => `<option value="${v}" ${v === action ? "selected" : ""}>${h(l)}</option>`).join("")}</select>`
    : projet ? `<span class="muet petit">${h(texteRegle((c.defaut || {})[f]))}</span>` : "";
  return `<div class="limite" data-fenetre="${f}"><span class="nom-limite">${h(nom)}</span>
    <select data-limite-seuil aria-label="${h(t("{0}: {1}", [nom, t("Auto stop")]))}">${choix.map(([v, l]) => `<option value="${h(v)}" ${v === valeur ? "selected" : ""}>${h(l)}</option>`).join("")}</select>
    <span class="suite-limite">${suite}</span></div>`;
}
function blocLimites(cartes) {
  return `<h3 class="mt-2">${t("Quota limits")}</h3><p class="muet petit">${t("Each subscription on has its own limits, for every project unless it chooses its own in Manage. At a percent of a window, the pilot stops, pauses or switches to the next connection. Without a limit it uses the whole quota, then does what you choose (automatic: the next connection that has some left, or the wait for the reset).")}</p>
  ${cartesLimites(cartes)}`;
}
// Settings › Claude › Smart quota (quota_intelligent.go): the switch, the keys that play it, its options; each change saved
// at once, the pilots take it at their next cycle
function blocIntelligent(q, liste) {
  if (!q) return "";
  const types = TYPES_CONNEXION(), cles = q.cles || {};
  const inter = (cle, nom) => `<label class="interrupteur m0"><input type="checkbox" data-qi="${cle}" ${q[cle] ? "checked" : ""} aria-label="${h(nom)}"> <span>${q[cle] ? t("enabled") : t("disabled")}</span></label>`;
  const choix = (cle, valeurs, nom, libelle) => `<select data-qi="${cle}" aria-label="${h(libelle)}">${valeurs.map((v) => `<option value="${v}" ${(q[cle] ?? "") === v ? "selected" : ""}>${h(nom(v))}</option>`).join("")}</select>`;
  const reglage = (nom, aide, champ) => `<div class="reglage"><div><div class="nom-reglage">${h(nom)}</div><div class="aide">${h(aide)}</div></div><div>${champ}</div></div>`;
  return `<h3 class="mt-2">${t("Smart quota")}</h3>
  <p class="muet petit">${t("Uses first the subscription whose weekly quota starts again the earliest, since what it has left would be lost, instead of the list's order (the list's order between equals). A project can choose otherwise in Manage.")}</p>
  ${reglage(t("Smart quota"), t("For every project, unless it chooses otherwise in Manage."), inter("actif", t("Smart quota")))}
  ${liste.length ? reglage(t("Keys concerned"), t("The ticked ones are used in the smart order; the others come after them, in the list's order."),
    `<div class="qi-cles">${liste.map((c) => `<label class="interrupteur m0"><input type="checkbox" data-qi-cle="${h(c.id)}" ${cles[c.id] ? "checked" : ""}> <span>${h(c.nom || types[c.type])}${c.type === "api" ? ` <span class="muet petit">${t("paid per use: left out unless ticked")}</span>` : ""}</span></label>`).join("")}</div>`) : ""}
  ${reglage(t("Forecast when it is full"), t("On the quota cards: at the pace of the window so far, when it would be full."), inter("prevision", t("Forecast when it is full")))}
  ${reglage(t("Lighter model when the quota is tight"), t("Off unless you choose a threshold. When every key concerned has less than this left, the cycles run with the lighter model below until there is more. A project can choose its own threshold in Manage."),
    choix("leger", [0, 10, 15, 20, 25, 30], (v) => v ? t("under {0} % left", [v]) : t("off"), t("Lighter model when the quota is tight")))}
  ${reglage(t("Lighter model"), t("The model of those cycles; never one heavier than the project's own."),
    choix("leger_modele", ["", "sonnet", "haiku"], (v) => v === "sonnet" ? "Sonnet" : v === "haiku" ? "Haiku" : t("The project's fallback, else Sonnet"), t("Lighter model")))}
  ${reglage(t("Quick check of the quota"), t("A tiny session on each key concerned whose quota is older than this, before a cycle. Only when a running project uses the smart quota: when none does, no check."),
    choix("sonde_min", [15, 30, 60, 120, 0], (v) => !v ? t("off") : v < 60 ? t("every {0} min", [v]) : t("every {0} h", [v / 60]), t("Quick check of the quota")))}`;
}
async function changerIntelligent(i) {
  const corps = i.dataset.qiCle ? { cle: i.dataset.qiCle, joue: i.checked } : { [i.dataset.qi]: i.type === "checkbox" ? i.checked : i.dataset.qi === "leger_modele" ? i.value : Number(i.value) };
  i.disabled = true;
  const r = await action(api("quota/intelligent", "POST", corps));
  i.disabled = false;
  if (r) rendrePage(); else if (i.type === "checkbox") i.checked = !i.checked;
}
async function changerLimite(i) {
  const carte = i.closest("[data-cx-limites]"), ligne = i.closest("[data-fenetre]"), f = ligne.dataset.fenetre, id = carte.dataset.cxLimites;
  const a = ligne.querySelector("[data-limite-action]"), auto = !a || !a.value;
  let seuil = ligne.querySelector("[data-limite-seuil]").value;
  if (seuil === "0" && !auto) seuil = "100"; // no limit with an action: at the quota full
  const quoi = auto ? "apres" : a.value;
  i.disabled = true;
  if (carte.dataset.projet) { // a project's own: "" back to Settings', "0" no limit (automatic), "N:action"
    const r = await action(api("projets/" + encodeURIComponent(carte.dataset.projet) + "/reglages", "POST",
      { cle: "quota_" + f + (id ? "@" + id : ""), valeur: seuil === "" ? "defaut" : seuil === "0" ? "0" : seuil + ":" + quoi }));
    if (r) etat.rp.limites = r.limites || etat.rp.limites;
    const z = $("#rp-limites"); if (z) garderFocus(z, () => { z.innerHTML = cartesLimites(etat.rp.limites, etat.projet); });
    return;
  }
  const r = await action(api("quota/arret", "POST", { fenetre: f, seuil: Number(seuil), action: quoi, connexion: id }));
  i.disabled = false;
  if (r) { await rafraichir(); rendrePage(); }
}
async function changerConnexion(corps, el) {
  if (el) el.disabled = true;
  const r = await action(api("connexions", "POST", corps));
  if (el) el.disabled = false;
  if (r) rendrePage(); else if (el && el.type === "checkbox") el.checked = !el.checked;
}
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button[data-cx]"); if (!b) return;
  const a = b.dataset.cx;
  if (a === "ajouter") {
    const secret = $("#cx-nouveau-secret").value.trim();
    if (!secret) { toast(t("Paste the token or the API key first."), "erreur"); $("#cx-nouveau-secret").focus(); return; }
    return changerConnexion({ action: a, nom: $("#cx-nouveau-nom").value, type: $("#cx-nouveau-type").value, secret }, b);
  }
  if (a === "cle") { // the new token or key typed in place of the button, saved by Enter or when the field is left
    const i = Object.assign(document.createElement("input"), { type: "password", autocomplete: "off", className: "cx-secret", placeholder: t("New token or API key, then Enter") });
    i.dataset.cxSecret = b.dataset.id; i.setAttribute("aria-label", t("New token or API key, then Enter"));
    b.replaceWith(i); i.focus(); return;
  }
  if (a === "quotas") { // a few seconds: one tiny session per subscription, all at once
    const avant = b.innerHTML;
    b.disabled = true; b.textContent = t("Refreshing the quotas…");
    const r = await action(api("connexions/quotas", "POST"));
    b.disabled = false; b.innerHTML = avant;
    if (r) rendrePage();
    return;
  }
  if (a === "supprimer" && !await confirmer(t("Remove this connection? Its token or key is deleted from Athanor."), { ok: t("Remove"), danger: true })) return;
  changerConnexion({ action: a, id: b.dataset.id }, b);
});

// modeles: the proposals, from the server (the aliases, then the models this PC has used: a new model
// appears by itself once a cycle has run on it); any other name can be typed in the field
function champReglage(l, modeles) {
  const id = "env-" + l.cle;
  const choix = (valeurs, nom) => `<input type="text" id="${id}" data-cle="${h(l.cle)}" value="${h(l.valeur)}"><div class="choix">${valeurs.map((m) => `<button type="button" data-pour="${id}" data-val="${h(m)}" class="${l.valeur === m ? "actif" : ""}">${h(nom(m))}</button>`).join("")}</div>`;
  const nomModele = (m) => m === "auto" ? t("chosen by the lead") : m || t("account default");
  if (["MODEL", "FALLBACK_MODEL", "FRAMING_MODEL", "WORKER_MODEL", "CHEAP_MODEL"].includes(l.cle)) return choix(["", ...modeles], nomModele);
  if (l.cle === "SUBAGENT_MODEL") return choix(["", ...modeles, "auto"], nomModele);
  if (l.cle === "EFFORT") return choix(EFFORTS, (m) => m || t("normal"));
  if (l.cle === "MAX_HOURS") return choix(["72", "168", "336", "720", "0"], (m) => libelleDuree(Number(m)));
  if (l.cle === "CLAUDE_AUTH") return choix(["subscription", "api"], (m) => t(m === "api" ? "API key (paid per use)" : "Claude subscription (token)"));
  if (l.cle === "RELAY_CONTEXT_K") return choix(["auto", "110", "200", "300"], (m) => m === "auto" ? t("auto (per project)") : fmtTokens(Number(m) * 1000));
  if (l.cle === "KEEP_AWAKE") return choix(["1", "screen", "0"], (m) => t({ "1": "PC awake", screen: "PC and screen awake", "0": "no" }[m]));
  if (["RTK", "PONYTAIL", "UNREAL_MCP", "CLOSE_AFTER_MILESTONE"].includes(l.cle) && (l.valeur === "0" || l.valeur === "1")) return `<label class="interrupteur m0"><input type="checkbox" id="${id}" data-cle="${h(l.cle)}" ${l.valeur === "1" ? "checked" : ""}> <span>${l.valeur === "1" ? t("enabled") : t("disabled")}</span></label>`;
  return `<input type="${l.secret && !etat.envSecrets ? "password" : "text"}" id="${id}" data-cle="${h(l.cle)}" value="${h(l.valeur)}" ${l.secret ? 'autocomplete="off"' : ""}>`;
}

pages.reglages = async () => {
  const onglet = etat.ongletReglages === "claude" ? "claude" : "options";
  const tete = `<div class="onglets"><button class="${onglet === "options" ? "actif" : ""}" data-onglet-reglages="options">${t("Options")}</button><button class="${onglet === "claude" ? "actif" : ""}" data-onglet-reglages="claude">${t("Claude")}</button></div>
  <p class="muet petit">${onglet === "options" ? t("The permission mode chosen here is the default of every project: a project can have its own in Manage › This project's settings.") : t("The models chosen here are the default of every project: a project can have its own in Manage › This project's settings.")}</p>`;
  if (onglet === "options") return tete + await rendreOptions();
  const [env, mod, cx] = await Promise.all([api("env" + (etat.envSecrets ? "?secrets=1" : "")), api("modeles").catch(() => ({ modeles: [] })), api("connexions").catch(() => ({ liste: [] }))]);
  const modeles = mod.modeles || [], connexions = cx.liste || [];
  // the token, the key and their choice are the list's (Connections, below): .env gets its first one on
  const lignes = env.filter((l) => !["CLAUDE_AUTH", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"].includes(l.cle));
  const mode = connexions.some((c) => c.type === "api" && c.actif) ? "api" : "subscription"; // the API budget, shown with an API key on
  const ligne = (l) => {
    const nom = (REGLAGES[l.cle] || [])[1];
    const m = MODE_CONNEXION[l.cle];
    return `<div class="reglage" ${m ? `data-connexion="${m}" ${m !== mode ? "hidden" : ""}` : ""}><div>${nom ? `<div class="nom-reglage"${m || l.cle === "CLAUDE_AUTH" ? ` title="${h(l.cle)}"` : ""}>${h(t(nom))}${m || l.cle === "CLAUDE_AUTH" ? "" : ` <code class="cle-env">${h(l.cle)}</code>`}${boutonDetail(l.cle)}</div>` : `<div class="cle">${h(l.cle)}</div>`}<div class="aide">${h(t(l.aide))}</div></div><div>${champReglage(l, modeles)}</div></div>`;
  };
  const rang = (c) => { const i = ORDRE_CONNEXION.indexOf(c); return i < 0 ? 99 : i; };
  const groupe = (g) => lignes.filter((l) => (REGLAGES[l.cle] || ["avance"])[0] === g).sort((a, b) => g === "connexion" ? rang(a.cle) - rang(b.cle) : 0);
  const avertAPI = `<div class="avert-connexion petit" data-connexion="api" ${mode !== "api" ? "hidden" : ""}><b>${t("With an API key")}</b> ${t("the plugins and connectors of your claude.ai account (Gmail, Drive… added in the Claude app) do not work. The Skills, the MCP servers and every extension of Athanor work the same. Each run of Claude is billed to the API account: Overview shows the spend, and the pilot waits once the budget is spent.")}</div>`;
  const actif = etat.vue && etat.vue.actif;
  const avance = groupe("avance");
  // M230: only the connection is needed to begin; the models and the pilot's pace have safe defaults, folded
  const blocGroupe = ([g, titre]) => { const l = groupe(g); return l.length || g === "connexion" ? `<div class="bloc"><h2>${t(titre)}</h2>${g === "connexion" ? rendreConnexions(connexions) + blocLimites(cx.limites) + blocIntelligent(cx.intelligent, connexions) : ""}${l.map(ligne).join("")}${g === "connexion" ? avertAPI + "</div>" : "</div>"}` : ""; };
  const plus = GROUPES_REGLAGES.slice(1).map(blocGroupe).join("") + (avance.length ? `<div class="bloc"><h2>${t("Advanced")} <span class="muet petit">${t("{0} setting(s)", [avance.length])}</span></h2>${avance.map(ligne).join("")}</div>` : "");
  return `${tete}
  <div class="ligne reglages-tete">
    <p class="muet m0 croit">${t("The pilot reads these settings when it starts (a new token or API key: at once). The token and the API key give access to your Claude account: never share them.")}</p>
    <label class="interrupteur m0"><input type="checkbox" id="rg-secrets" ${etat.envSecrets ? "checked" : ""}> <span>${t("Show secrets")}</span></label>
    <button class="btn btn-primaire" id="rg-enregistrer">${t("Save")}</button>
    ${actif ? `<button class="btn" id="rg-redemarrer" title="${h(t("Saves, lets the current milestone finish, then restarts the pilot with the new settings."))}">${t("Save and restart after cycle")}</button>` : ""}
  </div>
  ${GROUPES_REGLAGES.slice(0, 1).map(blocGroupe).join("")}
  ${plus.trim() ? `<details class="bloc plus-options"><summary>${t("More options")}</summary>${plus}</details>` : ""}`;
};

function lireEnvFormulaire() {
  const v = {};
  document.querySelectorAll("[data-cle]").forEach((i) => { v[i.dataset.cle] = i.type === "checkbox" ? (i.checked ? "1" : "0") : i.value; });
  return v;
}

// --- options (saved as soon as a switch or a field changes): the "Options" tab of the settings
// --- several computers on a project (pcs.go, api_pcs.go): who works with this one, on what
etat.pcsVues = {}; etat.pcsLus = {}; etat.pcsBascule = {}; etat.pcsGen = {};
// pcsDuProjet: what the page knows (read again in the background every 30 s; the page follows)
function pcsDuProjet(nom) {
  const lu = etat.pcsLus[nom] || 0;
  if (Date.now() - lu > 30000) {
    etat.pcsLus[nom] = Date.now();
    const gen = etat.pcsGen[nom] || 0;
    api("pcs").then((v) => {
      // the switch moved meanwhile: this reading is from before it, its answer is the switch's own
      if (etat.pcsBascule[nom] || gen !== (etat.pcsGen[nom] || 0)) return;
      const avant = JSON.stringify(etat.pcsVues[nom] || null);
      etat.pcsVues[nom] = v;
      if (JSON.stringify(v) !== avant && etat.page === "suivi" && etat.projet === nom) rendrePage();
    }).catch(() => { /* GitHub unreachable: shown at the next reading */ });
  }
  return etat.pcsVues[nom];
}
// --- the direct link between the computers (equipe_directe.go): read every 10 s
etat.directVues = {}; etat.directLus = {};
function directDuProjet(nom) {
  const vite = etat.directVues[nom] && (etat.directVues[nom].etat === "attente" || etat.directVues[nom].code || (etat.directVues[nom].demandes || []).length || etat.directVues[nom].passation);
  if (Date.now() - (etat.directLus[nom] || 0) > (vite ? 3000 : 10000)) {
    etat.directLus[nom] = Date.now();
    api("pcs-direct").then((v) => {
      const avant = JSON.stringify(etat.directVues[nom] || null);
      etat.directVues[nom] = v.direct || null;
      if (JSON.stringify(etat.directVues[nom]) !== avant && etat.page === "suivi" && etat.projet === nom) rendrePage();
    }).catch(() => { /* shown at the next reading */ });
  }
  return etat.directVues[nom];
}
function pctQuota(x) { return x === undefined || x === null ? "—" : Math.round(x * 100) + " %"; }
function blocDirect(nom) {
  const d = directDuProjet(nom);
  const intro = `<p class="intro petit">${t("Direct link: the computers of the team see each other live (what each one builds, its quota, its cost) through a link of their own, separate from the remote access: a team member can never reach this computer's panel. The code still goes through GitHub.")}</p>`;
  if (!d || d.etat === "fini") {
    return `<div class="bloc" id="bloc-direct"><h2>${t("Team, live")}</h2>${intro}
      ${d && d.erreur ? `<p class="petit"><span class="attention">${ic("croix")} ${h(t(d.erreur))}</span></p>` : ""}
      <div class="ligne"><button class="btn" type="button" data-direct="maitre">${t("Be the master of the team")}</button></div>
      <div class="ligne mt-1"><input type="text" id="direct-invitation" placeholder="https://….trycloudflare.com#123456"><button class="btn" type="button" data-direct="rejoindre">${t("Join with an invitation")}</button></div>
    </div>`;
  }
  const lignes = (d.noeuds || []).map((n) => {
    const p = n.presence || {}, st = n.stats || {};
    const marques = [n.maitre ? `<span class="badge">${t("master")}</span>` : "", st.ponytail ? `<span class="badge">Ponytail</span>` : "", st.eco ? `<span class="badge">${t("eco mode")}</span>` : ""].join(" ");
    const etatN = n.vu < 0 ? `<span class="muet">${t("Paired, not seen yet")}</span>` : !n.en_direct ? `<span class="muet">${h(t("last seen {0} s ago", [n.vu]))}</span>` : etatPC({ ...p, en_ligne: true });
    return `<tr><td class="etroit"><span class="point-appareil ${n.en_direct ? "en-ligne" : ""}"></span></td>
      <td><b>${h(p.nom || "")}</b> ${marques}</td>
      <td>${etatN}</td>
      <td class="petit">${n.vu < 0 ? "" : `${t("quota {0} · week {1}", [pctQuota(st.session), pctQuota(st.semaine)])}<div class="muet">${t("{0} cycles · {1} $ · {2} tokens", [st.cycles || 0, (st.cout || 0).toFixed(2), fmtTokens(st.sortie || 0)])}</div>`}</td>
      ${d.role === "maitre" && !n.maitre ? `<td class="etroit">${n.en_direct && !d.passation ? `<button class="btn btn-petit" type="button" data-direct="transmettre" data-id="${h(p.id || "")}" data-nom="${h(p.nom || "")}" title="${h(t("This computer hands the team over: that one becomes the master, this one one of its nodes."))}">${t("Make it the master")}</button> ` : ""}<button class="btn btn-petit" type="button" data-direct="retirer" data-id="${h(p.id || "")}">${t("Remove")}</button></td>` : "<td></td>"}</tr>`;
  }).join("");
  let tete = "";
  if (d.role === "maitre") {
    const etatM = d.etat === "pret" ? `<span class="ok">${ic("ok")} ${t("This computer is the master: the others join it with an invitation.")}</span>`
      : d.etat === "erreur" ? `<span class="attention">${ic("croix")} ${h(t(d.erreur || ""))}</span>` : `<span class="muet">${t("Opening the team's link…")}</span>`;
    const invitation = d.code && d.adresse ? `<div class="bloc-code mt-1"><code id="direct-invit">${h(d.adresse)}#${h(d.code)}</code> <button class="btn btn-petit" type="button" data-direct="copier">${t("Copy")}</button>
      <div class="muet petit">${t("Paste it on the other computer (Overview › Team, live › Join), then accept it here. It works once, for 10 minutes.")} ${t("Only a computer you know: anyone with the invitation must still be accepted here.")}</div></div>` : "";
    const demandes = (d.demandes || []).map((x) => `<div class="ligne mt-1 demande-direct"><span>${ic("alerte")} <b>${h(t("{0} wants to join the team", [x.nom || "?"]))}</b>${x.ip ? ` <span class="muet petit">${h(x.ip)}</span>` : ""}</span><span class="espace"></span>
      <button class="btn btn-primaire" type="button" data-direct="accepter" data-id="${h(x.ref)}">${t("Accept")}</button> <button class="btn btn-petit" type="button" data-direct="refuser" data-id="${h(x.ref)}">${t("Refuse")}</button></div>`).join("");
    const at = d.atelier;
    const atelier = `<div class="mt-1"><label class="interrupteur m0" title="${h(t("The plan, the request, the log and the notes go from computer to computer through this link, never through GitHub (for a public repository): .athanor/ then stays out of the commits on every computer. GitHub still carries the code."))}"><input type="checkbox" data-direct-bascule="atelier" ${d.atelier_lien ? "checked" : ""}><span><b>${t("Workshop through the direct link")}</b> <span class="muet petit">${t("not on GitHub")}</span></span></label>
      ${d.atelier_lien && at ? `<div class="muet petit">${at.version ? h(t("Team workshop: version {0}, {1} files, last change by {2} ({3})", [at.version, at.fichiers, at.par || "?", at.quand ? dateLisible(at.quand) : "—"])) : t("Team workshop: empty for now (the request comes with it)")}</div>` : ""}</div>`;
    const ordre = d.ordre ? `<div class="muet petit">${h(t(d.ordre.action === "demarrer" ? "Last order: start, {0}" : "Last order: stop after the cycle, {0}", [dateLisible(new Date(d.ordre.quand * 1000).toISOString())]))}</div>` : "";
    const ordres = `<div class="ligne mt-1"><button class="btn btn-primaire" type="button" data-direct="demarrer-equipe" title="${h(t("Starts this computer's pilot, then every computer of the team (those whose user allows it)."))}">${ic("lecture")} ${t("Start the team")}</button><button class="btn" type="button" data-direct="arreter-equipe">${t("Stop the team after the cycle")}</button></div>${ordre}`;
    const pa = d.passation;
    const passation = !pa ? "" : pa.etat === "en_cours" ? `<p class="petit"><span class="muet">${h(t("Handing the team over to {0}: it takes it at its next beat…", [pa.nom]))}</span></p>` : `<p class="petit"><span class="attention">${ic("croix")} ${h(t(pa.erreur || ""))}</span></p>`;
    tete = `<p class="petit">${etatM}</p>${passation}${invitation}${demandes}${atelier}${ordres}<div class="ligne mt-1"><button class="btn" type="button" data-direct="inviter" ${d.etat !== "pret" ? "disabled" : ""}>${t("Invite a computer")}</button><span class="espace"></span><button class="btn btn-petit" type="button" data-direct="quitter">${t("End the team's link")}</button></div>`;
  } else if (d.role === "attente") {
    tete = `<p class="petit"><span class="muet">${t("Waiting for the master to accept this computer…")}</span></p><div class="ligne mt-1"><span class="espace"></span><button class="btn btn-petit" type="button" data-direct="quitter">${t("Cancel")}</button></div>`;
  } else {
    const etatN = d.etat === "connecte" ? `<span class="ok">${ic("ok")} ${h(t("Connected to {0}, the master", [d.maitre || ""]))}</span>` : `<span class="attention">${ic("croix")} ${h(t("The master ({0}) does not answer: the team is seen through GitHub meanwhile.", [d.maitre || ""]))}</span>${d.erreur ? ` <span class="muet petit">${h(t(d.erreur))}</span>` : ""}`;
    const at = d.atelier;
    const atelierN = d.atelier_lien ? `<div class="muet petit">${at && at.version ? h(t("Team workshop through the master's link: version {0}, {1} files.", [at.version, at.fichiers])) : t("Team workshop through the master's link.")}</div>` : "";
    const ordre = d.ordre ? `<div class="muet petit">${h(t(d.ordre.action === "demarrer" ? "The master started the team, {0}" : "The master stopped the team after the cycle, {0}", [dateLisible(new Date(d.ordre.quand * 1000).toISOString())]))}</div>` : "";
    const relais = d.passation && d.passation.etat === "relais" ? `<p class="petit"><span class="muet">${t("This computer takes the team over: the team's workshop comes, then its own link opens…")}</span></p>` : "";
    tete = `<p class="petit">${etatN}</p>${relais}${atelierN}
      <div class="mt-1"><label class="interrupteur m0"><input type="checkbox" data-direct-bascule="ordres" ${d.accepte_ordres ? "checked" : ""}><span>${t("The master may start and stop this computer's pilot")}</span></label>${ordre}</div>
      <div class="ligne mt-1"><span class="espace"></span><button class="btn btn-petit" type="button" data-direct="quitter">${t("Leave the team's link")}</button></div>`;
  }
  return `<div class="bloc" id="bloc-direct"><h2>${t("Team, live")}</h2>${tete}${lignes ? `<table class="tab appareils pcs mt-1">${lignes}</table>` : ""}</div>`;
}
// Overview › API spend › Auto stop: the dollars at which the pilot stops after the cycle (empty: none)
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target; if (i.id !== "depense-arret") return;
  const v = Number(String(i.value).replace(",", "."));
  if (i.value !== "" && !(v >= 0)) { toast(t("An amount in dollars, or empty for no automatic stop."), "erreur"); return; }
  if (await action(api("depense", "POST", { action: "arret", seuil: i.value === "" ? 0 : v }))) rafraichir();
});
// Overview › API spend › Count again from now (credit added to the API account)
$("#page").addEventListener("click", async (ev) => {
  if (!ev.target.closest("#depense-zero")) return;
  if (!await confirmer(t("Count the API spend again from now (0 $)? Do it when you added credit to the API account; the budget then counts from now."), { ok: t("Count again from now") })) return;
  if (await action(api("depense", "POST", { action: "zero" }))) rafraichir();
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-direct]"); if (!b) return;
  const nom = etat.projet || ((etat.vue || {}).projet || {}).nom;
  const a = b.dataset.direct;
  if (a === "copier") { const c = $("#direct-invit"); if (c) navigator.clipboard.writeText(c.textContent).then(() => toast(t("Copied."), "ok")); return; }
  if (a === "quitter" && (etat.directVues[nom] || {}).role !== "attente") {
    const d = etat.directVues[nom] || {};
    const c = await choisir(d.role === "maitre" ? t("End the team's link? The other computers lose it (they go on through GitHub) and will need a new invitation.") : t("Leave the team's link? This computer goes on through GitHub."), [{ id: "", texte: t("Cancel") }, { id: "oui", texte: d.role === "maitre" ? t("End") : t("Leave"), danger: true }]);
    if (c !== "oui") return;
  }
  const corps = { action: a };
  if (a === "rejoindre") corps.invitation = ($("#direct-invitation") || {}).value || "";
  if (a === "transmettre") {
    const c = await choisir(t("Make {0} the team's master? It takes the team (its computers, its workshop, its orders) and opens its own link; this computer becomes one of its nodes. The others follow by themselves.", [b.dataset.nom || ""]), [{ id: "", texte: t("Cancel") }, { id: "oui", texte: t("Make it the master") }]);
    if (c !== "oui") return;
  }
  if (a === "retirer" || a === "accepter" || a === "refuser" || a === "transmettre") corps.id = b.dataset.id;
  const v = await action(api("pcs-direct", "POST", corps), "");
  if (v) { etat.directVues[nom] = v.direct || null; etat.directLus[nom] = Date.now(); rendrePage(); if (a === "rejoindre") toast(t("The code is right: the master now accepts this computer on its screen."), "ok"); if (a === "demarrer-equipe") toast(t("The team starts: every computer whose user allows it starts within a few seconds."), "ok"); }
});
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target.closest("[data-direct-bascule]"); if (!i) return;
  const nom = etat.projet || ((etat.vue || {}).projet || {}).nom;
  const valeur = i.checked;
  if (i.dataset.directBascule === "atelier" && valeur) {
    const c = await choisir(t("The team's workshop through the direct link? The plan, the request, the log and the notes then go through this link only: .athanor/ leaves the commits on every computer (the next push takes it out of GitHub; the files stay in each folder)."), [{ id: "", texte: t("Cancel") }, { id: "oui", texte: t("Through the link") }]);
    if (c !== "oui") { i.checked = false; return; }
  }
  const v = await action(api("pcs-direct", "POST", { action: i.dataset.directBascule, valeur }), "");
  if (v) { etat.directVues[nom] = v.direct || null; etat.directLus[nom] = Date.now(); rendrePage(); } else i.checked = !valeur;
});

function etatPC(p) {
  if (!p.en_ligne) return `<span class="muet">${t("Offline")}${p.maj ? " · " + h(t("last seen {0}", [dateLisible(p.maj)])) : ""}</span>`;
  if (p.pilote && p.jalon) {
    const nom = p.jalon === "cadrage" ? t("the plan (framing)") : p.jalon === "livraison" ? t("the final report") : titrePlan(p.jalon_titre || p.jalon);
    return `<b class="ok">${h(t("Builds {0}", [nom]))}</b>${p.depuis ? ` <span class="muet">· ${h(t("since {0}", [dateLisible(p.depuis)]))}</span>` : ""}`;
  }
  if (p.pilote) return `<span class="ok">${t("Pilot running")}</span>`;
  return `<span class="muet">${t("Online, pilot stopped")}</span>`;
}
// erreurPCs: the reasons athanor github pcs gives (in English), in the interface's language when known
function erreurPCs(e) {
  return String(e).split(" · ").map((x) => {
    let m = x.match(/^The project folder already has files that GitHub's repository has too \((.*)\): Athanor does not overwrite them\./);
    if (m) return t("The project folder already has files that GitHub's repository has too ({0}): Athanor does not overwrite them. Move them out of the folder, then it starts from the other computers' work.", [m[1]]);
    m = x.match(/^This project's history and the one on GitHub \((.*)\) have nothing in common/);
    if (m) return t("This project's history and the one on GitHub ({0}) have nothing in common: the other computers' work is not merged into it.", [m[1]]);
    return x;
  }).join(" · ");
}
// Overview's folded blocks stay as the owner leaves them, on this device, for every project: Usage unfolded by
// default, Other computers folded (element id → its key in localStorage, and its default)
const REPLIS_ICI = { conso: ["consoOuverte", true], "pcs-repli": ["pcsOuvert", false], journee: ["journeeOuverte", false] };
function ouvertIci(id) {
  const [cle, defaut] = REPLIS_ICI[id];
  etat.ouvertsIci = etat.ouvertsIci || {};
  if (!(cle in etat.ouvertsIci)) { try { const v = localStorage.getItem(cle); etat.ouvertsIci[cle] = v === null ? defaut : v === "1"; } catch (e) { etat.ouvertsIci[cle] = defaut; } }
  return etat.ouvertsIci[cle];
}
const pcsOuvert = () => ouvertIci("pcs-repli");
document.addEventListener("toggle", (ev) => {
  const r = ev.target && REPLIS_ICI[ev.target.id];
  if (!r) return;
  ouvertIci(ev.target.id);
  etat.ouvertsIci[r[0]] = ev.target.open;
  try { localStorage.setItem(r[0], ev.target.open ? "1" : "0"); } catch (e) { /* this page only, then */ }
}, true);
function rendreBlocPCs(vp) {
  if (!vp || !vp.lie) return "";
  const nomP = etat.projet || ((etat.vue || {}).projet || {}).nom;
  const bascule = etat.pcsBascule[nomP];
  if (bascule) {
    // the switch is being turned on or off: it stays as the user put it until GitHub answers
    return `<div class="bloc" id="bloc-pcs"><h2>${t("Other computers")}</h2>
      <label class="interrupteur"><input type="checkbox" data-pcs-actif ${bascule === "on" ? "checked" : ""} disabled><span>${t("Work with other computers on {0}", [h(vp.depot || "")])}</span></label>
      <p class="muet petit">${bascule === "on" ? t("Turning on: Athanor reads GitHub and brings in the other computers' work…") : t("Turning off…")}</p>
    </div>`;
  }
  if (!vp.actif) {
    // step by step: what working at the same time needs, and where this computer stands; folded while it is
    // not used (opened again by a click, remembered on this device; always open once switched on)
    const cx = connexionConnueGH() || {};
    return `<div class="bloc bloc-repliable" id="bloc-pcs"><details id="pcs-repli" ${pcsOuvert() ? "open" : ""}><summary><h2>${t("Other computers")}</h2><span class="muet petit">${t("not used on this project")}</span></summary>
      <p class="intro petit">${t("Build this project with other computers at the same time, from the same GitHub repository: each one takes a milestone no other one is building, the ones it is best at first, and they merge each other's work.")} ${lienGuide("pcs")}</p>
      <ol class="pas-pcs petit">
        <li>${t("Each person can push to {0}: its owner adds them as collaborators on GitHub (the repository's Settings › Collaborators). No organization needed.", [h(vp.depot || "")])}</li>
        <li>${t("Each computer is connected to GitHub with that account (Settings › Options › GitHub).")}
          ${cx.connecte ? `<span class="ok">${ic("ok")} ${t("This computer: {0}", [h(cx.login || "")])}</span>` : `<button class="btn btn-petit" type="button" data-connexion-gh="connecter">${t("Connect to GitHub")}</button>`}</li>
        <li>${t("Here, switch on Work with other computers: the workshop (.athanor/) is shared, so the others get the request and the plan.")}</li>
        <li>${t("On each other computer: New project › Join a project, with {0}, the same branch and an empty folder.", [h(vp.depot || "")])}</li>
      </ol>
      <label class="interrupteur"><input type="checkbox" data-pcs-actif><span>${t("Work with other computers on {0}", [h(vp.depot || "")])}</span></label>
    </details></div>`;
  }
  const tous = [vp.moi, ...(vp.pcs || [])].filter(Boolean);
  // a milestone another computer could not build (a program that did not work there): who was meant to build it
  const principal = (jalon, p) => {
    const r = tous.flatMap((x) => (x.refus || []).filter((y) => y.jalon === jalon).map((y) => [y.quand, x.nom])).sort();
    return r.length && r[0][1] !== p.nom ? r[0][1] : "";
  };
  const refus = (p) => (p.refus || []).map((r) => `<div class="petit attention">${ic("croix")} ${h(t("{0} does not work here", [r.outil ? r.outil[0].toUpperCase() + r.outil.slice(1) : ""]))} · ${h(r.jalon)}${r.pourquoi ? ` <span class="muet">— ${h(r.pourquoi)}</span>` : ""}</div>`).join("");
  const lignes = tous.map((p) => `<tr>
      <td class="etroit"><span class="point-appareil ${p.en_ligne ? "en-ligne" : ""}"></span></td>
      <td><b>${h(p.nom)}</b>${p.moi ? ` <span class="badge">${t("this computer")}</span>` : ""}
        ${p.capacites || (p.mots || []).length ? `<div class="muet petit">${h(p.capacites || "")}${(p.mots || []).length ? ` <span class="mots-pc">${p.mots.map((m) => `<code>${h(m)}</code>`).join(" ")}</span>` : ""}</div>` : ""}</td>
      <td>${etatPC(p)}${p.en_ligne && p.pilote && p.jalon && principal(p.jalon, p) ? `<div class="muet petit">${h(t("in place of {0}", [principal(p.jalon, p)]))}</div>` : ""}${p.pousse ? `<div class="muet petit">${h(t("last push: {0}", [p.pousse]))}</div>` : ""}${refus(p)}</td></tr>`).join("");
  const enLigne = (vp.pcs || []).filter((p) => p.en_ligne).length;
  return `<div class="bloc" id="bloc-pcs"><div class="bloc-tete"><h2>${t("Computers on this project")}</h2>${(vp.pcs || []).length ? `<span class="muet petit">${h(tn(enLigne, "1 other online", "{0} others online", [enLigne]))}</span>` : ""}</div>
    <table class="tab appareils pcs">${lignes}</table>
    ${vp.erreur ? `<p class="petit attention">${ic("croix")} ${h(erreurPCs(vp.erreur))}</p>` : ""}
    ${(vp.notes || []).length ? `<h3 class="mt-2">${t("Notes between the computers")}</h3><ul class="notes-pcs muet petit">${vp.notes.map((n) => `<li>${md(n.replace(/^-\s*/, ""))}</li>`).join("")}</ul>` : ""}
    ${!(vp.pcs || []).length ? `<p class="muet petit">${t("No other computer yet. On the other computer: New project › Join a project, with this same repository and branch.")}</p>` : ""}
    <div class="ligne mt-2"><a class="btn btn-petit" href="#distance">${t("What this computer is good at")}</a>${lienGuide("pcs")}<span class="espace"></span>
      <label class="interrupteur m0"><input type="checkbox" data-pcs-actif checked><span>${t("Work with other computers")}</span></label></div>
  </div>`;
}
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target; if (!i.matches("[data-pcs-actif]")) return;
  const nom = etat.projet || ((etat.vue || {}).projet || {}).nom;
  const actif = i.checked, vp = etat.pcsVues[nom] || {};
  if (!actif) {
    const c = await choisir(t("Stop working with the other computers on this project? This computer stops taking part: its pilot then builds the milestones alone again."), [{ id: "non", texte: t("Cancel") }, { id: "oui", texte: t("Stop"), danger: true }]);
    if (c !== "oui") { i.checked = true; return; }
  } else if (!vp.atelier) {
    // the other computers build from the plan, the requests and the log: the workshop goes to GitHub too
    const c = await choisir(t("Working with other computers needs Share the workshop (.athanor/) on GitHub, which is off for this project: the request, the plan, the log and the documents then go into the commits, so that the other computers build from them (never secrets.env, the raw logs nor the pilot's state). Turn on both?"),
      [{ id: "oui", texte: t("Share the workshop and turn on"), primaire: true }, { id: "", texte: t("Cancel") }], { titre: t("Work with other computers") });
    if (c !== "oui") { i.checked = false; return; }
  }
  etat.pcsBascule[nom] = actif ? "on" : "off"; etat.pcsGen[nom] = (etat.pcsGen[nom] || 0) + 1;
  rendrePage();
  const v = await action(api("pcs", "POST", { actif }), "");
  delete etat.pcsBascule[nom];
  if (v) {
    etat.pcsVues[nom] = v; etat.pcsLus[nom] = Date.now();
    if (v.rejoint) toast(t("This computer starts from the other computers' work: their plan, their requests and their commits."), "ok");
    else if (actif && v.actif) toast(t("This computer now works with the other computers on {0}.", [v.depot || ""]), "ok");
    else if (!actif) toast(t("This computer works alone on this project again."), "ok");
  }
  await rafraichir(); // joined: the team's plan and requests are the project's now
  rendrePage();
});

// --- on a paired device, its Remote page: its own notifications (distance_push.go, static/sw.js)
const pushPossible = () => !RELAIS && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window && window.isSecureContext;
function cleOctets(b) { const s = atob(b.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((b.length + 3) % 4)); return Uint8Array.from(s, (c) => c.charCodeAt(0)); }
function memeClePush(sub, cle) {
  const k = sub.options && sub.options.applicationServerKey; if (!k) return true;
  const a = new Uint8Array(k), b = cleOctets(cle);
  return a.length === b.length && a.every((x, i) => x === b[i]);
}
async function abonnementLocal() { if (!pushPossible()) return null; const r = await navigator.serviceWorker.getRegistration("./"); return r ? r.pushManager.getSubscription() : null; }
async function rendreCetAppareil() {
  const iOS = /iPhone|iPad|iPod/.test(navigator.userAgent), installe = matchMedia("(display-mode: standalone)").matches || navigator.standalone;
  let corps;
  if (!pushPossible()) {
    corps = `<p class="attention petit">${iOS && !installe ? t("On an iPhone or iPad, notifications need Athanor on the Home Screen: Share › Add to Home Screen, then open Athanor from its icon and come back here.") : t("This browser cannot receive notifications from Athanor.")}</p>`;
  } else {
    const [v, sub] = await Promise.all([api("push").catch(() => null), abonnementLocal().catch(() => null)]);
    const actif = !!(v && v.abonne && sub && memeClePush(sub, v.cle));
    const refuse = Notification.permission === "denied";
    corps = `<label class="interrupteur"><input type="checkbox" id="push-actif" ${actif ? "checked" : ""} ${refuse ? "disabled" : ""}><span>${t("Notifications on this device")}</span></label>
      ${refuse ? `<p class="attention petit">${t("Notifications are blocked for this site in the browser's settings: allow them there, then come back.")}</p>` : ""}
      ${actif ? `<button class="btn btn-petit" id="push-essai">${t("Send a test notification")}</button>` : ""}`;
  }
  return `<div class="bloc"><h2>${t("This device")}</h2>
    <p class="intro petit">${t("Get a notification here, even with Athanor closed, when Claude needs you, when a milestone is done, when a project is delivered and when a computer of a team is stuck. Encrypted for this device alone: the push service of its browser only relays it.")}</p>
    ${corps}</div>`;
}
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target; if (i.id !== "push-actif") return;
  i.disabled = true;
  try {
    if (i.checked) {
      const v = await api("push");
      const reg = await navigator.serviceWorker.register("sw.js", { scope: "./" });
      await navigator.serviceWorker.ready;
      if (await Notification.requestPermission() !== "granted") throw new Error(t("Notifications were not allowed."));
      let sub = await reg.pushManager.getSubscription();
      if (sub && !memeClePush(sub, v.cle)) { await sub.unsubscribe().catch(() => {}); sub = null; } // made with an older key of Athanor's
      if (!sub) sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: cleOctets(v.cle) });
      const j = sub.toJSON();
      await api("push", "POST", { action: "abonner", endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth });
      toast(t("Notifications are on: a test one is on its way."), "ok");
    } else {
      const sub = await abonnementLocal(); if (sub) await sub.unsubscribe().catch(() => {});
      await api("push", "POST", { action: "desabonner" });
    }
  } catch (e) { toast(e.message || String(e), "erreur"); }
  rendrePage();
});
$("#page").addEventListener("click", async (ev) => {
  if (!ev.target.closest("#push-essai")) return;
  const r = await action(api("push", "POST", { action: "essai" }));
  if (r) toast(t("Sent: it shows in a few seconds."), "ok");
});

// --- remote access (distance.go): the switch, the pairing link and its QR code, the trusted devices
// --- My Athanors (athanors.go): the other Athanors this one opens through their remote access. Each one is paired
// once (its link or QR code, the code of its screen, then its owner's Allow there); its card says how it is, Open
// shows its whole interface relayed here (athanors/<id>/, relative: it works relayed itself, Athanor in Athanor).
const mesa = { ajout: false, ouvert: "", deplies: new Set(), sig: "", tic: 0, vue: null };
pages.athanors = async () => {
  const v = await api("athanors");
  mesa.vue = v; mesa.sig = JSON.stringify(v);
  if (!v.acces) return `<div class="vide"><p>${t("This device has no access to My Athanors: on the computer, Remote › its Access button gives it some.")}</p></div>`;
  return `<div class="mesa">
    <div class="bloc"><div class="ligne m0 mesa-tete"><h2 class="m0">${t("My Athanors")}</h2><span class="espace"></span>
      ${mesa.ajout || !v.liste.length ? "" : `<button type="button" class="btn btn-primaire" data-mesa="ajouter">${ic("plus")} ${t("Add an Athanor")}</button>`}</div>
      <p class="intro petit mt-1">${t("Open your other Athanors from this one, from anywhere, without installing each one's app. Each one is paired once through its remote access: its link or QR code, the code of its screen, then its owner allows it there.")}</p>
      ${formAjoutMesa(v)}
    </div>
    <div id="mesa-attentes">${attentesMesa(v)}</div>
    <div id="mesa-liste" class="mesa-liste">${listeMesa(v)}</div>
  </div>`;
};
function formAjoutMesa(v) {
  if (!mesa.ajout && v.liste.length) return "";
  return `<form class="mesa-form" id="mesa-form" autocomplete="off" novalidate>
    <div><label class="champ" for="mesa-lien"><span>${t("Pairing link of the other Athanor")}</span></label>
      <div class="mesa-lien"><input type="url" id="mesa-lien" inputmode="url" placeholder="https://…/appairer?c=…" spellcheck="false">
        <button type="button" class="btn" data-mesa="scanner">${t("Scan the QR code")}</button></div></div>
    <div class="mesa-code"><label class="champ" for="mesa-chiffres"><span>${t("Code of its screen")}</span></label>
      <input type="text" id="mesa-chiffres" class="mesa-chiffres" inputmode="numeric" autocomplete="one-time-code" maxlength="7" placeholder="123 456"></div>
    <p class="muet petit m0">${t("On the other Athanor: Remote › Pair a device shows the link, its QR code, and the code under the mouse (it changes every 20 seconds). Its owner then allows this one on its screen.")}</p>
    <div class="dialogue-boutons">${v.liste.length ? `<button type="button" class="btn" data-mesa="fermer-ajout">${t("Cancel")}</button>` : ""}<button class="btn btn-primaire" id="mesa-envoyer">${t("Pair")}</button></div>
  </form>`;
}
function attentesMesa(v) {
  return (v.attentes || []).map((a) => {
    const txt = a.etat === "refuse" ? t("{0} refused this Athanor.", [a.hote]) : a.etat === "erreur" ? t(a.erreur || "The pairing did not finish.") : t("Waiting for {0}: allow this Athanor on its screen.", [a.hote]);
    return `<div class="bloc mesa-attente mesa-${h(a.etat)}"><p class="m0">${a.etat === "attente" ? '<span class="mesa-tourne" aria-hidden="true"></span>' : ""}${h(txt)}</p>
      ${v.gerer ? `<button type="button" class="btn btn-petit" data-mesa="annuler-attente" data-id="${h(a.id)}">${t(a.etat === "attente" ? "Cancel" : "Close")}</button>` : ""}</div>`;
  }).join("");
}
function listeMesa(v) {
  if (!v.liste.length) return `<div class="vide">${t("No Athanor yet: pair one above.")}</div>`;
  return v.liste.map((c) => carteMesa(c, v)).join("");
}
function carteMesa(c, v) {
  const etatTxt = c.erreur ? t(c.erreur) : c.en_ligne ? [c.version && t("version {0}", [c.version]), tn(c.projets, "1 project", "{0} projects", [c.projets]), c.actifs && tn(c.actifs, "1 running", "{0} running", [c.actifs])].filter(Boolean).join(" · ") : t("Out of reach");
  const enfants = c.enfants.length ? `<div class="mesa-enfants"><span class="muet petit">${t("It opens:")}</span>${c.enfants.map((e) => `<span class="badge"><span class="point-appareil ${e.en_ligne ? "en-ligne" : ""}" aria-hidden="true"></span> ${h(e.nom)}</span>`).join("")}</div>` : "";
  // its projects (3.3.1 and later): the summary unfolds them, from the card's own refresh (no request more)
  const lp = c.en_ligne && !c.erreur ? c.liste_projets || [] : [], deplie = lp.length > 0 && mesa.deplies.has(c.id);
  return `<article class="bloc mesa-carte" data-mesa-carte="${h(c.id)}">
    <div class="ligne m0 mesa-nom"><span class="point-appareil ${c.en_ligne ? "en-ligne" : ""}" title="${h(c.en_ligne ? t("Connected now") : t("Not connected"))}"></span><h3 class="m0">${h(c.nom)}</h3></div>
    ${lp.length ? `<button type="button" class="mesa-plier petit" data-mesa="projets" data-id="${h(c.id)}" aria-expanded="${deplie}">${ic(deplie ? "bas" : "droite")}<span>${h(etatTxt)}</span></button>`
      : `<p class="petit m0 ${c.erreur ? "attention" : "muet"}">${h(etatTxt)}</p>`}
    ${deplie ? `<ul class="mesa-projets">${lp.map(projetMesa).join("")}</ul>` : ""}
    ${enfants}
    ${c.en_ligne && !c.relayable && !c.erreur ? `<p class="petit attention m0">${t("Update it to Athanor 3.3.0 or later to open it from here.")}</p>` : ""}
    <div class="ligne m0 mesa-actions">
      <button type="button" class="btn btn-primaire" data-mesa="ouvrir" data-id="${h(c.id)}" ${c.relayable ? "" : "disabled"}>${t("Open")}</button>
      ${v.gerer || v.partager ? `<button type="button" class="btn" data-mesa="reglages" data-id="${h(c.id)}" aria-expanded="${mesa.ouvert === c.id}">${t("Settings")}</button>` : ""}
      ${v.gerer ? `<span class="espace"></span><button type="button" class="btn btn-danger" data-mesa="retirer" data-id="${h(c.id)}" data-nom="${h(c.nom)}">${t("Remove")}</button>` : ""}
    </div>
    ${(v.gerer || v.partager) && mesa.ouvert === c.id ? reglagesMesa(c, v) : ""}
  </article>`;
}
// one project of a linked Athanor: its state (what it waits for from its owner first), its milestone, its progress
function projetMesa(x) {
  const b = besoinProjet(x), jalon = x.actif ? x.jalon_titre || x.jalon : "";
  return `<li><span class="dot ${classePhase(x)}" aria-hidden="true"></span><span class="mesa-projet-nom">${h(x.nom)}</span>
    <span class="muet petit">${x.jalons ? h(t("{0} / {1} milestones done", [x.faits || 0, x.jalons])) : ""}</span>
    <span class="petit mesa-projet-etat ${b ? "attention" : "muet"}">${h(b ? b.texte : phraseProjet(x))}${jalon ? ` · ${md(jalon)}` : ""}</span></li>`;
}
function reglagesMesa(c, v) {
  const l = c.appareils || [];
  return `<div class="mesa-reglages">
    <h4 class="m0">${t("Who may open it from a paired device")}</h4>
    ${l.length ? `<div class="mesa-appareils">${l.map((a) => `<label class="interrupteur m0"><input type="checkbox" data-mesa-appareil="${h(a.id)}" data-carte="${h(c.id)}" ${a.ok ? "checked" : ""}><span>${h(a.nom)}${a.athanor ? ' <span class="badge">Athanor</span>' : ""}</span></label>`).join("")}</div>
      <p class="muet petit m0">${t("This computer's window always opens it. A device ticked here gets My Athanors too.")}</p>` : `<p class="muet petit m0">${t("No paired device yet (Remote).")}</p>`}
    ${v.gerer ? reglagesAdresseMesa(c) : ""}
  </div>`;
}
// its address: the computer only
function reglagesAdresseMesa(c) {
  return `<h4 class="m0">${t("Its address")}</h4>
    <p class="muet petit m0 code">${h(c.url || "")}</p>
    <div class="mesa-lien"><input type="url" id="mesa-url-${h(c.id)}" placeholder="${h(t("New address or pairing link"))}" spellcheck="false"><button type="button" class="btn" data-mesa="adresse" data-id="${h(c.id)}">${t("Save")}</button></div>
    <p class="muet petit m0">${t("A quick tunnel changes address at each start of its computer: paste its new address or pairing link here, no need to pair again.")}</p>`;
}
// the cards and the pairings under way, in place every 3 s (never the form being typed, nor a card's open settings)
async function majMesAthanor(force) {
  const v = await api("athanors").catch(() => null); if (!v || !v.acces) return;
  const sig = JSON.stringify(v); if (!force && sig === mesa.sig) return;
  mesa.vue = v; mesa.sig = sig;
  const za = $("#mesa-attentes"), zl = $("#mesa-liste");
  if (za) za.innerHTML = attentesMesa(v);
  if (zl && (force || !zl.contains(document.activeElement) || !document.activeElement.matches("input"))) garderFocus(zl, () => { zl.innerHTML = listeMesa(v); });
  if (!v.liste.length && !$("#mesa-form")) rendrePage(); // the last one removed: the form again
}
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-mesa]"); if (!b || etat.page !== "athanors") return;
  const quoi = b.dataset.mesa, id = b.dataset.id || "";
  if (quoi === "ajouter") { mesa.ajout = true; await rendrePage(); return $("#mesa-lien")?.focus(); }
  if (quoi === "fermer-ajout") { mesa.ajout = false; return rendrePage(); }
  if (quoi === "scanner") return scannerQR();
  if (quoi === "ouvrir") { location.href = "athanors/" + encodeURIComponent(id) + "/"; return; }
  if (quoi === "reglages") { mesa.ouvert = mesa.ouvert === id ? "" : id; return majMesAthanor(true); }
  if (quoi === "projets") { if (!mesa.deplies.delete(id)) mesa.deplies.add(id); return majMesAthanor(true); }
  if (quoi === "retirer") {
    if (!(await confirmer(t("Remove {0} from My Athanors? This Athanor forgets its key and asks it to forget this one; to open it again, pair it again.", [b.dataset.nom || ""]), { ok: t("Remove"), danger: true }))) return;
    b.disabled = true;
    if (await action(api("athanors/" + encodeURIComponent(id), "DELETE"))) { if (mesa.ouvert === id) mesa.ouvert = ""; await majMesAthanor(true); }
    return;
  }
  if (quoi === "adresse") {
    const i = $("#mesa-url-" + CSS.escape(id)); if (!i || !i.value.trim()) return i?.focus();
    b.disabled = true;
    const r = await action(api("athanors/" + encodeURIComponent(id), "POST", { url: i.value.trim() }));
    b.disabled = false;
    if (r) { toast(t("Address saved: this Athanor asks it again now."), "ok"); await majMesAthanor(true); }
    return;
  }
  if (quoi === "annuler-attente") { if (await action(api("athanors/attentes/" + encodeURIComponent(id), "DELETE"))) await majMesAthanor(true); }
});
$("#page").addEventListener("submit", async (ev) => {
  if (ev.target.id !== "mesa-form") return;
  ev.preventDefault();
  const lien = $("#mesa-lien").value.trim(), chiffres = $("#mesa-chiffres").value.replace(/\D/g, "");
  if (!/^https:\/\/[^/]+\/appairer\?c=/.test(lien)) { toast(t("Paste the pairing link of the other Athanor (Remote › Pair a device), or scan its QR code."), "erreur"); return $("#mesa-lien").focus(); }
  if (chiffres.length !== 6) { toast(t("Type the 6 digits the other Athanor shows under its QR code."), "erreur"); return $("#mesa-chiffres").focus(); }
  const b = $("#mesa-envoyer"); b.disabled = true; b.textContent = t("Pairing…");
  const r = await action(api("athanors", "POST", { lien, chiffres }));
  if (!r) { b.disabled = false; b.textContent = t("Pair"); return; }
  mesa.ajout = false;
  toast(r.etat === "fini" ? t("Athanor added.") : t("Now allow this Athanor on {0}'s screen.", [r.hote]), "ok");
  await rendrePage();
});
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target; if (!i.dataset.mesaAppareil) return;
  const z = i.closest(".mesa-appareils"), ids = [...z.querySelectorAll("[data-mesa-appareil]:checked")].map((x) => x.dataset.mesaAppareil);
  z.querySelectorAll("input").forEach((x) => { x.disabled = true; });
  const r = await action(api("athanors/" + encodeURIComponent(i.dataset.carte), "POST", { appareils: ids }));
  if (!r) i.checked = !i.checked;
  await majMesAthanor(true);
});

// the camera reads another Athanor's QR code: the browser's own reader when it has one (Chrome on Android), else
// the bundled jsQR (Safari), loaded at the first scan only; its link fills the form, then the code of its screen
let lecteurQRCharge = null;
async function lecteurQR() {
  if ("BarcodeDetector" in window) {
    try {
      if ((await BarcodeDetector.getSupportedFormats()).includes("qr_code")) { const d = new BarcodeDetector({ formats: ["qr_code"] }); return async (v) => ((await d.detect(v))[0] || {}).rawValue || null; }
    } catch (e) { /* the bundled reader instead */ }
  }
  await (lecteurQRCharge ||= new Promise((ok, ko) => { const s = document.createElement("script"); s.src = "jsqr/jsQR.js"; s.onload = ok; s.onerror = () => { lecteurQRCharge = null; ko(new Error(t("Error {0}", ["jsQR"]))); }; document.head.append(s); }));
  const c = document.createElement("canvas"), x = c.getContext("2d", { willReadFrequently: true });
  return async (v) => {
    if (!v.videoWidth) return null;
    const l = Math.min(720, v.videoWidth), ht = Math.round(v.videoHeight * l / v.videoWidth);
    c.width = l; c.height = ht; x.drawImage(v, 0, 0, l, ht);
    const r = window.jsQR(x.getImageData(0, 0, l, ht).data, l, ht, { inversionAttempts: "dontInvert" });
    return r ? r.data : null;
  };
}
async function scannerQR() {
  const d = $("#scan-qr"), video = $("#scan-video");
  $("#scan-titre").textContent = t("Scan the other Athanor's QR code");
  $("#scan-aide").textContent = t("Point the camera at the QR code of Remote › Pair a device, on the other Athanor.");
  $("#scan-fermer").textContent = t("Cancel");
  if (!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia)) return toast(t("No camera here: paste the link instead."), "erreur");
  let flux, lire;
  try { [flux, lire] = await Promise.all([navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false }), lecteurQR()]); }
  catch (e) { if (flux) flux.getTracks().forEach((p) => p.stop()); return toast(t("The camera is not available or was refused: paste the link instead."), "erreur"); }
  let fini = false;
  const avant = document.activeElement;
  const fermer = () => { if (fini) return; fini = true; flux.getTracks().forEach((p) => p.stop()); video.srcObject = null; d.hidden = true; document.removeEventListener("keydown", clavier, true); if (avant && avant.focus) avant.focus(); };
  const clavier = (e) => { if (e.key === "Escape") { e.preventDefault(); fermer(); } };
  document.addEventListener("keydown", clavier, true);
  $("#scan-fermer").onclick = fermer;
  video.srcObject = flux; d.hidden = false; $("#scan-fermer").focus();
  await video.play().catch(() => {});
  const tour = async () => {
    if (fini) return;
    const texte = await lire(video).catch(() => null);
    if (texte && /^https:\/\/[^/]+\/appairer\?c=/.test(texte)) {
      fermer();
      const i = $("#mesa-lien"); if (i) i.value = texte;
      $("#mesa-chiffres")?.focus();
      return toast(t("QR code read: now type the code of its screen."), "ok");
    }
    if (texte) $("#scan-aide").textContent = t("This QR code is not an Athanor pairing link.");
    setTimeout(tour, 250);
  };
  tour();
}

// a device or another Athanor typed the right code: its owner answers, from the window or a device with My Athanors
// (v.appairages: the server sends them to those only; a device gives at most the linked Athanors it has)
const appr = { id: "", liste: [] };
async function majAppairages(v) {
  const l = (!v.verrouille && v.appairages) || [], d = $("#appairage");
  const dem = l.find((x) => x.id === appr.id) || l[0];
  if (!dem) { if (!d.hidden) { d.hidden = true; appr.id = ""; } return; }
  if (!d.hidden && appr.id === dem.id) { const r = $("#appairage-reste"); if (r) r.textContent = t("{0} left to answer.", [dureeCourte(dem.expire)]); return; }
  appr.id = dem.id;
  appr.liste = ((await api("athanors?cartes=0").catch(() => null)) || {}).liste || [];
  if (appr.id !== dem.id) return;
  $("#appairage-carte").innerHTML = `<h3 id="appairage-titre">${dem.athanor ? t("Another Athanor asks for access") : t("A device asks for access")}</h3>
    <p>${h(dem.lieu ? t("{0} typed the right code, from {1}. Allow it only if it is yours.", [dem.nom, dem.lieu]) : t("{0} typed the right code. Allow it only if it is yours.", [dem.nom]))}</p>
    <label class="champ m0" for="appairage-nom"><span>${t("Its name here")}</span><input type="text" id="appairage-nom" maxlength="40" value="${h(dem.nom)}"></label>
    <label class="interrupteur m0"><input type="checkbox" id="appairage-mesa"><span>${t("Access to My Athanors")}</span></label>
    <div class="appairage-athanors" id="appairage-athanors" hidden>
      ${appr.liste.length ? `${appr.liste.map((c) => `<label class="interrupteur m0"><input type="checkbox" data-appr-athanor="${h(c.id)}"><span>${h(c.nom)}</span></label>`).join("")}
        <button type="button" class="btn btn-petit" id="appairage-tous">${t("Tick all")}</button>` : `<p class="muet petit m0">${t("No Athanor in My Athanors yet: it will be able to add some.")}</p>`}
      <p class="muet petit m0">${t("It opens only the ones ticked; an Athanor added later is given by hand (Remote › its Access button).")}</p>
    </div>
    <p class="muet petit m0" id="appairage-reste">${t("{0} left to answer.", [dureeCourte(dem.expire)])}</p>
    <div class="dialogue-boutons"><button type="button" class="btn btn-danger" id="appairage-refuser">${t("Refuse")}</button><button type="button" class="btn btn-primaire" id="appairage-accepter">${t("Allow")}</button></div>`;
  d.hidden = false;
  $("#appairage-nom").focus();
}
$("#appairage").addEventListener("change", (ev) => { if (ev.target.id === "appairage-mesa") $("#appairage-athanors").hidden = !ev.target.checked; });
$("#appairage").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button"); if (!b || !appr.id) return;
  if (b.id === "appairage-tous") { document.querySelectorAll("[data-appr-athanor]").forEach((x) => { x.checked = true; }); return; }
  if (b.id !== "appairage-accepter" && b.id !== "appairage-refuser") return;
  const accepter = b.id === "appairage-accepter", mesaOk = $("#appairage-mesa").checked;
  const corps = { accepter, nom: $("#appairage-nom").value.trim(), mes_athanor: mesaOk, athanors: mesaOk ? [...document.querySelectorAll("[data-appr-athanor]:checked")].map((x) => x.dataset.apprAthanor) : [] };
  document.querySelectorAll("#appairage button").forEach((x) => { x.disabled = true; });
  const r = await action(api("distance/demandes/" + encodeURIComponent(appr.id), "POST", corps));
  $("#appairage").hidden = true; appr.id = "";
  if (r && accepter) toast(t("{0} is paired.", [corps.nom || "—"]), "ok");
  if (etat.page === "distance") rendrePage();
  rafraichir();
});

// this page relayed by another Athanor: a band says so, with the way back to its My Athanors
function bandeauRelais(v) {
  $("#relais-retour").innerHTML = `${ic("gauche")} ${h(t("Back"))}`;
  $("#relais-nom").textContent = t("{0}, opened from another Athanor", [v.nom_app || "Athanor Hub"]);
  $("#bandeau-relais").hidden = false;
}

// Remote › a device's Access button: My Athanors for it, and the linked Athanors it may open (the window only)
$("#page").addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-reglage-appareil], [data-tous-athanors]"); if (!b || etat.page !== "distance") return;
  if (b.dataset.reglageAppareil) { etat.appareilReglage = etat.appareilReglage === b.dataset.reglageAppareil ? "" : b.dataset.reglageAppareil; return rendrePage(); }
  return accesAppareil(b.dataset.tousAthanors, { athanors: (etat.distMesa || []).map((c) => c.id) });
});
$("#page").addEventListener("change", (ev) => {
  const i = ev.target; if (etat.page !== "distance") return;
  if (i.dataset.accesMesa) return accesAppareil(i.dataset.accesMesa, { mes_athanor: i.checked });
  if (i.dataset.accesAthanor) return accesAppareil(i.dataset.appareil, { athanors: [...document.querySelectorAll(`[data-acces-athanor][data-appareil="${CSS.escape(i.dataset.appareil)}"]:checked`)].map((x) => x.dataset.accesAthanor) });
});
async function accesAppareil(id, corps) {
  document.querySelectorAll(".appareil-reglages input, .appareil-reglages button").forEach((x) => { x.disabled = true; });
  await action(api("distance/appareils/" + encodeURIComponent(id), "POST", corps));
  rendrePage();
}

pages.distance = async () => {
  // on a paired device: its notifications, the state, the trusted devices and this computer; never the
  // switch, the address nor the pairing (the server gives a device none of it)
  const distant = !!(etat.vue || {}).distant;
  const d = await api("distance");
  etat.distVue = d; etat.distSig = signatureDistance(d);
  if (!etat.pcMachine) etat.pcMachine = await api("pcs/machine").catch(() => null);
  const m = etat.pcMachine;
  const statut = {
    arret: ["muet", t("Off: no device can reach Athanor.")],
    installation: ["muet", t("Downloading Cloudflare's tunnel program (once)…")],
    demarrage: ["muet", t("Opening the tunnel…")],
    pret: ["ok", t("Reachable at {0}", [d.adresse || ""]), "ok"],
    erreur: ["attention", d.message || t("The tunnel did not start."), "croix"],
  }[d.etat] || ["muet", ""];
  if (etat.appareilVise) setTimeout(() => {
    const tr = document.querySelector(`[data-appareil-ligne="${CSS.escape(etat.appareilVise)}"]`); etat.appareilVise = "";
    if (tr) { tr.classList.add("vise"); tr.scrollIntoView({ block: "center" }); tr.querySelector("input")?.focus(); }
  }, 0);
  // My Athanors (athanors.go): the window, or a device with My Athanors (a master: within the linked Athanors it has,
  // the only ones the server lists to it), gives each device its access by its Access button, and pairs new devices
  const maitre = !distant || !!(etat.vue || {}).mes_athanor;
  etat.distMesa = maitre ? ((await api("athanors?cartes=0").catch(() => null)) || {}).liste || [] : [];
  const accesAppareil = (a) => !a.mes_athanor ? "" : ` · ${tn(a.athanors.length, "My Athanors: 1", "My Athanors: {0}", [a.athanors.length])}`;
  const reglagesAppareil = (a) => `<tr class="appareil-reglages"><td></td><td colspan="2">
      <label class="interrupteur m0"><input type="checkbox" data-acces-mesa="${h(a.id)}" ${a.mes_athanor ? "checked" : ""}><span>${t("Access to My Athanors")}</span></label>
      ${!a.mes_athanor ? `<p class="muet petit m0">${t("Without it, this device opens this Athanor only.")}</p>` : etat.distMesa.length ? `<div class="appareil-athanors">${etat.distMesa.map((c) => `<label class="interrupteur m0"><input type="checkbox" data-acces-athanor="${h(c.id)}" data-appareil="${h(a.id)}" ${a.athanors.includes(c.id) ? "checked" : ""}><span>${h(c.nom)}</span></label>`).join("")}
        <button type="button" class="btn btn-petit" data-tous-athanors="${h(a.id)}">${t("Tick all")}</button></div>
        <p class="muet petit m0">${t("It opens only the ones ticked; an Athanor added later is given by hand, here.")}</p>` : `<p class="muet petit m0">${t("No Athanor in My Athanors yet: it will be able to add some.")}</p>`}</td></tr>`;
  const appareils = d.appareils.length ? `<table class="tab appareils"><tbody>${d.appareils.map((a) => `<tr data-appareil-ligne="${h(a.id)}">
      <td class="etroit"><span class="point-appareil ${a.en_ligne ? "en-ligne" : ""}" title="${h(a.en_ligne ? t("Connected now") : t("Not connected"))}"></span></td>
      <td><input class="nom-appareil" data-renommer="${h(a.id)}" value="${h(a.nom)}" maxlength="40" aria-label="${h(t("Name"))}">
        <div class="muet petit">${a.moi ? `<span class="badge">${t("this device")}</span> ` : ""}${a.athanor ? '<span class="badge">Athanor</span> ' : ""}${a.en_ligne ? `<b class="ok">${t("Connected now")}</b>` : a.vu_le ? h(t("Last seen {0}", [dateLisible(a.vu_le)])) : ""}${a.lieu ? " · " + h(a.lieu) : ""} · ${h(t("paired {0}", [dateLisible(a.ajoute)]))}${a.notifs ? ` · ${t("notifications on")}` : ""}${h(accesAppareil(a))}</div></td>
      <td class="droite"><span class="appareil-boutons">${!maitre ? "" : `<button class="btn btn-petit" data-reglage-appareil="${h(a.id)}" aria-expanded="${etat.appareilReglage === a.id}">${t("Access")}</button>`}<button class="btn btn-petit btn-danger" data-retirer-appareil="${h(a.id)}" data-nom="${h(a.nom)}" ${a.moi ? "data-moi" : ""} title="${h(t("Remove from the trusted devices"))}" aria-label="${h(t("Remove from the trusted devices"))}">${ic("croix")}</button></span></td></tr>
      ${maitre && etat.appareilReglage === a.id ? reglagesAppareil(a) : ""}`).join("")}</tbody></table>`
    : `<div class="vide">${t("No device yet.")}</div>`;
  // the link, its QR code and the digits: the window, and a device with My Athanors (the server gives them to those only)
  const appairage = d.etat === "pret" && d.lien ? `<div class="bloc"><h2>${t("Pair a device")}</h2>
        <div class="appairage"><img class="qr-distance" src="${h(d.qr)}" alt="${h(t("QR code of the pairing link"))}">
          <div><p class="m0">${t("Scan it with the phone's camera, or open this link on the device:")}</p>
            <div class="ligne mt-1"><input type="text" class="code" id="dist-lien" readonly value="${h(d.lien)}"><button class="btn btn-petit" id="dist-copier">${t("Copy")}</button></div>
            <p class="muet petit mt-1">${t("Single-use link, renewed by itself")} (<span id="dist-expire">${h(dureeCourte(d.expire))}</span>). ${t("Never send it to anyone: whoever opens it gets in.")}</p></div></div>
        <h3>${t("Then, the code to type on the device")}</h3>
        <div class="code-pc" id="dist-chiffres" tabindex="0" role="button" aria-label="${h(t("Show the code"))}">
          <span class="masque" aria-hidden="true">••• •••</span><span class="vrai">${h(chiffresLisibles(d.chiffres))}</span>
          <span class="indice">${t("Move the mouse over it")}</span></div>
        <div class="barre-chiffres"><i id="dist-chiffres-barre" style="width:${Math.round(100 * (d.chiffres_expire || 0) / 20000)}%"></i></div>
        <p class="muet petit mt-1">${t("Shown only here, renewed every 20 seconds: a photo of the QR code is not enough, the device must see this screen. Three wrong codes and it must scan again.")}</p>
      </div>` : "";
  const gauche = distant ? `${await rendreCetAppareil()}
      <div class="bloc"><h2>${t("Remote access")}</h2>
        <p class="petit ${statut[0]}">${statut[2] ? ic(statut[2]) + " " : ""}${h(statut[1])}</p>
        <p class="muet petit">${maitre ? t("This device has My Athanors: it pairs new devices too, and gives them at most the Athanors it has. The switch and the address are on the computer only.") : t("This device is paired: it follows and drives Athanor from anywhere. The switch, the address and the pairing of new devices are on the computer only.")} ${lienGuide("distance")}</p>
      </div>
      ${blocPermissions(d, true)}
      ${appairage}` : `
      <div class="bloc"><h2>${t("Remote access")}</h2>
        <p class="intro petit">${t("Follow and drive Athanor from your phone or another computer, from anywhere: through a Cloudflare tunnel (https, nothing to set up). Only the devices you pair here get in.")} ${lienGuide("distance")}</p>
        <label class="interrupteur"><input type="checkbox" id="dist-actif" ${d.actif ? "checked" : ""}><span>${t("Remote access")}</span></label>
        <p class="petit ${statut[0]}" id="dist-statut">${statut[2] ? ic(statut[2]) + " " : ""}${h(statut[1])}</p>
        <p class="muet petit">${d.domaine ? t("While remote access is on, the computer does not go to sleep (the screen can still turn off); Athanor must stay open.") : t("The address changes when the computer restarts: scan the code again then. While remote access is on, the computer does not go to sleep (the screen can still turn off); Athanor must stay open.")}</p>
      </div>
      ${blocPermissions(d, false)}
      ${blocDomaine(d)}
      ${appairage}`;
  return `<div class="grille grille-2">
    <div class="colonne">${gauche}
    </div>
    <div class="colonne">
      <div class="bloc"><h2>${t("Trusted devices")}</h2>${appareils}
        <p class="muet petit mt-2">${t("The cross button removes a device: its next click is refused, and it must scan the code again to come back.")}</p>
      </div>
      ${m ? `<div class="bloc"><h2>${t("This computer, for the other computers")}</h2>
        <p class="intro petit">${t("When several computers build a project (Overview › Other computers), each one says what it is good at: the pilot gives it the milestones that need it, and leaves the others to the computers that have what they need.")} ${lienGuide("pcs")}</p>
        <label class="champ"><span>${t("Name")}</span><input type="text" id="pc-nom" maxlength="60" value="${h(m.nom || "")}"></label>
        <label class="champ"><span>${t("What it is good at")}</span><input type="text" id="pc-capacites" maxlength="300" value="${h(m.capacites || "")}" placeholder="${h(t("e.g. RTX 4090, 24 GB: 3D models and renders"))}"></label>
        <label class="champ"><span>${t("Words for the plan")}</span><input type="text" id="pc-mots" value="${h((m.mots || []).join(", "))}" placeholder="gpu:3, network, blender"></label>
        <p class="muet petit">${t("A milestone that needs one of these words gets “Needs: gpu.” in the plan: a computer that has the word builds it. Two computers with the same word build such milestones at the same time. A level from 1 to 9 says how capable it is (gpu:3): the heaviest milestones go to the most capable computer. Optional: with no words anywhere, Athanor shares the milestones out by itself.")}</p>
        <button class="btn" id="pc-enregistrer">${t("Save")}</button>
      </div>` : ""}
    </div>
  </div>`;
};
// what the paired devices may do beyond following and driving the Studio: each off by default, allowed on the
// computer after a confirmation (and Athanor's password); a device reads them
const PERMISSIONS_DISTANCE = [
  ["assistant", "Write to the home assistant", "Its messages, files, powers (Internet, Writing, folders of this computer) and its cards."],
  ["missions", "Missions", "Create, change, launch and stop a mission, and the assistant's work on servers."],
  ["terminal", "Terminal and server files", "A shell on your servers, and SFTP with the files of this computer."],
];
function blocPermissions(d, lecture) {
  const p = d.permissions || {};
  return `<div class="bloc" id="permissions-distance"><h2>${t("Permissions")}</h2>
    <p class="intro petit">${t("From a paired device you follow and drive the Studio, read the hub, decide approvals and stop everything. What can do more is off until you allow it here.")}</p>
    ${PERMISSIONS_DISTANCE.map(([n, titre, aide]) => lecture
      ? `<p class="m0 petit">${p[n] ? `<span class="ok">${ic("ok")}</span>` : `<span class="muet">${ic("croix")}</span>`} ${t("{0}: {1}", [`<b>${t(titre)}</b>`, t(p[n] ? "allowed" : "not allowed")])}</p>`
      : `<label class="interrupteur perm-distance"><input type="checkbox" data-permission="${n}"${p[n] ? " checked" : ""}><span><b>${t(titre)}</b><span class="muet petit">${t(aide)}</span></span></label>`).join("")}
    ${lecture ? `<p class="muet petit m0">${t("Changed on the computer only.")}</p>` : ""}
  </div>`;
}
// your own domain (distance_domaine.go): a fixed address, and Cloudflare Access in front of it
function blocDomaine(d) {
  const e = d.domaine_etape || "";
  const etape = e === "connexion" ? `<p class="petit">${t("Sign in to Cloudflare in the browser window that opened, then choose your domain.")}${d.domaine_lien ? ` <a href="${h(d.domaine_lien)}" target="_blank" rel="noopener noreferrer">${t("Open the sign-in page")}</a>` : ""}</p><button class="btn btn-petit" data-domaine="annuler">${t("Cancel")}</button>`
    : e === "creation" ? `<p class="petit">${t("Creating the tunnel and the address…")}</p>`
    : e === "erreur" ? `<p class="petit attention">${ic("croix")} ${h(d.domaine_message || "")}</p>` : "";
  if (d.domaine) {
    return `<div class="bloc"><h2>${t("Address")}</h2>
      <p class="ok m0">${ic("ok")} ${t("Your domain: {0}", [h("https://" + d.domaine)])}</p>
      <p class="muet petit">${t("A fixed address: the devices keep their access when the computer restarts.")}</p>
      ${etape}
      <details class="mt-2"><summary>${t("Let Cloudflare check who comes in (Cloudflare Access)")}</summary>
        <p class="petit">${t("With it, Cloudflare asks for your e-mail address and sends a code before anything reaches the computer: a stranger who finds the address does not even see Athanor. Free up to 50 people. Once, in Cloudflare's dashboard:")}</p>
        <ol class="petit guide-access">
          <li>${t("Open {0} (Zero Trust) and choose a team name if asked, with the free plan.", ['<a href="https://one.dash.cloudflare.com/" target="_blank" rel="noopener noreferrer">one.dash.cloudflare.com</a>'])}</li>
          <li>${t("Access › Applications › Add an application › Self-hosted.")}</li>
          <li>${t("Application domain: {0}.", [`<code>${h(d.domaine)}</code>`])}</li>
          <li>${t("Add a policy: action Allow, Include › Emails › your e-mail address (and those of the people you trust).")}</li>
          <li>${t("Save. On the phone, open the address: Cloudflare asks for your e-mail and its code, then pair the device as usual.")}</li>
        </ol>
      </details>
      <div class="ligne mt-2"><button class="btn btn-petit" data-domaine="oublier">${t("Back to a temporary address")}</button></div>
    </div>`;
  }
  return `<div class="bloc"><h2>${t("Address")}</h2>
    <p class="muet petit m0">${t("Now a temporary address (trycloudflare.com), which changes when the computer restarts. With a domain of yours at Cloudflare, the address never changes, and Cloudflare can check who comes in before anything reaches the computer.")}</p>
    <details class="mt-2" ${e ? "open" : ""}><summary>${t("Use my domain")}</summary>
      <p class="muet petit">${t("Needs a free Cloudflare account and a domain whose DNS is at Cloudflare (a domain costs about 10 € a year). Athanor opens Cloudflare's sign-in once, creates a tunnel of this computer and the address; an existing record of that name is never replaced.")}</p>
      <label class="champ"><span>${t("Address on your domain")}</span><input type="text" id="dom-hote" placeholder="athanor.example.com" autocomplete="off" spellcheck="false" ${e === "connexion" || e === "creation" ? "disabled" : ""}></label>
      <div class="ligne"><button class="btn" id="dom-connecter" ${e === "connexion" || e === "creation" ? "disabled" : ""}>${t("Connect to Cloudflare")}</button></div>
      ${etape}
    </details>
  </div>`;
}
// (a device's "last seen" moves at each of its requests: the list is rebuilt only when one comes or goes)
function signatureDistance(d) { return JSON.stringify({ ...d, expire: 0, chiffres: "", chiffres_expire: 0, appareils: (d.appareils || []).map((a) => ({ ...a, vu_le: "" })), demandes: (d.demandes || []).map((x) => ({ ...x, expire: 0 })) }); }
function chiffresLisibles(c) { return c ? c.slice(0, 3) + " " + c.slice(3) : ""; }
function dureeCourte(s) { s = Math.max(0, Math.round(s || 0)); return s >= 60 ? `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, "0")}` : `${s} s`; }
function dateLisible(iso) {
  const d = new Date(iso); if (isNaN(d)) return "";
  const auj = new Date().toDateString() === d.toDateString();
  return auj ? d.toLocaleTimeString(etat.langue, { hour: "2-digit", minute: "2-digit" }) : d.toLocaleDateString(etat.langue, { day: "numeric", month: "short" }) + " " + d.toLocaleTimeString(etat.langue, { hour: "2-digit", minute: "2-digit" });
}
// live: the page is rebuilt only when something changed (a device, the tunnel, a new code); the countdown in place
async function majDistance() {
  if (document.activeElement && document.activeElement.matches(".nom-appareil, #dom-hote, #pc-nom, #pc-capacites, #pc-mots")) return;
  const d = await api("distance").catch(() => null); if (!d) return;
  if (signatureDistance(d) !== etat.distSig) return rendrePage();
  const e = document.getElementById("dist-expire"); if (e) e.textContent = dureeCourte(d.expire);
  const c = document.querySelector("#dist-chiffres .vrai"); if (c) c.textContent = chiffresLisibles(d.chiffres);
  const b = document.getElementById("dist-chiffres-barre"); if (b) b.style.width = Math.round(100 * (d.chiffres_expire || 0) / 20000) + "%";
}
$("#page").addEventListener("click", async (ev) => {
  const cp = ev.target.closest("#dist-chiffres");
  if (cp) { cp.classList.add("montre"); clearTimeout(etat.chiffresMontre); etat.chiffresMontre = setTimeout(() => { const x = document.getElementById("dist-chiffres"); if (x) x.classList.remove("montre"); }, 10000); return; }
  if (ev.target.closest("#pc-enregistrer")) {
    const m = await action(api("pcs/machine", "POST", { nom: $("#pc-nom").value, capacites: $("#pc-capacites").value, mots: $("#pc-mots").value }));
    if (m) { etat.pcMachine = m; etat.pcsLus = {}; toast(t("Saved."), "ok"); rendrePage(); }
    return;
  }
  const dm = ev.target.closest("#dom-connecter, [data-domaine]");
  if (dm) {
    if (dm.id === "dom-connecter") { const v = ($("#dom-hote") || {}).value || ""; if (!v.trim()) return $("#dom-hote").focus(); dm.disabled = true; await action(api("distance/domaine", "POST", { action: "connecter", hote: v.trim() }), ""); return rendrePage(); }
    if (dm.dataset.domaine === "oublier") {
      const c = await choisir(t("Back to a temporary address? The tunnel of your domain is deleted at Cloudflare, and the devices must scan the code again on the new address."), [{ id: "non", texte: t("Cancel") }, { id: "oui", texte: t("Back to a temporary address"), danger: true }]);
      if (c !== "oui") return;
    }
    await action(api("distance/domaine", "POST", { action: dm.dataset.domaine }), ""); return rendrePage();
  }
  const b = ev.target.closest("#dist-copier, [data-retirer-appareil]"); if (!b) return;
  if (b.id === "dist-copier") { const l = $("#dist-lien"); if (l) navigator.clipboard.writeText(l.value).then(() => toast(t("Copied."), "ok")); return; }
  const c = await choisir(b.hasAttribute("data-moi") ? t("Remove this device from the trusted devices? It loses access at once: to come back, it must scan the code on the computer.")
    : t("Remove “{0}” from the trusted devices? It must scan the code again to come back.", [b.dataset.nom || ""]), [{ id: "non", texte: t("Cancel") }, { id: "oui", texte: t("Remove"), danger: true }]);
  if (c !== "oui") return;
  await action(api("distance/appareils/" + encodeURIComponent(b.dataset.retirerAppareil), "DELETE"));
  rendrePage();
});
$("#page").addEventListener("change", async (ev) => {
  const i = ev.target;
  if (i.id === "dist-actif") { i.disabled = true; await action(api("distance", "POST", { actif: i.checked })); await rafraichir(); return rendrePage(); }
  if (i.matches(".nom-appareil") && i.value.trim()) { await action(api("distance/appareils/" + encodeURIComponent(i.dataset.renommer), "POST", { nom: i.value.trim() })); i.blur(); rendrePage(); }
});
$("#page").addEventListener("keydown", (ev) => { if (ev.key === "Enter" && ev.target.matches(".nom-appareil")) ev.target.blur(); });
// on a device the computer removed: the page says so, nothing else works
function afficherNonAppaire() {
  if (etat.nonAppaire) return; etat.nonAppaire = true;
  document.body.innerHTML = `<div class="non-appaire"><div class="cadenas" aria-hidden="true"></div><h1>Athanor</h1><p>${h(t("This device is no longer paired with Athanor. On your computer, open Athanor › Remote and scan the QR code again."))}</p></div>`;
}

// M272: Settings › Permissions, the default mode of each use (usagesPermissions in Go), the same selector as the assistant's
const USAGES_PERMISSIONS = () => [["assistant", t("SSH and SFTP assistant"), t("The assistant beside a server's terminal and files, on every server without a mode of its own."), AUTORISATIONS_IA()],
  ["missions", t("Projects"), t("Every project without a mode of its own, on its servers."), PERMISSIONS_PROJET()]]; // "missions": the name the use keeps in the settings file
const menuPermissions = (p) => USAGES_PERMISSIONS().map(([u, titre, quoi, phrases]) => {
  const mode = p[u] || "manuel";
  return `<div class="ia-autorisation perm-usage${mode === "ignorer" ? " danger" : ""}"><label for="perm-${u}"><b>${h(titre)}</b></label>${selecteurPermissions("perm-" + u, mode, { distant: (etat.vue || {}).distant })}
    <span class="muet petit perm-quoi">${h(quoi)}</span><span class="petit" id="perm-${u}-aide">${aidePermission(mode, phrases)}</span></div>`;
}).join("");
async function ouvrirPermissions(b) {
  const z = $("#perm-menu"), ouvrir = b.getAttribute("aria-expanded") !== "true";
  if (ouvrir) { const r = await action(api("reglages/permissions"), ""); if (!r) return; etat.permReglages = r.permissions || {}; z.innerHTML = menuPermissions(etat.permReglages); }
  b.setAttribute("aria-expanded", String(ouvrir)); z.hidden = !ouvrir;
  if (ouvrir) $("#perm-assistant").focus();
}
async function changerPermissionsUsage(sel) {
  const usage = sel.id.slice(5), mode = sel.value, avant = etat.permReglages[usage] || "manuel";
  const p = mode !== "ignorer" ? {} : await confirmerIgnorer(t(usage === "missions"
    ? "Every project without a mode of its own will act on its servers without asking you, dangerous commands and production deployments included. Choose it only for servers you can rebuild."
    : "The assistant will run every command without asking you on every server without a mode of its own, deleting, formatting, stopping or firewall changes included. Choose it only for servers you can rebuild."));
  if (!p || !(await action(api("reglages/permissions", "POST", { usage, mode, confirmer: mode === "ignorer", ...p }), ""))) { sel.value = avant; return sel.focus(); }
  etat.permReglages[usage] = mode;
  const z = $("#perm-menu"); garderFocus(z, () => { z.innerHTML = menuPermissions(etat.permReglages); });
  toast(t("Default mode saved."), "ok");
}
async function rendreOptions() {
  setTimeout(majConnexionGH, 0); // the GitHub block fills in once the page is there (WSL may be slow)
  const [o, cl, inst] = await Promise.all([api("options"), api("clients").catch(() => null), api("instances").catch(() => null)]);
  etat.optionsVue = o; etat.clientsVue = cl;
  const b = o.bureau || {};
  // M230: what everyone sets stays in view; what is set once (or never) is folded, opened when it holds something to read
  const cv = cl || {}, iv = inst || {};
  const utilise = !!(cv.code || (cv.demandes || []).length || (cv.clients || []).length || (iv.instances || []).length || ((iv.distants || {}).liste || []).length || !o.kit_valide || b.restantes);
  return `<div class="grille grille-2">
    <div class="colonne">
      <div class="bloc"><h2>${t("Appearance")}</h2>
        <label class="champ"><span>${t("Language")}</span></label>${rendreLangues()}
        <p class="muet petit mt-1">${t("Also sets the language Claude uses for its plan, log and documents in new projects.")}</p>
        <label class="champ mt-3"><span>${t("Palette and accent")}</span></label>${rendreApparence()}
        <div class="mt-3">
          <label class="champ"><span>${t("Name of the app")}</span></label>
          <div class="ligne"><input type="text" class="croit" id="app-nom" maxlength="30" value="${h((etat.vue || {}).nom_app || "")}" placeholder="Athanor Hub"><button class="btn" id="app-nom-ok">${t("Save")}</button></div>
          <p class="muet petit mt-1">${t("The name a phone shows under the app's icon (Add to Home screen): set it before adding the app. The icon takes the palette and the accent above, so two Athanors on one phone are told apart at a glance.")}</p>
          <p class="attention petit">${t("Visible to anyone who has Athanor's address, even without a paired device: put nothing sensitive in it.")}</p>
          <p class="muet petit">${t("Android takes the change when the app opens again (about once a day at most; it may ask you to confirm). On an iPhone, remove the app from the home screen and add it again.")}</p>
        </div>
      </div>
      <div class="bloc"><h2>${t("Startup")}</h2>
        <label class="interrupteur"><input type="checkbox" id="op-lancer" data-option ${o.lancer_pilote_au_demarrage ? "checked" : ""}><span>${t("Restart the pilots that were running, when the app opens")}</span></label>
        <label class="interrupteur"><input type="checkbox" id="op-animation" data-option ${o.animation ? "checked" : ""}><span>${t("Show the launch animation when Athanor Hub starts")}</span></label>
        <label class="interrupteur"><input type="checkbox" id="op-windows" data-option ${o.demarrage_windows ? "checked" : ""}><span>${t(o.windows ? "Open Athanor when Windows starts" : (etat.vue || {}).systeme === "darwin" ? "Open Athanor when you log in to the Mac" : "Open Athanor when your desktop session starts")}</span></label>
        <div class="ligne mt-1"><button class="btn btn-petit" id="op-guide">${t("Show the first-launch guide and the tutorials again")}</button></div>
      </div>
      <div class="bloc local-seul" id="bloc-verrou"><h2>${t("Lock")}</h2>
        <p class="intro petit">${t("With a password, the padlock locks the app: Claude keeps working, but nothing can be seen, changed or read (keys included) without the password. The app starts locked.")}</p>
        ${o.mot_de_passe ? `<label class="champ"><span>${t("Lock automatically")}</span><select id="op-verrou-auto" data-avant="${o.verrou_auto || "1h"}">${[["15m", "After 15 minutes of inactivity"], ["1h", "After 1 hour of inactivity"], ["8h", "After 8 hours of inactivity"], ["fermeture", "When Athanor closes"], ["jamais", "Never automatically"]].map(([v, l]) => `<option value="${v}"${o.verrou_auto === v ? " selected" : ""}>${t(l)}</option>`).join("")}</select></label>
        <p class="muet petit">${t("Only the interface locks: the vault and its keys stay open, so Claude's sessions, pilots, tasks, tunnels and open SSH sessions keep running, and the page comes back as you left it. Only your own actions in this window restart the delay. Athanor always starts locked; a longer delay asks for the password.")}</p>` : ""}
        ${o.coffre_ancien_mdp ? `<p class="avert-connexion petit" id="mdp-coffre-ancien">${t("This vault is protected by an old password. Type that old password to take the vault back with its keys. If it is lost, you can start from an empty vault.")}</p>` : ""}
        ${o.mot_de_passe || o.coffre_ancien_mdp ? `<label class="champ"><span>${t(o.mot_de_passe ? "Current password" : "Old password of the vault")}</span><input type="password" id="mdp-ancien" autocomplete="current-password"></label>` : ""}
        <label class="champ"><span>${o.mot_de_passe ? t("New password (empty to remove it)") : o.coffre_ancien_mdp ? t("New password (12 characters at least)") : t("Password")}</span><input type="password" id="mdp-nouveau" autocomplete="new-password"></label>
        <div class="ligne"><button class="btn" id="mdp-enregistrer">${o.mot_de_passe ? t("Change") : o.coffre_ancien_mdp ? t("Take the vault back") : t("Enable the lock")}</button>
        ${o.coffre_ancien_mdp ? `<button class="btn btn-danger" id="mdp-vider">${t("Start from an empty vault")}</button>` : ""}</div>
      </div>
    </div>
    <div class="colonne">
      <div class="bloc" id="bloc-connexion-gh"><h2>GitHub</h2>${rendreConnexionGH(etat.ghConnexion)}</div>
      <div class="bloc" id="bloc-version"><h2>${t("Version")}</h2>${rendreBlocMaj(o)}</div>
      <div class="bloc" id="bloc-permissions"><h2>${t("Permissions")}</h2>
        <p class="intro petit">${t("What Athanor's agents may do on your servers without asking you, for each use. A server or a project can still choose its own mode.")}</p>
        <button type="button" class="btn" id="op-permissions" aria-expanded="false" aria-controls="perm-menu">${t("Permissions")}</button>
        <div class="perm-menu" id="perm-menu" hidden></div></div>
    </div>
  </div>
  <details class="bloc plus-options" id="options-plus"${utilise ? " open" : ""}><summary>${t("More options")}</summary>
  <div class="grille grille-2">
    <div class="colonne">
      ${rendreClientsMCP(cl)}
      ${rendreInstancesPC(inst)}
      <div class="bloc" id="bloc-raccourci">${blocRaccourci(raccourciConnu(), true) || `<h2>${t("Shortcut")}</h2>${attenteRaccourci()}`}</div>
    </div>
    <div class="colonne">
      <div class="bloc"${o.windows ? "" : " hidden"}><h2>${t("Execution mode")}</h2>
        <label class="radio"><input type="radio" name="op-mode" id="op-natif" data-option ${o.mode_natif ? "checked" : ""}> <b>${t("Native Windows")}</b> <span class="muet">${t("(recommended to begin: nothing else to install)")}</span></label>
        <p class="petit attention">${t("No sandbox in this mode: Claude can read and change any file of your PC and run any program, without asking. The file guard only covers its file tools. Use it for projects you trust.")}</p>
        <label class="radio"><input type="radio" name="op-mode" id="op-wsl" data-option ${o.mode_natif ? "" : "checked"}> <b>WSL</b> <span class="muet">${t("(Claude works in a sandbox: it only writes in the project; installs Linux once)")}</span></label>
        <p class="petit ${o.git_bash ? "ok" : "attention"}">${o.git_bash ? h(t("Git for Windows: {0}", [o.git_bash.replace(/[\\/](usr[\\/])?bin[\\/]bash\.exe$/i, "")])) : t("Git for Windows is missing: Setup & health → Install everything.")}</p>
        <p class="muet petit">${t("Applies to the pilots started afterwards. When you close Athanor while native pilots run, it asks whether they go on in the background.")}</p>
        <label class="interrupteur mt-1"><input type="checkbox" id="op-terminal" data-option ${o.terminal_pilote ? "checked" : ""}><span>${t("Show the pilot's terminal")}</span></label>
        <p class="muet petit">${t("Off: the programs a native pilot starts (bash, git, go, the checks) run in a hidden console, and no window opens. On: one minimised window in the taskbar shows the pilot live, without ever taking the focus. For the pilots started afterwards.")}</p>
        <label class="interrupteur mt-1"><input type="checkbox" id="op-sans-rappels"${o.sans_rappels_natif ? " checked" : ""}><span>${t("Don't show the native Windows mode warnings anymore")}</span></label>
        <p class="muet petit">${t("In native mode, Claude can read the files of this PC. This setting only removes the reminders and their password before forcing a Servers task, not the risk. Every forcing stays logged; infra keys, production and destructive steps keep their own decision. Turning the warnings off asks for Athanor's password.")}</p>
      </div>
      <div class="bloc"${b.message === "Virtual desktop: Windows only." ? " hidden" : ""}><h2>${t("“Claude” desktop")}</h2>
        <label class="interrupteur"><input type="checkbox" id="op-bureau" data-option ${o.bureau_virtuel ? "checked" : ""}><span>${t("Open the programs Claude starts (Unreal, Blender, a game under test) on a desktop of their own")}</span></label>
        <p class="petit ${b.disponible ? "ok" : "attention"}">${h(t(b.message || ""))}</p>
        ${b.ecran ? `<p class="muet petit">${t("The Linux windows Claude opens (a game under test, Godot, a browser) go to a private screen: never on yours, never taking the focus.")}</p>
        <div class="ligne"><button class="btn btn-petit" data-ecran>${t("View Claude's screen")}</button></div>`
        : b.isole ? `<p class="muet petit">${t("They never show on your screen and never take the focus: a full-screen game is not interrupted. On Claude's desktop, the bar at the top (or Ctrl + Alt + B) brings you back.")}</p>
        <label class="interrupteur mt-1"><input type="checkbox" id="op-son" data-option ${o.entendre_bureau ? "checked" : ""}><span>${t("Hear Claude's desktop")}</span></label>
        <p class="muet petit">${t("Off: while a pilot runs, the programs on Claude's desktop make no sound (you hear them while you look at it).")}</p>
        ${!o.bureau_virtuel && b.restantes ? `<p class="petit attention">${t("{0} window(s) still open on Claude's desktop: close them there, they will then open on your screen.", [b.restantes])}</p>` : ""}
        <div class="ligne"><button class="btn btn-petit" data-bureau="voir" ${b.disponible ? "" : "disabled"}>${t("See the windows Claude opened")}</button><button class="btn btn-petit" data-ecran title="${h(t("The Linux windows Claude opens (a game under test, Godot, a browser) go to a private screen: never on yours, never taking the focus."))}">${t("Claude's Linux screen")}</button></div>`
        : `<div class="ligne"><button class="btn btn-petit" data-bureau="voir" ${b.disponible ? "" : "disabled"}>${t("See the windows Claude opened")}</button><button class="btn btn-petit" data-bureau="revenir" ${b.disponible ? "" : "disabled"}>${t("Come back")}</button><button class="btn btn-petit" data-bureau="ramener" ${b.disponible ? "" : "disabled"}>${t("Bring the windows back here")}</button><span class="muet petit">${t("{0} window(s) moved", [b.deplacees || 0])}</span></div>
        ${(b.vues || []).length ? `<ul class="muet petit mt-1">${b.vues.slice(0, 10).map((f) => `<li>${h(f)}</li>`).join("")}</ul>` : ""}`}
        <label class="champ mt-2"${b.isole || b.ecran ? " hidden" : ""}><span>${t("Recognized: programs inside the projects and in tools\\, “Athanor” windows, and these executables (one per line)")}</span><textarea id="op-programmes" data-option class="code" rows="5">${h(o.programmes_supplementaires)}</textarea></label>
        <p class="muet petit"${b.isole || b.ecran ? " hidden" : ""}>${t("Windows shortcut to switch desktops: Ctrl + Win + ← / →.")}</p>
      </div>
      <div class="bloc local-seul"><h2>${t("Athanor's folder")}</h2>
        <p class="m0"><code class="chemin-kit">${h(o.kit)}</code></p><div class="muet petit mt-1">${o.kit_valide ? (ic("ok") + " ") + t("Athanor's own files: settings, token, logs, the tools Claude installs. Your projects are elsewhere.") : (ic("croix") + " ") + t("this folder is not the tool")}</div>
        <div class="ligne mt-1"><button class="btn btn-petit" data-ouvrir="kit">${t("Open the folder")}</button><button class="btn btn-petit" data-ouvrir="logs">${t("Logs folder")}</button></div>
        <details class="mt-1" ${o.kit_valide ? "" : "open"}><summary class="petit muet">${t("Use another tool folder (advanced)")}</summary>
          <p class="muet petit">${t("Only for a tool folder you moved or copied yourself: Athanor then uses that one, with its settings and token.")}</p>
          <input type="text" id="op-kit" data-option value="${h(o.kit)}" aria-label="${h(t("Use another tool folder (advanced)"))}"></details>
      </div>
    </div>
  </div></details>`;
};
// Settings › MCP clients (hub_clients.go, hub_mcp_client.go): Claude Desktop or Claude Code pair with the
// 6 digits shown here, the owner accepts with a scope (projects, tools), revokes; ready-to-copy snippets
const OUTILS_LECTURE = ["etat", "projets", "plan", "demandes", "missions", "approbations"];
function rendreClientsMCP(c) {
  if (!c) return "";
  const projets = ((etat.optionsVue || {}).projets || []).filter((p) => !p.archive).map((p) => p.nom);
  const exe = c.commande || "Athanor", q = (x) => /[\s"]/.test(x) ? JSON.stringify(x) : x;
  const code = c.code ? `<div class="bloc-code mt-1"><code class="code-client" id="clients-code">${h(c.code)}</code> <button class="btn btn-petit" type="button" data-clients="fermer">${t("Close")}</button>
      <div class="muet petit">${t("In a terminal on this PC: {0}, then type this code. It works once, for 10 minutes.", [`<code>${h(q(exe))} mcp-client appairer claude-desktop --sorte desktop</code>`])}</div></div>`
    : `<div class="ligne mt-1"><button class="btn" type="button" data-clients="code" ${c.urgence ? "disabled" : ""}>${t("Connect a client")}</button></div>`;
  const demandes = (c.demandes || []).map((d) => `<div class="demande-client mt-1" data-ref="${h(d.ref)}">
      <p class="m0">${ic("alerte")} <b>${h(t("{0} wants to use Athanor's MCP", [d.nom]))}</b> <span class="badge">${h(d.sorte)}</span> <span class="muet petit">${h(d.ip || "")}</span></p>
      <div class="muet petit mt-1">${t("Projects it may see")}</div>
      <div class="ligne cases-client"><label class="interrupteur m0"><input type="checkbox" data-cl-projet="*"><span>${t("All projects")}</span></label>${projets.map((n) => `<label class="interrupteur m0"><input type="checkbox" data-cl-projet="${h(n)}"><span>${h(n)}</span></label>`).join("")}</div>
      <div class="muet petit mt-1">${t("Tools it may use")}</div>
      <div class="ligne cases-client">${(c.outils || []).concat(d.sorte === "athanor" ? c.outils_athanor || [] : []).map((o) => `<label class="interrupteur m0"><input type="checkbox" data-cl-outil="${h(o)}" ${OUTILS_LECTURE.includes(o) ? "checked" : ""}><span><code>${h(o)}</code></span></label>`).join("")}</div>
      <div class="ligne mt-1"><button class="btn btn-primaire" type="button" data-clients="accepter">${t("Accept")}</button> <button class="btn btn-petit" type="button" data-clients="refuser">${t("Refuse")}</button></div></div>`).join("");
  const liste = (c.clients || []).length ? `<table class="tab mt-1"><tbody>${c.clients.map((x) => `<tr><td><b>${h(x.nom)}</b> <span class="badge">${h(x.sorte)}</span><div class="muet petit">${x.projets.includes("*") ? t("All projects") : h(x.projets.join(", "))} · ${h(x.outils.join(", "))}</div></td>
      <td class="muet petit">${x.vu ? h(t("Used {0}", [dateLisible(x.vu)])) : t("Never used")}</td><td class="droite"><button class="btn btn-petit" type="button" data-clients="revoquer" data-id="${h(x.id)}">${t("Revoke")}</button></td></tr>`).join("")}</tbody></table>`
    : `<div class="vide mt-1">${t("No client connected.")}</div>`;
  const bureau = JSON.stringify({ mcpServers: { athanor: { command: exe, args: ["mcp-client", "claude-desktop"] } } }, null, 2);
  const extrait = (id, titre, texte) => `<div class="muet petit mt-1">${titre}</div><div class="ligne m0"><pre class="code croit m0" id="${id}">${h(texte)}</pre><button class="btn btn-petit" type="button" data-clients="copier" data-cible="${id}">${t("Copy")}</button></div>`;
  return `<div class="bloc local-seul" id="bloc-clients-mcp"><h2>${t("MCP clients")}</h2>
    <p class="intro petit">${t("Claude Desktop or Claude Code on this PC can follow your projects through Athanor's MCP: only the projects and tools you allow. No client can decide an approval or read the vault.")}</p>
    ${c.urgence ? `<p class="attention petit">${t("Emergency stop: the MCP clients are suspended and pairing is closed until Resume.")}</p>` : ""}
    ${code}${demandes}${liste}
    <details class="mt-1"><summary class="petit">${t("Ready-to-copy configuration")}</summary>
      ${extrait("cl-appairer", t("1. Pair (in a terminal, with the code shown above)"), `${q(exe)} mcp-client appairer claude-desktop --sorte desktop`)}
      ${extrait("cl-bureau", t("2. Claude Desktop: add to claude_desktop_config.json"), bureau)}
      ${extrait("cl-code", t("Claude Code (paired with --sorte code under the name claude-code)"), `claude mcp add athanor -- ${q(exe)} mcp-client claude-code`)}
    </details></div>`;
}
async function majClientsMCP(v) {
  v = v || await api("clients").catch(() => null);
  const b = $("#bloc-clients-mcp");
  if (!v || !b || JSON.stringify(v) === JSON.stringify(etat.clientsVue)) return;
  etat.clientsVue = v;
  const repli = b.closest("details"); if (repli && (v.code || (v.demandes || []).length)) repli.open = true; // a client waiting: never folded away
  b.outerHTML = rendreClientsMCP(v);
}
// a code open or a request waiting: the block follows the terminal's pairing
setInterval(() => {
  const v = etat.clientsVue;
  if (etat.page === "reglages" && $("#bloc-clients-mcp") && v && (v.code || (v.demandes || []).length)) majClientsMCP();
}, 3000);
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-clients]"); if (!b) return;
  const a = b.dataset.clients;
  if (a === "copier") { const c = document.getElementById(b.dataset.cible); if (c) navigator.clipboard.writeText(c.textContent).then(() => toast(t("Copied."), "ok")); return; }
  const corps = { action: a };
  if (a === "revoquer") {
    if (!await confirmer(t("Revoke this client? Its token stops working at once; it must pair again."), { ok: t("Revoke") })) return;
    corps.id = b.dataset.id;
  }
  if (a === "accepter" || a === "refuser") {
    const d = b.closest(".demande-client");
    corps.ref = d.dataset.ref;
    corps.projets = [...d.querySelectorAll("[data-cl-projet]:checked")].map((i) => i.dataset.clProjet);
    corps.outils = [...d.querySelectorAll("[data-cl-outil]:checked")].map((i) => i.dataset.clOutil);
  }
  const v = await action(api("clients", "POST", corps));
  if (v) majClientsMCP(v);
});
// Settings › Remote Athanors › On this PC (hub_annonce.go): the other Athanors of this computer, read from
// their announcement; Pair asks the 6 digits the other one shows, never a link without them
function rendreInstancesPC(v) {
  if (!v) return "";
  const liste = (v.instances || []).map((i) => `<div class="ligne instance-pc" data-id="${h(i.id)}"><span><b>${h(i.nom)}</b> <span class="muet petit">Athanor ${h(i.version)} · ${h((i.modules || []).join(", "))}</span><br><span class="muet petit chemin-court">${h(i.dossier)}</span></span><span class="espace"></span>
      ${i.attente ? `<span class="petit attention">${t("Waiting for the other one's yes")}</span>` : `<input type="text" class="code-instance" inputmode="numeric" maxlength="6" placeholder="${t("6-digit code")}" aria-label="${t("6-digit code")}"> <button class="btn btn-petit" data-instance="appairer">${t("Pair")}</button>`}</div>`).join("");
  const ds = v.distants || {}, ETATS_DISTANT = { en_ligne: ["ok", "Online"], hors_ligne: ["", "Offline"], coffre: ["attention", "Vault locked"], revoque: ["attention", "Pairing revoked"] };
  const lies = (ds.liste || []).map((d) => { const [cl, lib] = ETATS_DISTANT[d.etat] || ["", "Connecting…"]; return `<div class="ligne distant" data-id="${h(d.id)}"><span><b>${h(d.nom)}</b> <span class="petit ${cl}">${t(lib)}</span> <span class="muet petit">${h((d.modules || []).join(", "))}</span><br><span class="muet petit chemin-court">${h(d.url || t("On this PC"))}${d.vu ? " · " + h(t("Seen {0}", [dateLisible(d.vu)])) : ""}</span>
      ${d.memoire ? `<br><span class="petit attention">${t("Unlock the vault: until then this Athanor's token is kept in memory only (lost if Athanor closes).")}</span>` : d.etat === "coffre" ? `<br><span class="petit attention">${t("The vault is locked: unlock it to reach this Athanor.")}</span>` : d.etat === "revoque" ? `<br><span class="petit attention">${t("The other Athanor revoked this link: remove it, then pair again.")}</span>` : ""}</span><span class="espace"></span>
      <button class="btn btn-petit" data-distant="retirer">${t("Remove")}</button></div>`; }).join("")
    + (ds.attentes || []).map((d) => `<div class="ligne distant-attente"><span><b>${h(d.nom)}</b><br><span class="muet petit chemin-court">${h(d.url || t("On this PC"))}</span></span><span class="espace"></span><span class="petit attention">${t("Waiting for the other one's yes")}</span></div>`).join("");
  return `<div class="bloc local-seul" id="bloc-instances-pc"><h2>${t("Remote Athanors")}</h2>
    ${ds.message ? `<p class="petit attention">${h(t(ds.message))}</p>` : ""}
    ${lies || `<p class="muet petit">${t("No remote Athanor linked yet.")}</p>`}
    <h3>${t("Add a remote Athanor")}</h3>
    <p class="muet petit">${t("Its remote access address and the 6-digit code it shows (Settings › MCP clients › Connect); its owner then accepts this Athanor on its screen. The token is kept in the vault.")}</p>
    <div class="ligne"><input type="url" id="distant-url" placeholder="https://…" aria-label="${t("Remote access address")}"> <input type="text" id="distant-code" inputmode="numeric" maxlength="6" placeholder="${t("6-digit code")}" aria-label="${t("6-digit code")}"> <button class="btn btn-petit" data-distant="ajouter">${t("Add")}</button></div>
    <h3>${t("On this PC")}</h3>
    <p class="muet petit">${t("The other Athanors running on this computer. Pairing is never automatic: type the 6-digit code the other one shows (Settings › MCP clients › Connect), then accept in its window.")}</p>
    ${liste || `<p class="muet petit">${t("No other Athanor is running on this computer.")}</p>`}
    <h3>${t("On the local network")}</h3>
    <label class="ligne"><input type="checkbox" id="mdns-actif" ${v.mdns ? "checked" : ""}> ${t("Discover the Athanors of the local network (mDNS)")}</label>
    <p class="muet petit">${t("Off by default. On: this Athanor tells the computers of your network its name and its remote access address (nothing else, and nothing without remote access), and lists the Athanors that do the same. Nothing is linked without the 6-digit code.")}</p>
    ${v.mdns ? `${v.tunnel ? "" : `<p class="petit attention">${t("Remote access is off: this Athanor announces nothing, it only looks for the others.")}</p>`}
    ${(v.reseau || []).map((i) => `<div class="ligne instance-reseau"><span><b>${h(i.nom || i.id)}</b><br><span class="muet petit chemin-court">${h(i.url)}</span></span></div>`).join("") || `<p class="muet petit">${t("No Athanor found on the local network yet.")}</p>`}
    ${(v.reseau || []).length ? `<p class="muet petit">${t("A proposal only: to link one, add its address with the 6-digit code it shows.")}</p>` : ""}` : ""}</div>`;
}
$("#page").addEventListener("change", async (ev) => {
  if (ev.target.id !== "mdns-actif") return;
  await action(api("instances/mdns", "POST", { actif: ev.target.checked }));
  const n = await api("instances").catch(() => null); const bloc = $("#bloc-instances-pc"); if (n && bloc) bloc.outerHTML = rendreInstancesPC(n);
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-distant]"); if (!b) return;
  const corps = { action: b.dataset.distant };
  if (corps.action === "ajouter") { corps.url = $("#distant-url").value; corps.code = $("#distant-code").value; }
  else { if (!await confirmer(t("Remove this remote Athanor? Its token is revoked on both sides when it answers."), { ok: t("Remove") })) return; corps.id = b.closest(".distant").dataset.id; }
  const v = await action(api("distants", "POST", corps));
  if (v) { if (corps.action === "ajouter") toast(t("Code accepted: accept this Athanor in the other one's window.")); const n = await api("instances").catch(() => null); const bloc = $("#bloc-instances-pc"); if (n && bloc) bloc.outerHTML = rendreInstancesPC(n); }
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-instance]"); if (!b) return;
  const l = b.closest(".instance-pc");
  const v = await action(api("instances", "POST", { id: l.dataset.id, code: l.querySelector(".code-instance").value }));
  if (v) { const n = await api("instances").catch(() => null); const bloc = $("#bloc-instances-pc"); if (n && bloc) bloc.outerHTML = rendreInstancesPC(n); }
});
// the updates of Athanor (maj.go): the version, the latest one published, "Update now"
function rendreBlocMaj(o) {
  const v = etat.vue || {}, m = v.maj || {};
  const quand = m.verifie ? new Date(m.verifie * 1000).toLocaleString(document.documentElement.lang || "en", { dateStyle: "short", timeStyle: "short" }) : "";
  let etatTexte = "";
  if (!m.possible) etatTexte = `<p class="muet petit">${t("This copy of Athanor was built from the source code: update it with git pull, then cd app && go run . construire.")}</p>`;
  else if (m.en_cours === "verification") etatTexte = `<p class="muet petit">${t("Looking for an update…")}</p>`;
  else if (m.en_cours === "telechargement") etatTexte = `<p class="petit">${t("Downloading the update… {0} %", [m.avancement || 0])}</p><div class="barre m0"><i style="width:${Math.min(100, m.avancement || 0)}%"></i></div>`;
  else if (m.en_cours === "redemarrage") etatTexte = `<p class="ok petit">${t("Athanor restarts…")}</p>`;
  else if (m.disponible) etatTexte = `<p class="attention m0"><b>${t("Athanor {0} is available (you have {1})", [h(m.derniere), h(v.version)])}</b></p>`;
  else if (m.derniere) etatTexte = `<p class="ok petit">${ic("ok")} ${t("Up to date (checked {0}).", [h(quand)])}</p>`;
  if (m.erreur && !m.en_cours) etatTexte += `<p class="attention petit">${h(t(m.erreur))}</p>`;
  const occupe = !!m.en_cours, historique = `<button class="btn btn-petit" data-maj="changelog">${t("Changelog")}</button>`; // 3.3.6: every version, not only the latest
  return `<p class="m0"><b>Athanor ${h(v.version || "?")}</b></p>${etatTexte}
    ${m.possible ? `<div class="ligne mt-1">${m.disponible ? `<button class="btn btn-primaire btn-petit" data-maj="installer" ${occupe ? "disabled" : ""}>${t("Update now")}</button>` : ""}${historique}<button class="btn btn-petit" data-maj="verifier" ${occupe ? "disabled" : ""}>${t("Check for updates")}</button></div>
    <label class="interrupteur mt-1"><input type="checkbox" id="op-maj" data-option ${($("#op-maj") ? $("#op-maj").checked : o.verifier_maj) ? "checked" : ""}><span>${t("Look for an update when Athanor opens")}</span></label>
    <p class="muet petit">${t("Only asks GitHub for the latest version: nothing about you or your projects is sent. The update keeps your token, settings, projects, logs and tools; running pilots go on.")}</p>` : `<div class="ligne mt-1">${historique}</div>`}`;
}
// The changelog (3.3.6): every published version, those newer than the installed one first and open (going from 3.3.3
// to 3.3.5 shows 3.3.4 too), the installed one and the earlier ones folded; each in the reader's language (a release
// is English, then French after its "---")
const cmpVersion = (a, b) => { const x = String(a).split(".").map(Number), y = String(b).split(".").map(Number); for (let i = 0; i < 3; i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) - (y[i] || 0); return 0; };
// a release's notes: its "- " lines as a list, the others as paragraphs; **bold**, *italic* and `code` kept
// neufs (the Delivery tab): {l: the items new since the previous delivery, n: this delivery}, shown in green
function notesHtml(texte, neufs) {
  const enLigne = (s) => h(s).replace(/`([^`]+)`/g, "<code>$1</code>").replace(/\*\*([^*]+)\*\*/g, "<b>$1</b>").replace(/(^|[^\w*])\*(\S(?:[^*]*\S)?)\*(?![\w*])/g, "$1<i>$2</i>");
  let html = "", liste = false;
  for (const l of String(texte).split("\n")) {
    const puce = /^\s*(?:[-*]|\d+[.)]) (.*)$/.exec(l);
    if (puce && !liste) { html += "<ul>"; liste = true; }
    if (!puce && liste && l.trim()) { html += "</ul>"; liste = false; }
    if (puce && neufs && neufs.l.has(puce[1].trim())) html += `<li class="nouveau">+ ${enLigne(puce[1])} <span class="petit">${h(t("(new in delivery {0})", [neufs.n]))}</span></li>`;
    else if (puce) html += `<li>${enLigne(puce[1])}</li>`;
    else if (/^#{1,4} /.test(l)) html += `<h4>${enLigne(l.replace(/^#+ /, ""))}</h4>`;
    else if (l.trim()) html += `<p>${enLigne(l)}</p>`;
  }
  return html + (liste ? "</ul>" : "");
}
function carteVersion(v, statut, ouverte) {
  const parties = String(v.notes || "").split(/\n---\n/), fr = (document.documentElement.lang || "en") === "fr";
  const texte = (fr && parties[1] ? parties[1] : parties[0]).trim().replace(/^##[^\n]*\n*/, ""); // its title ("What's new in 3.3.5") is the card's
  const date = v.date ? new Date(v.date + "T12:00:00").toLocaleDateString(document.documentElement.lang || "en", { dateStyle: "long" }) : "";
  const badge = statut === "nouvelle" ? ` <span class="badge ok">${t("new")}</span>` : statut === "installee" ? ` <span class="badge">${t("installed")}</span>` : "";
  const tete = `<b>Athanor ${h(v.version)}</b>${badge} <span class="muet petit">· ${h(date)}</span>`;
  const corps = `<div class="notes-version">${texte ? notesHtml(texte) : `<p class="muet petit">${t("No notes for this version.")}</p>`}${v.page ? `<a href="#" class="petit" data-lien="${h(v.page)}">${t("Release page")}</a>` : ""}</div>`;
  return ouverte ? `<section class="version-carte"><div>${tete}</div>${corps}</section>` : `<details class="version-carte"><summary>${tete}</summary>${corps}</details>`;
}
async function ouvrirChangelog() {
  const d = await action(api("maj/versions"));
  if (!d) return;
  const l = d.versions || [], nouvelles = l.filter((v) => cmpVersion(v.version, d.installee) > 0), autres = l.filter((v) => cmpVersion(v.version, d.installee) <= 0);
  const intro = !nouvelles.length ? t("Athanor {0} is installed: no newer version.", [d.installee])
    : nouvelles.length === 1 ? t("Athanor {0} is installed. What the newer version brings:", [d.installee])
    : t("Athanor {0} is installed. What the {1} newer versions bring, the newest first:", [d.installee, nouvelles.length]);
  const corps = `<div class="changelog"><p class="muet">${h(intro)}</p>${nouvelles.map((v) => carteVersion(v, "nouvelle", true)).join("")}
    ${autres.length ? `<h4 class="m0 mt-1">${t("Installed and earlier versions")}</h4>${autres.map((v) => carteVersion(v, v.version === d.installee ? "installee" : "", false)).join("")}` : ""}</div>`;
  await modaleSftp(t("Changelog"), corps, [{ id: "", texte: t("Close") }], { large: true, init: (el) => el.classList.add("changelog-modale") });
}
async function actionMaj(quoi) {
  if (quoi === "changelog") return ouvrirChangelog();
  if (quoi === "voir") { etat.ongletReglages = "options"; if (etat.page !== "reglages") { location.hash = "reglages"; } else await rendrePage(); setTimeout(() => { const b = $("#bloc-version"); if (b) b.scrollIntoView({ behavior: "smooth", block: "center" }); }, 150); return; }
  if (quoi === "verifier") {
    if (etat.vue && etat.vue.maj) etat.vue.maj.en_cours = "verification";
    if (etat.page === "reglages") await rendrePage();
    const m = await action(api("maj?verifier=1"));
    if (m && etat.vue) etat.vue.maj = m;
    if (m && !m.disponible && !m.erreur) toast(t("Athanor is up to date."));
    return etat.page === "reglages" ? rendrePage() : rafraichir();
  }
  if (quoi === "installer") {
    const m = (etat.vue || {}).maj || {};
    const enCours = ((etat.vue || {}).projets || []).filter((x) => x.actif).map((x) => x.nom);
    const texte = t("Athanor closes, puts version {0} in place and opens again by itself. Your token, settings and projects are kept; running pilots go on.", [m.derniere])
      + (enCours.length ? "\n\n" + t("{0} pilot(s) running ({1}): they go on without a break, on their current version, until they are started again (Stop after cycle, then Start). The app moves to {2} right away.", [enCours.length, enCours.join(", "), m.derniere]) : "");
    if (!await confirmer(texte, { titre: t("Update to {0}", [m.derniere]), ok: t("Update now") })) return;
    const r = await action(api("maj/installer", "POST", {}));
    if (r && etat.vue) etat.vue.maj = r;
    return rendrePage();
  }
}
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-maj]"); if (!b) return;
  ev.preventDefault();
  const quoi = b.dataset.maj === "ouvrir" ? ((etat.vue || {}).maj || {}).disponible ? "voir" : "verifier" : b.dataset.maj;
  if (b.dataset.maj === "ouvrir" && quoi === "verifier") { actionMaj("voir").then(() => actionMaj("verifier")); return; }
  actionMaj(quoi);
});

// the native Windows switch is sent only where it is shown (Windows)
function o_windows() { const b = $("#op-natif"); return !!(b && !b.closest(".bloc").hidden); }
async function enregistrerOptions() {
  const r = await action(api("options", "POST", { kit: $("#op-kit").value, lancer_pilote_au_demarrage: $("#op-lancer").checked, bureau_virtuel: $("#op-bureau").checked, programmes_supplementaires: $("#op-programmes").value, demarrage_windows: $("#op-windows").checked, mode_natif: $("#op-natif") && o_windows() ? $("#op-natif").checked : undefined, verifier_maj: $("#op-maj") ? $("#op-maj").checked : undefined, entendre_bureau: $("#op-son") ? $("#op-son").checked : undefined, terminal_pilote: $("#op-terminal") ? $("#op-terminal").checked : undefined, animation: $("#op-animation") ? $("#op-animation").checked : undefined }));
  if (r && document.activeElement && document.activeElement.matches("input[type=checkbox]")) rendrePage();
}

// ----------------------------------------------------------------------------- rendering and events
let numeroRendu = 0;
// --- Access (project page): the vault on the left, this project's grants by environment on the right
// (ARCHITECTURE §Accès); drag an entry onto a column, or tick its box (keyboard, touch). Names only, no value.
const acc = { projet: "", attente: {} };
const AUTO_ACCES = { migration: "imported", pourvous: "added automatically (For you)" };
// M224: environments on screen in plain words, internal ids (dev, staging, prod) unchanged
// M294: one list of keys. acces.json keeps one line per environment name, as older versions wrote it: the page
// only says "*" (every one of them), and the pilot receives the lines of d.env, which nothing changes any more
function ligneAcces(a, refusee) {
  const k = h(a.entree + "|" + a.env), auto = AUTO_ACCES[a.auto];
  return `<li class="acc-acces${refusee ? " acc-refusee" : ""}">
    <div class="ligne m0"><b class="cp-nom" title="${h(a.nom)}">${h(a.nom)}</b>${auto ? `<span class="badge">${t(auto)}</span>` : ""}${a.ailleurs && a.portee !== "infra" ? `<span class="badge badge-infra">${t("not given to the pilot")}</span><button type="button" class="btn btn-petit" data-acc-donner="${h(a.entree)}">${t("Give")}</button>` : ""}${refusee ? `<span class="badge badge-infra">${t("refused in native mode")}</span>` : ""}<button type="button" class="btn btn-petit" data-acc-retirer="${k}">${t("Remove")}</button></div>
    ${a.portee === "infra" ? "" : `<label class="acc-var-ligne"><span class="muet petit">${t("Variable name")}</span><input type="text" class="acc-var" data-acc-var="${k}" value="${h(a.variable)}" maxlength="100" spellcheck="false" aria-label="${h(t("Variable name") + " — " + a.nom)}"></label>`}
  </li>`;
}
pages.acces = async () => {
  const projet = (etat.vue && etat.vue.projet && etat.vue.projet.nom) || etat.projet;
  if (!projet) return `<div class="vide">${t("Choose a project")}</div>`;
  const [d, c, dp] = await Promise.all([api("acces?projet=" + encodeURIComponent(projet)), api("coffre"),
    api("projets/" + encodeURIComponent(projet) + "/deploiement").catch(() => ({}))]);
  if (acc.projet !== projet) acc.attente = {}; // the boxes ticked or unticked, "entree|*" → given, until Save
  acc.projet = projet; acc.refusee = d.natif && !d.forcer_infra_natif; cof.d = c;
  const entrees = (c.entrees || []).slice().sort((a, b) => a.famille.localeCompare(b.famille) || a.nom.localeCompare(b.nom));
  const inj = d.injection || {}, refusee = acc.refusee; // C-M218-9: infra grants used by nobody until Force is ticked
  const coche = (k, oui) => (k in acc.attente ? acc.attente[k] : oui) ? " checked" : "";
  // one line per entry: the one the pilot receives, else the one an older version gave to another environment only
  const par = new Map();
  for (const a of d.acces) if (a.env === d.env || !par.has(a.entree)) par.set(a.entree, { ...a, ailleurs: a.env !== d.env, env: "*" });
  const l = [...par.values()], code = l.filter((a) => a.portee !== "infra"), infra = l.filter((a) => a.portee === "infra");
  const deploi = ((dp.deploiement || {}).apis || []).map((id) => entrees.find((x) => x.id === id)).filter(Boolean); // chosen in the Deployment tab: read only here
  const carte = (x) => { const pris = deploi.includes(x); return `<li class="acc-entree"${pris ? "" : ' draggable="true"'} data-acc-entree="${h(x.id)}">
    <div class="ligne m0"><b class="cp-nom" title="${h(noteCoffre(x.note) || x.nom)}">${h(x.nom)}</b><span class="badge">${h(x.famille === "secret" ? typeCoffre(x.type) : t("Variable"))}</span>${x.famille === "secret" ? `<span class="badge${x.portee === "infra" ? " badge-infra" : ""}">${x.portee === "infra" ? "infra" : "code"}</span>` : ""}</div>
    ${pris ? `<p class="muet petit m0 acc-pris">${t("used by the deployment")}</p>`
      : `<div class="acc-cases"><label><input type="checkbox" data-acc-case="${h(x.id + "|*")}"${coche(x.id + "|*", par.has(x.id) && !par.get(x.id).ailleurs)}> ${t("Given to this project")}</label></div>`}
  </li>`; };
  return `<div class="acces">
    <div class="bloc"><h2>${t("Access")}</h2><p class="intro petit">${t("Tick a key of the vault, or drag it into the list: the project receives it under the variable name shown.")}</p>
      ${inj.etat === "verrouille" ? `<p class="petit attention">${t("The vault is locked: the pilot's file is not updated until you unlock it.")}</p>` : ""}
      ${d.natif ? `<div class="acc-natif"><p class="petit attention">${t(d.forcer_infra_natif ? "Forced: the keys of your servers and accounts (the infra entries) can be linked to this project, and the build command of its deployments runs with nothing between it and this PC. This choice is logged." : "Athanor runs directly on Windows: nothing separates Claude from the files of this PC. The keys of your servers and accounts (the infra entries) are therefore refused for this project. To use them while keeping them out of Claude's reach, switch to WSL, the Linux built into Windows, in Settings › Options.")}</p>
        <label class="petit"><input type="checkbox" data-acc-forcer${d.forcer_infra_natif ? " checked" : ""}> ${t("Force, knowing the risk")}</label> <a class="petit" href="#options">${t("Options")}</a></div>` : ""}</div>
    <div class="acc-grille">
      <div class="bloc acc-coffre"><h2>${t("Vault")}</h2>
        ${entrees.length ? `<ul class="acc-liste">${entrees.map(carte).join("")}</ul>` : `<p class="muet">${t("The vault is empty.")} <a href="#coffre">${t("Vault")}</a></p>`}
        <div class="ligne acc-attente" id="acc-attente"${Object.keys(acc.attente).length ? "" : " hidden"}><button type="button" class="btn btn-primaire btn-petit" data-acc-enregistrer>${t("Save the changes")}</button><button type="button" class="btn btn-petit" data-acc-annuler>${t("Cancel")}</button></div></div>
      <div class="bloc acc-projet"><h2>${t("Keys given to this project")}</h2>
        <div class="acc-envs acc-une"><section class="acc-env acc-courant" data-acc-env="*" aria-label="${h(t("Keys given to this project"))}">
          ${code.length ? `<ul class="acc-liste">${code.map((a) => ligneAcces(a)).join("")}</ul>` : infra.length ? "" : `<p class="muet petit acc-depot">${t("No key given yet: tick one on the left, or drop it here.")}</p>`}
          ${infra.length ? `<div class="acc-garde"><b class="petit">${t("Kept by Athanor, never given to the pilot")}</b>
            <p class="muet petit">${t("The keys of your servers stay with Athanor for its own actions (deployments): the pilot never receives them.")}</p>
            <ul class="acc-liste">${infra.map((a) => ligneAcces(a, refusee)).join("")}</ul></div>` : ""}
          ${deploi.length ? `<div class="acc-garde acc-deploi"><b class="petit">${t("Used by the deployment")}</b>
            <p class="muet petit">${t("Chosen in the Deployment tab, where it is changed.")} <a href="#deploiement">${t("Open the Deployment tab")}</a></p>
            <ul class="acc-liste">${deploi.map((x) => `<li class="acc-acces"><b class="cp-nom" title="${h(x.nom)}">${h(x.nom)}</b></li>`).join("")}</ul></div>` : ""}
        </section></div>
        ${(inj.ignorees || []).length ? `<p class="petit attention acc-ignorees">${t("Not given to the pilot: a value on several lines does not fit its file ({0}).", [inj.ignorees.join(", ")])}</p>` : ""}
        ${(inj.repli || []).length ? `<div class="acc-repli">${inj.repli.map((n) => `<p class="ligne m0 petit"><code>${h(n)}</code><span class="muet croit">${t("in the old file, not in the vault")}</span><button type="button" class="btn btn-petit" data-acc-importer>${t("Import")}</button></p>`).join("")}</div>` : ""}
      </div>
    </div>
  </div>`;
};
// M133: an environment's last deployments, their external check, and the way back to the previous version
const ETATS_DEPLOI = { ok: ["ok", "Deployed"], echec: ["croix", "Failed"], revenu: ["retour", "Replaced by going back"], en_cours: ["attente", "Running"] };
const PROBLEMES_VERIF = { injoignable: "The site does not answer: {1}", tls: "The certificate is not valid: {2}", statut: "Unexpected status {0}", ouvert: "The site opens without identification (status {0})" };
function texteVerif(v, protection) {
  const x = v.http || {}, tls = x.tls || {}, l = [];
  if (v.ok) l.push(t("Responds from this PC ({0})", [x.statut]) + (protection !== "aucune" ? ", " + t("closed without identification") : ""));
  else l.push((v.problemes || []).map((p) => t(PROBLEMES_VERIF[p] || p, [x.statut, x.erreur || "", tls.erreur_certificat || ""])).join(" · "));
  if (x.tls && tls.certificat_valide) l.push(t("certificate valid, {0} days left", [tls.jours_restants]));
  if ((x.en_tetes_manquants || []).length) l.push(t("site protections not turned on (optional): {0}", [x.en_tetes_manquants.join(", ")]));
  return l.join(" · ");
}
// C71: a deployment that failed before its switch left the version served as it was: nothing to go back from
const avantBascule = (d) => d.etat === "echec" && !d.retour && !d.bascule && !d.verification;
function blocDeploiements(nom, e, liste, distant) {
  const srv = (l) => [...(l || [])].sort().join(), hote = (u) => { try { return new URL(u).host; } catch { return ""; } }; // as etatRelais: only what both sides say is compared
  const ici = (d) => (!(d.serveurs || []).length || !(e.serveurs || []).length || srv(d.serveurs) === srv(e.serveurs)) && (!d.verification || !hote(d.verification.http.url) || !hote(e.url) || hote(d.verification.http.url) === hote(e.url));
  const ligne = (d) => {
    const [icone, etiquette] = d.retour && d.etat === "ok" ? ["retour", "Back to the previous version"] : ETATS_DEPLOI[d.etat] || ["", d.etat];
    return `<li class="env-deploi-${h(d.etat)}"><div class="ligne m0 petit"><span class="badge">${icone ? ic(icone) : ""} ${h(t(etiquette))}</span><code>${h((d.commit || "").slice(0, 7))}</code>
      <span class="muet">${h(dateLisible(d.debut))} · ${h(t(AUTEURS_DEPLOI[d.auteur] || d.auteur))}${ici(d) ? "" : " · " + h(t("on the previous server or address"))}</span></div>
      ${d.verification ? `<p class="petit${d.verification.ok ? "" : " attention"}">${ic(d.verification.ok ? "ok" : "alerte")} ${h(texteVerif(d.verification, e.protection))}</p>` : d.erreur ? `<p class="petit attention">${h(d.message ? texteMessage(d.message) : t(d.erreur))}</p>` : ""}</li>`;
  };
  return `<div class="env-deploi" data-env-deploi><h4>${t("Deployments")}</h4>
    ${liste.length ? `<ul class="env-deploi-liste">${liste.map(ligne).join("")}</ul>` : `<p class="muet petit">${t("Nothing deployed yet.")}</p>`}
    ${!distant && e.deploiement && liste.filter((d) => d.bascule || d.etat === "ok").length > 1 && !avantBascule(liste[0]) // two versions put online at least: one to go back to
      ? `<div class="env-revenir"><button type="button" class="btn btn-petit" data-env-revenir>${t("Put the previous version back online")}</button>
        <p class="petit muet m0">${t("The version that was online before the last one stays on the server: it comes back in a few seconds, then is checked again.")}</p></div>` : ""}</div>`;
}
// M137: an environment's health (checked every 15 minutes by default) and its incident, if any
const ETATS_SANTE = { ok: ["ok", "Healthy"], alerte: ["alerte", "Warning"], incident: ["croix", "Incident"] };
const PROBLEMES_SANTE = { certificat: "The certificate expires in {0} days", disque: "Disk {1}% full on {0}", memoire: "Memory {1}% used on {0}" };
function blocSante(s, e, element) {
  if (!s) return "";
  // M315: the incident's actions as the bell offers them (the same alert), without the detour by the bell
  const al = alertesHub().find((x) => x.module === "servers" && x.element === element), distant = (etat.vue || {}).distant;
  const boutons = !al ? "" : (al.actions || []).map((x, n) => x.page ? "" : `<button type="button" class="btn btn-petit${x.id === "reessayer" ? " btn-primaire" : ""}" data-incident="${h(al.empreinte)}" data-i="${n}"${distant && !x.distance ? ` disabled title="${h(t("On the computer only"))}"` : ""}>${h(t(x.libelle))}</button>`).join("");
  const [icone, etiquette] = ETATS_SANTE[s.etat] || ["", s.etat], i = s.incident;
  const probleme = (p) => p.code === "verif" && s.verification ? texteVerif(s.verification, e.protection) : t(PROBLEMES_SANTE[p.code] || p.code, (p.args || []).map(String));
  return `<div class="env-sante env-sante-${h(s.etat)}" data-env-sante><h4>${t("Health")}</h4>
    <p class="ligne m0 petit"><span class="badge">${icone ? ic(icone) : ""} ${h(t(etiquette))}</span>${s.t ? `<span class="muet">${h(t("Checked {0}", [dateLisible(s.t)]))}</span>` : ""}</p>
    ${(s.problemes || []).map((p) => `<p class="petit${p.rouge ? " attention" : ""}">${h(probleme(p))}</p>`).join("")}
    ${i ? `<p class="petit attention">${h(t("What failed: {0}.", [i.message ? texteMessage(i.message) : t(i.echec)]))} ${h(t("What was tried: {0}.", [i.tente]))}</p>
      ${!i.pris_en_main && boutons ? `<div class="ligne m0">${boutons}</div>` : `<p class="petit muet">${i.pris_en_main ? h(t("You took over {0}.", [dateLisible(i.pris_en_main)])) : t(i.sans_retour ? "The bell offers: Retry, I take over." : "The bell offers: Retry, Go back to the previous version, I take over.")}</p>`}` : ""}</div>`;
}
// the Servers page: how often the deployed sites are checked (or not at all)
function reglageSante(sa, distant) {
  const choix = (sa.intervalles || [5, 15, 30, 60]).map((m) => [String(m), t("Every {0} minutes", [m])]).concat([["0", t("Off")]]);
  const val = sa.arret ? "0" : String(sa.minutes || 15);
  return `<div class="ligne m0 petit srv-reglage-sante"><label for="srv-sante">${t("Health of the deployed sites")}</label>
    <select id="srv-sante" data-srv-sante${distant ? " disabled" : ""}>${choix.map(([v, l]) => `<option value="${v}"${v === val ? " selected" : ""}>${h(l)}</option>`).join("")}</select>
    <span class="muet">${sa.dernier && !sa.arret ? h(t("Last check {0}", [dateLisible(sa.dernier)])) : t("Checked from this PC: the site, its certificate, the disk and memory of its servers.")}</span></div>`;
}
$("#page").addEventListener("change", async (ev) => {
  const sel = ev.target.closest("[data-srv-sante]"); if (!sel) return;
  const m = +sel.value;
  if (await action(api("serveurs/sante", "POST", m ? { minutes: m } : { arret: true }))) toast(m ? t("The sites are checked every {0} minutes.", [m]) : t("The sites' health checks are off."), "ok");
});
const QUESTIONS_PERMISSION = {
  terminal: () => t("Allow a shell on your servers from your paired phone or computer? Anyone holding that device could then type commands on them. You can turn it off here at any time.") + " " + t("The SFTP page's Local panel, the files of this computer, is allowed with it."),
  assistant: () => t("Allow your paired phone or computer to write to the home assistant? Anyone holding that device could then use its powers: the web, and the folders of this computer you give it, read or changed. You can turn it off here at any time."),
  missions: () => t("Allow your paired phone or computer to create, change, launch and stop missions? Anyone holding that device could then start Claude on your projects and servers, with the API keys you choose. You can turn it off here at any time."),
};
const BRAVO_PERMISSION = {
  terminal: ["The terminal can now be opened from your paired devices.", "The terminal is off from your paired devices."],
  assistant: ["Your paired devices can now write to the home assistant.", "The home assistant is read only from your paired devices again."],
  missions: ["Your paired devices can now create and drive missions.", "The missions are read only from your paired devices again."],
};
$("#page").addEventListener("change", async (ev) => {
  const c = ev.target.closest("[data-permission]"); if (!c) return;
  const oui = c.checked, nom = c.dataset.permission;
  const q = QUESTIONS_PERMISSION[nom]();
  // C1-7: Athanor's password retyped when it has one, as for the other strong rights
  const preuve = oui ? ((await api("hub/approbations").catch(() => ({}))).mot_de_passe_requis ? await confirmer(q, { ok: t("Allow"), mdp: true }) : await confirmer(q, { ok: t("Allow") })) : true;
  if (preuve === false) { c.checked = false; return; }
  if (!(await action(api("distance/permissions", "POST", { permission: nom, autoriser: oui, confirme: oui, ...(typeof preuve === "string" ? { mot_de_passe: preuve } : {}) })))) { c.checked = !oui; return; }
  if (nom === "terminal") srv.termDistance = oui;
  toast(t(BRAVO_PERMISSION[nom][oui ? 0 : 1]), "ok");
});
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button[data-incident]"); if (!b) return;
  const a = alertesHub().find((x) => x.empreinte === b.dataset.incident), x = a && (a.actions || [])[b.dataset.i];
  if (!x) return;
  b.disabled = true;
  const r = await agirAlerte(x, b);
  if (r && r.page) return allerProjet(r.projet, r.page.slice(1)); // I take over: the server's sheet
  etat.hub = await api("hub").catch(() => etat.hub);
  if (etat.vue) rendreBandeau(etat.vue);
  rendrePage();
});
const AUTEURS_DEPLOI = { agent: "by the agent", relais: "by Athanor", proprietaire: "by you", auto: "automatically, after a failed check" };
$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-env-revenir]"); if (!b) return;
  const c = b.closest("[data-env]"), env = c.dataset.env, err = c.querySelector(".env-erreur"), nom = c.dataset.titre; // the Deployment tab's sheet, named by its address
  const question = t("Serve the previous version of {0} again? It is checked from this PC right after.", [nom]);
  const preuve = "prudence" in c.dataset ? await preuveMdp(question + " " + t("Retype Athanor's password."), { ok: t("Go back") }, question) : (await confirmer(question, { ok: t("Go back") })) ? {} : false;
  if (preuve === false) return;
  b.disabled = true; err.hidden = true; b.textContent = t("Going back…");
  try {
    const r = await api("projets/" + encodeURIComponent(dep.projet) + "/revenir", "POST", { env, ...preuve }), tpl = document.createElement("template");
    tpl.innerHTML = blocDeploiements(env, { ...(r.deploiement ? { deploiement: true } : {}), protection: c.dataset.protection }, r.deploiements || []);
    c.querySelector("[data-env-deploi]").replaceWith(tpl.content.firstElementChild);
    const d = r.deploiement || {};
    toast(d.etat === "ok" ? t("{0} serves its previous version again.", [nom]) : d.message ? texteMessage(d.message) : t(d.erreur || "Failed"), d.etat === "ok" ? "ok" : "erreur");
  } catch (e) { err.textContent = e.message; err.hidden = false; b.disabled = false; b.textContent = t("Put the previous version back online"); }
});
// the project's GitHub deployment key, made on demand (M119)
function blocCleDeploiement(sites, distant) {
  const cle = Object.values(sites).some((e) => e.cle_deploiement);
  if (!cle && !((etat.vue || {}).github || {}).lie) return ""; // S7 (M317): no GitHub repository, no key to offer
  return `<div class="env-cle" data-env-cle-bloc><h3>${t("Deployment key")}</h3>
    <p class="petit">${cle ? `${ic("ok")} ${t("Created by Athanor, read-only on the repository")}` : t("A read-only key on the project's GitHub repository, kept in the vault: the servers use it to fetch the code.")}</p>
    ${cle || distant ? "" : `<button type="button" class="btn btn-petit" data-env-cle>${t("Create the deployment key")}</button>`}
    <p class="petit attention env-erreur" role="alert" hidden></p></div>`;
}
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "deploiement") return;
  const b = ev.target.closest("[data-env-cle]"); if (!b) return;
  const err = b.closest("[data-env-cle-bloc]").querySelector(".env-erreur");
  b.disabled = true; err.hidden = true;
  try {
    const r = await api("projets/" + encodeURIComponent(dep.projet) + "/cle-deploiement", "POST", {});
    toast(r.deja ? t("The deployment key already exists.") : t("Deployment key created, read-only on {0}.", [r.depot]), "ok"); rendrePage();
  } catch (e) { err.textContent = e.message; err.hidden = false; b.disabled = false; }
});
// C25 C35 C37: what an agent of this PC must not decide is retyped with Athanor's password in this window (a paired
// phone, unlocked with it, passes): {} or {mot_de_passe} for the request, false when cancelled; sinon: asked anyway without the field
async function preuveMdp(texte, options, sinon) {
  const ap = await api("hub/approbations").catch(() => ({}));
  if (ap.appareil_requis && !(etat.vue || {}).distant) return premierMdp(options);
  if (!ap.mot_de_passe_requis) return sinon && !(await confirmer(sinon, options)) ? false : {};
  const mdp = await confirmer(texte, { ...options, mdp: true });
  return mdp === false ? false : { mot_de_passe: mdp };
}
// premierMdp: no password yet (a fresh install), so the proof cannot be made: the password is chosen right here,
// instead of a dead end pointing to Options; the server keeps its first-password checks (no agent running, 12 characters)
async function premierMdp(options) {
  const mdp = await confirmer(t("This needs a password for Athanor, so that no program of this PC can do it in your place. Choose one now (12 characters at least) and keep it: Athanor asks for it before sensitive actions and to open the keys of your servers."),
    { ...options, mdp: true, titre: t("Choose a password"), ok: t("Save and continue") });
  if (mdp === false) return false;
  if (!(await action(api("mot-de-passe", "POST", { ancien: "", nouveau: mdp })))) return false;
  rafraichir();
  return { mot_de_passe: mdp };
}
async function changerAcces(corps) {
  const infraRefusee = corps.action === "ajouter" && acc.refusee && ((cof.d && cof.d.entrees) || []).some((x) => x.id === corps.entree && x.portee === "infra");
  if (!infraRefusee && (corps.action === "ajouter" || (corps.action === "forcer" && corps.forcer))) { // the server refuses an infra key in native mode before any password
    const p = await preuveMdp(t("Giving a key to a project: retype Athanor's password."), { ok: t("Give the key") });
    if (!p) return rendrePage();
    corps = { ...corps, ...p };
  }
  const r = await action(api("acces", "POST", { projet: acc.projet, ...corps }));
  rendrePage(); // an error re-renders too: the box goes back to what the server holds
  return r;
}
// the ticked boxes wait for Save, which asks the password once for every key given (owner's note, 2026-11-17)
const majAttenteAcces = () => { const b = $("#acc-attente"); if (b) b.hidden = !Object.keys(acc.attente).length; };
async function enregistrerAcces() {
  const infra = (id) => acc.refusee && ((cof.d && cof.d.entrees) || []).some((x) => x.id === id && x.portee === "infra");
  const l = Object.entries(acc.attente).map(([k, oui]) => { const [entree, env] = k.split("|"); return { action: oui ? "ajouter" : "retirer", entree, env }; });
  const preuve = l.some((c) => c.action === "ajouter" && !infra(c.entree)); // the server refuses an infra key in native mode before any password
  const p = preuve ? await preuveMdp(t("Giving a key to a project: retype Athanor's password."), { ok: t("Save the changes") }) : {};
  if (!p) return;
  for (const c of l) {
    const r = await action(api("acces", "POST", { projet: acc.projet, ...c, ...(c.action === "ajouter" ? p : {}) }));
    if (!r && c.action === "ajouter" && !infra(c.entree)) break; // a wrong password is tried once: the rest stays ticked
    delete acc.attente[c.entree + "|" + c.env];
  }
  rendrePage();
}
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "acces") return;
  if (ev.target.closest("[data-acc-enregistrer]")) return enregistrerAcces();
  if (ev.target.closest("[data-acc-annuler]")) { acc.attente = {}; return rendrePage(); }
  const b = ev.target.closest("[data-acc-retirer], [data-acc-importer], [data-acc-donner]"); if (!b) return;
  if (b.dataset.accDonner) { acc.attente[b.dataset.accDonner + "|*"] = true; return enregistrerAcces(); } // as its box ticked then Save
  if (b.dataset.accRetirer) { const [entree, env] = b.dataset.accRetirer.split("|"); return changerAcces({ action: "retirer", entree, env }); }
  b.disabled = true;
  const r = await action(api("coffre/migration", "POST")); if (r) toast(t("{0} keys imported.", [r.importees]), "ok");
  rendrePage();
});
$("#page").addEventListener("change", (ev) => {
  if (etat.page !== "acces") return;
  const x = ev.target;
  if (x.dataset.accCase) { const k = x.dataset.accCase; if (k in acc.attente) delete acc.attente[k]; else acc.attente[k] = x.checked; return majAttenteAcces(); }
  if (x.matches("[data-acc-forcer]")) return forcerInfraNatif(x.checked);
  if (x.dataset.accVar) { const [entree, env] = x.dataset.accVar.split("|"); return changerAcces({ action: "renommer", entree, env, variable: x.value.trim() }); }
});
// native Windows mode: infra entries need a confirmed, logged "force" per project
async function forcerInfraNatif(oui) {
  if (oui && !(await confirmer(t("Once forced, Claude could read, on this PC, the keys of your servers and accounts linked to this project, and the build command of its deployments would run with nothing between it and this PC. Force anyway? This choice is logged."), { ok: t("Force"), danger: true }))) return rendrePage();
  return changerAcces({ action: "forcer", forcer: oui, confirme: oui });
}
$("#page").addEventListener("dragstart", (ev) => {
  const e = ev.target.closest && ev.target.closest("[data-acc-entree]"); if (!e) return;
  ev.dataTransfer.setData("text/plain", e.dataset.accEntree); ev.dataTransfer.effectAllowed = "copy";
});
for (const type of ["dragover", "dragleave", "drop"]) $("#page").addEventListener(type, (ev) => {
  const c = ev.target.closest && ev.target.closest("[data-acc-env]"); if (!c) return;
  if (type !== "dragleave") ev.preventDefault();
  c.classList.toggle("acc-survol", type === "dragover");
  if (type !== "drop") return;
  const entree = ev.dataTransfer.getData("text/plain"), env = c.dataset.accEnv;
  const k = entree + "|" + env, b = $(`[data-acc-case="${CSS.escape(k)}"]`);
  if (entree && b && !c.querySelector(`[data-acc-retirer="${CSS.escape(k)}"]`)) { b.checked = true; acc.attente[k] = true; majAttenteAcces(); } // waits for Save, as a ticked box
});
// --- Vault (Coffre module): the entries of /api/coffre, one tab per family; a secret's value never comes back
const cof = { onglet: "secret", form: null, colle: null, d: { entrees: [], etat: {} }, q: "", cat: "", cats: false }; // colle: {texte, props} of "Paste"; q, cat: the search and the category filter; cats: the Categories panel is open
const TYPES_COFFRE = ["cloudflare", "ssh", "certificat", "github", "aws", "anthropic", "openai", "stripe", "mot_de_passe", "jeton", "smtp", "autre"];
const INFRA_COFFRE = new Set(["cloudflare", "ssh", "certificat", "github", "aws"]); // the scope proposed by type (ARCHITECTURE §Coffre)
// M312d: the notes Athanor itself writes on an entry (in English, for the AI) are shown in the reader's language; one the owner wrote stays as it is
const NOTES_ATHANOR = [[/^Password of the SMTP account (.+)$/, "Password of the SMTP account {0}"], [/^GitHub deployment key of (.+) \(read-only on its repository\)$/, "GitHub deployment key of {0} (read-only on its repository)"],
  [/^Token of the remote Athanor (.+)$/, "Token of the remote Athanor {0}"], [/^Password of the site's protection \(user (.+)\), made by Athanor$/, "Password of the site's protection (user {0}), made by Athanor"]];
const noteCoffre = (n) => { for (const [re, cle] of NOTES_ATHANOR) { const m = re.exec(n || ""); if (m) return t(cle, [m[1]]); } return n || ""; };
const typeCoffre = (x) => ({ ssh: t("SSH key"), certificat: t("Certificate"), mot_de_passe: t("Password"), jeton: t("Token"), smtp: t("SMTP (sending e-mails)"), autre: t("Other"),
  cloudflare: "Cloudflare", github: "GitHub", aws: "AWS", anthropic: "Anthropic", openai: "OpenAI", stripe: "Stripe" })[x] || x;
const entreeCoffre = (id) => (cof.d.entrees || []).find((x) => x.id === id);
// a type whose key comes with its settings: their fields are asked beside the value, and a project given the key
// receives each one under its name (the vault binds them to the value: changing one asks for the value again)
const CHAMPS_TYPE = { smtp: [{ nom: "SMTP_HOST", libelle: "Server", exemple: "smtp.example.com" }, { nom: "SMTP_PORT", libelle: "Port", exemple: "587" },
  { nom: "SMTP_SECURE", libelle: "Encryption", choix: [["false", "STARTTLS (port 587)"], ["true", "TLS (port 465)"]] },
  { nom: "SMTP_USER", libelle: "User name", exemple: "contact@example.com" }, { nom: "SMTP_FROM", libelle: "Sender", exemple: "Shop <contact@example.com>" }] };
// the usual sending servers: choosing one fills in the server, the port and the encryption (still editable)
const SERVICES_SMTP = [["gmail", "Gmail", "smtp.gmail.com", "587", "false"], ["outlook", "Outlook / Microsoft 365", "smtp.office365.com", "587", "false"],
  ["ovh", "OVHcloud", "ssl0.ovh.net", "465", "true"], ["brevo", "Brevo", "smtp-relay.brevo.com", "587", "false"], ["mailgun", "Mailgun", "smtp.mailgun.org", "587", "false"],
  ["sendgrid", "SendGrid", "smtp.sendgrid.net", "587", "false"]];
function champsCoffre(type, x) {
  const l = CHAMPS_TYPE[type]; if (!l) return "";
  const val = (n, d = "") => (((x && x.champs) || []).find((c) => c.nom === n) || { valeur: d }).valeur;
  return `<fieldset class="cof-champs"><legend>${t("Its settings")}</legend>
    ${type === "smtp" ? `<label class="champ"><span>${t("Service")}</span><select id="cof-service"><option value="">${t("Choose to fill in the server…")}</option>${SERVICES_SMTP.map(([id, nom]) => `<option value="${id}">${h(nom)}</option>`).join("")}</select></label>` : ""}
    ${l.map((c) => `<label class="champ"><span>${t(c.libelle)} <code class="muet">${c.nom}</code></span>${c.choix
      ? `<select data-cof-champ="${c.nom}">${c.choix.map(([v, lib]) => `<option value="${v}"${val(c.nom, c.choix[0][0]) === v ? " selected" : ""}>${h(lib)}</option>`).join("")}</select>`
      : `<input type="text" data-cof-champ="${c.nom}" maxlength="500" spellcheck="false" autocomplete="off" value="${h(val(c.nom))}" placeholder="${h(c.exemple)}">`}</label>`).join("")}
    <p class="muet petit m0">${t(type === "smtp" ? "The value below is the account's password (for Gmail, Outlook and Yahoo, an app password). A project given this key receives these settings under their names, beside the password." : "A project given this key receives these settings under their names, beside its value.")}${x ? " " + t("Changing them asks for the value again.") : ""}</p></fieldset>`;
}
const TESTABLES_COFFRE = new Set(["cloudflare", "github", "ssh"]); // the types POST /api/coffre/tester checks
// "Test": the server checks the key and answers {ok, resultat, note} as translation keys, never the value;
// the proposed note fills an empty note field, otherwise a button offers it (the field stays editable)
async function testerCoffre(corps, sortie, champNote) {
  sortie.hidden = false; sortie.innerHTML = `<span class="muet">${t("Testing…")}</span>`;
  const r = await action(api("coffre/tester", "POST", corps));
  if (!r) { sortie.hidden = true; return; }
  const n = r.note ? t(r.note.cle, r.note.args) : "";
  if (n && !champNote.value.trim()) champNote.value = n;
  sortie.innerHTML = `<span class="${r.ok ? "ok" : "echec"}">${r.ok ? ic("ok") : ic("croix")}</span> ${r.resultat.map((m) => h(t(m.cle, m.args))).join("<br>")}`
    + (n && champNote.value.trim() !== n ? ` <button type="button" class="btn btn-petit" data-cof-note="${h(n)}">${t("Use as note")}</button>` : "");
}
// M289: the sheet of a Cloudflare API of the infra vault, what Test learnt (state, zones, rights: fournisseurs.go)
const DROITS_CF = { "dns:lire": "Read DNS records", "dns:écrire": "Change DNS records", ssl: "HTTPS settings", access: "Cloudflare Access (sign-in in front of a site)", certificats: "Origin certificates" };
const ETATS_FOU = { ok: "Works", refuse: "Refused", expire: "Expired", desactive: "Disabled", sans_zone: "No zone", injoignable: "Unreachable" };
const aFiche = (x) => x.famille === "secret" && x.type === "cloudflare" && x.portee === "infra";
function ficheCoffre(x) {
  if (!aFiche(x)) return "";
  const f = (cof.d.fiches || {})[x.id] || {};
  const droits = (l) => l.length ? l.map((d) => `<span class="badge">${h(t(DROITS_CF[d] || d))}</span>`).join("") : `<span class="muet petit">${t("No right seen")}</span>`;
  return `<div class="cof-fiche">
    <div class="ligne m0"><span class="pastille ${f.etat === "ok" ? "travaille" : "attend"}">${t(ETATS_FOU[f.etat] || "Not tested yet")}</span><span class="muet petit croit">${f.teste ? h(t("Tested {0}", [dateLisible(f.teste)])) : t("Press Test to see its zones and rights.")}</span>${(etat.vue || {}).distant ? "" : `<button type="button" class="btn btn-petit" data-cof-fiche="${h(x.id)}">${t("Test")}</button>`}</div>
    ${f.bilan && f.etat !== "ok" ? `<p class="petit m0 fou-bilan">${h(t(f.bilan.cle, f.bilan.args))}</p>` : ""}
    ${(f.zones || []).length ? `<ul class="fou-zones">${f.zones.map((z) => `<li><b>${h(z.nom)}</b><span class="ligne m0">${droits(z.droits || [])}</span></li>`).join("")}</ul>` : ""}
    ${f.etat === "ok" ? "" : `<p class="muet petit m0">${lienGuide("fournisseurs", t("Create a token with the minimum rights"))}</p>`}
  </div>`;
}
function carteCoffre(x) {
  const secret = x.famille === "secret", infra = x.portee === "infra";
  return `<div class="bloc carte-coffre" data-coffre-id="${h(x.id)}">
    <div class="cp-tete"><b class="cp-nom" title="${h(x.nom)}">${h(x.nom)}</b>${secret ? `<span class="badge">${h(typeCoffre(x.type))}</span><span class="badge${infra ? " badge-infra" : ""}" title="${h(infra ? t("Used only by Athanor, never shown to Claude nor to your app; opens only with your password") : t("Read by Claude and your app when a project is given it; reopens on its own on this PC"))}">${infra ? "infra" : "code"}</span>` : ""}
      <details class="menu-coffre"><summary class="btn btn-petit" aria-label="${h(t("Actions"))}">${ic("actions")}</summary><div class="menu-coffre-liste">
        ${secret && TESTABLES_COFFRE.has(x.type) && !aFiche(x) ? `<button type="button" data-cof-tester="${h(x.id)}">${t("Test")}</button>` : ""}<button type="button" data-cof-modifier="${h(x.id)}">${t("Edit")}</button><button type="button" data-cof-remplacer="${h(x.id)}">${t("Replace the value")}</button><button type="button" class="danger" data-cof-supprimer="${h(x.id)}">${t("Delete")}</button>
      </div></details></div>
    <div class="petit cof-valeur">${secret ? `<span class="muet">•••• ${t("saved")}${x.deux_valeurs ? " · " + h(t("two values (older projects)")) : ""}</span>` : `<code>${h(x.valeur)}</code>${x.deux_valeurs ? ` · ${h(t("Second value (older projects)"))} <code>${h(x.prod)}</code>` : ""}`}</div>
    ${(x.champs || []).length ? `<div class="petit cof-champs-vue">${x.champs.map((c) => `<code>${h(c.nom)}</code> ${h(c.valeur)}`).join(" · ")}</div>` : ""}
    <div class="petit cof-note${x.note ? "" : " muet"}" title="${h(noteCoffre(x.note))}">${x.note ? h(noteCoffre(x.note)) : t("No note for Claude")}</div>
    ${ficheCoffre(x)}
    <div class="muet petit">${nomCategorie(x.categorie) ? `<span class="etiquette cof-cat">${h(nomCategorie(x.categorie))}</span> ` : ""}${x.source ? h(x.source.startsWith("serveurs:") ? t(x.type === "mot_de_passe" ? "Password kept for a server" : "Key made for a server") : t("Imported from {0}", [x.source])) + " · " : ""}${h(dateLisible(x.modifie))}</div>
  </div>`;
}
// the scope in detail: who sees the value (both scopes can be named with @)
const aidePortee = () => `<p class="m0">${t("{0}: {1}", [`<b>${t("code — read by Claude and your app")}</b>`, t("the keys your project uses in its own code (Stripe, OpenAI, SMTP…). Given to a project, the value goes into its secrets while Claude builds it, and to the app once deployed. It reopens on its own when Athanor starts.")])}</p>
  <p class="m0">${t("{0}: {1}", [`<b>${t("infra — used only by Athanor, never shown")}</b>`, t("the keys that manage your servers and accounts (a server's SSH key, a Cloudflare token, a GitHub deployment key). Neither Claude nor your app ever receives the value: when Claude needs to act (connect to a server, change a DNS record), it asks Athanor, which does it with the key and writes it in the audit log. It opens only with Athanor's password.")])}</p>
  <p class="m0 muet">${t("Either way you can name the key with @: the scope only decides who sees its value. Does your app need it in its code? Then code. Is it to manage a server or an account? Then infra. The type you choose proposes the right one.")}</p>`;
// the add/edit form: a secret's field stays empty ("•••• saved"), typing in it replaces the value
function formulaireCoffre() {
  const x = cof.form.id && entreeCoffre(cof.form.id);
  if (cof.form.id && !x) { cof.form = null; return ""; }
  const secret = (x ? x.famille : cof.onglet) === "secret", mdp = cof.d.etat.mot_de_passe;
  const type = x ? x.type : secret ? "jeton" : "autre", portee = x ? x.portee : "code", deux = !!(x && x.deux_valeurs);
  return `<form class="bloc cof-form" id="cof-form" autocomplete="off">
    <h2>${x ? h(x.nom) : secret ? t("New secret") : t("New variable")}</h2>
    <label class="champ"><span>${t("Name")}</span><input type="text" id="cof-nom" maxlength="100" spellcheck="false" value="${h(x ? x.nom : "")}" placeholder="${secret ? "CLOUDFLARE_API_TOKEN" : "NODE_ENV"}"></label>
    ${(etat.categoriesAPI || []).length ? `<label class="champ"><span>${t("Category")}</span><select id="cof-categorie">${optionsCategories(x ? x.categorie : cof.cat, "No category")}</select></label>` : ""}
    ${secret ? `<div class="cof-choix">
      <label class="champ"><span>${t("Type")}</span><select id="cof-type">${TYPES_COFFRE.map((y) => `<option value="${y}"${y === type ? " selected" : ""}>${h(typeCoffre(y))}</option>`).join("")}</select></label>
      <div class="champ-bloc"><div class="champ-titre"><span id="cof-portee-nom">${t("Scope")}</span><button type="button" class="btn-info" data-cof-portee-info aria-expanded="false" aria-controls="cof-portee-aide" aria-label="${h(t("What does the scope change?"))}" title="${h(t("What does the scope change?"))}">i</button></div>
        <select id="cof-portee" aria-labelledby="cof-portee-nom" aria-describedby="cof-portee-aide"><option value="code">${t("code — read by Claude and your app")}</option><option value="infra"${portee === "infra" ? " selected" : ""}${mdp ? "" : " disabled"}>${t("infra — used only by Athanor, never shown")}</option></select></div>
    </div>
    <div class="cof-portee-aide petit" id="cof-portee-aide" hidden>${aidePortee()}</div>${mdp ? "" : `<p class="muet petit">${t("The infra scope needs a password for Athanor.")} <a href="#options@bloc-verrou">${t("Settings › Options › Lock")}</a></p>`}` : ""}
    ${secret ? `<div id="cof-champs-zone">${champsCoffre(type, x)}</div>` : ""}
    <label class="champ"><span>${t("Note for Claude")}</span><textarea id="cof-note" rows="2" maxlength="2000" placeholder="${h(t("What it is for, e.g. DNS of example.org"))}">${h(x ? x.note : "")}</textarea></label>
    <label class="champ"><span>${t("Value")}</span><input type="${secret ? "password" : "text"}" id="cof-valeur" autocomplete="new-password" spellcheck="false" value="${h(x && !secret ? x.valeur : "")}" placeholder="${x && secret ? "•••• " + h(t("saved")) : ""}"></label>
    ${deux ? `<label class="petit cof-deux"><input type="checkbox" id="cof-deux" checked> ${t("Keep the second value (older projects)")}</label>
    <div id="cof-prod-bloc"><label class="champ"><span>${t("Second value (older projects)")}</span><input type="${secret ? "password" : "text"}" id="cof-prod" autocomplete="new-password" spellcheck="false" value="${h(!secret && x.prod || "")}" placeholder="${secret ? "•••• " + h(t("saved")) : ""}"></label>
      <p class="muet petit">${t("Only the production site of an older project gets the second value; everything else gets the first.")}</p></div>` : ""}
    ${x && secret ? `<p class="muet petit">${t("The value is never shown again: type a new one to replace it, or leave the field empty.")}</p>` : ""}
    ${x && secret && TESTABLES_COFFRE.has(x.type) ? `<div class="cof-test-bloc">
      ${x.type === "ssh" ? `<label class="champ"><span>${t("Server to try (optional)")}</span><input type="text" id="cof-hote" maxlength="255" spellcheck="false" placeholder="example.org:22"></label>` : ""}
      <div class="ligne m0"><button type="button" class="btn" data-cof-test>${t("Test")}</button><span class="muet petit">${t("Athanor checks the key with its service and proposes a note for Claude.")}</span></div>
      <div class="petit cof-resultat" id="cof-test" aria-live="polite" hidden></div></div>` : ""}
    <div class="ligne"><button type="submit" class="btn btn-primaire">${x ? t("Save") : t("Add")}</button><button type="button" class="btn" data-cof-annuler>${t("Cancel")}</button></div>
  </form>`;
}
// "Paste": the text is analysed by the server, which proposes entries (never a value); saving sends the text back
function formulaireColle() {
  const c = cof.colle, mdp = cof.d.etat.mot_de_passe;
  const ligne = (p, i) => `<div class="cof-prop" data-cof-prop="${i}">
    <label class="ligne m0"><input type="checkbox" class="cof-garder" checked aria-label="${h(t("Keep"))}"><b>${h(p.famille === "secret" ? t("Secret") : t("Variable"))}</b></label>
    <input type="text" class="cof-p-nom" maxlength="100" spellcheck="false" value="${h(p.nom)}" aria-label="${h(t("Name"))}">
    ${p.famille === "secret" ? `<select class="cof-p-type" aria-label="${h(t("Type"))}">${TYPES_COFFRE.map((y) => `<option value="${y}"${y === p.type ? " selected" : ""}>${h(typeCoffre(y))}</option>`).join("")}</select>
    <select class="cof-p-portee" aria-label="${h(t("Scope"))}"><option value="code">${t("code — read by Claude and your app")}</option><option value="infra"${p.portee === "infra" ? " selected" : ""}${mdp ? "" : " disabled"}>${t("infra — used only by Athanor, never shown")}</option></select>` : ""}
    <code class="petit">${h(p.indice)}</code>
    <input type="text" class="cof-p-note" maxlength="2000" placeholder="${h(t("Note for Claude"))}" aria-label="${h(t("Note for Claude"))}">
    ${p.famille === "secret" ? `<button type="button" class="btn btn-petit" data-cof-p-tester>${t("Test")}</button><div class="petit cof-resultat" aria-live="polite" hidden></div>` : ""}
  </div>`;
  return `<form class="bloc cof-form" id="cof-colle" autocomplete="off">
    <h2>${t("Paste")}</h2>
    <label class="champ"><span>${t("A .env block, an MCP configuration, a token or a key: Athanor recognises what it is.")}</span>
      <textarea id="cof-texte" rows="4" spellcheck="false" autocomplete="off">${h(c.texte || "")}</textarea></label>
    ${c && c.props ? c.props.length ? `<div class="cof-props">${c.props.map(ligne).join("")}</div>` : `<p class="muet">${t("Nothing to save was found in this text.")}</p>` : ""}
    <div class="ligne">${c && c.props && c.props.length ? `<button type="submit" class="btn btn-primaire" data-cof-enregistrer>${t("Save")}</button><button type="button" class="btn" data-cof-analyser>${t("Recognise")}</button>` : `<button type="submit" class="btn btn-primaire" data-cof-analyser>${t("Recognise")}</button>`}<button type="button" class="btn" data-cof-annuler>${t("Cancel")}</button></div>
  </form>`;
}
async function analyserColle() {
  const texte = $("#cof-texte").value;
  if (!texte.trim()) return;
  const r = await action(api("coffre/coller", "POST", { texte }));
  if (r) { cof.colle = { texte, analyse: texte, props: r.propositions || [] }; rendrePage(); }
}
// M288: the Categories panel: one small form per category (its name, typed in place, renames it), then the new one
function panneauCategories() {
  const cats = etat.categoriesAPI || [], n = (id) => (cof.d.entrees || []).filter((x) => x.categorie === id).length;
  const sugg = ["DNS", t("Hosting"), t("E-mail")].filter((s) => !cats.some((c) => c.nom.toLowerCase() === s.toLowerCase()));
  return `<div class="bloc cof-form cof-cats" id="cof-cats">
    <h2>${t("Categories")}</h2>
    ${cats.length ? cats.map((c) => `<form class="cof-cat-ligne" data-cof-cat="${h(c.id)}" autocomplete="off"><input type="text" class="cof-cat-nom" maxlength="50" value="${h(c.nom)}" aria-label="${h(t("Name of the category"))}"><span class="muet petit">${t(pl(n(c.id)) ? "{0} keys" : "{0} key", [n(c.id)])}</span>
      <button type="submit" class="btn btn-petit">${t("Rename")}</button><button type="button" class="btn btn-petit btn-danger" data-cof-cat-supprimer="${h(c.id)}">${t("Delete")}</button></form>`).join("")
      : `<p class="muet petit m0">${t("No category yet: create one to sort your APIs.")}</p>`}
    <form class="cof-cat-ligne" id="cof-cat-form" autocomplete="off"><input type="text" id="cof-cat-nouvelle" maxlength="50" placeholder="${h(t("New category"))}" aria-label="${h(t("New category"))}"><button type="submit" class="btn btn-petit">${t("Create")}</button></form>
    ${sugg.length ? `<p class="petit muet ligne m0" id="cof-cat-sugg">${t("Suggestions:")} ${sugg.map((s) => `<button type="button" class="btn btn-petit" data-cof-cat-sugg="${h(s)}">${h(s)}</button>`).join("")}</p>` : ""}
    <div class="ligne"><button type="button" class="btn" data-cof-categories>${t("Close")}</button></div>
  </div>`;
}
// the cards of the tab kept by the search (name, type or category, as the Go's chercherMentions) and by the category filter
function grilleCoffre() {
  const tous = (cof.d.entrees || []).filter((x) => x.famille === cof.onglet), q = cof.q.toLowerCase();
  const liste = tous.filter((x) => (!cof.cat || (cof.cat === "sans" ? !nomCategorie(x.categorie) : x.categorie === cof.cat))
    && [x.nom, x.type, typeCoffre(x.type), nomCategorie(x.categorie)].some((v) => (v || "").toLowerCase().includes(q))).sort((a, b) => a.nom.localeCompare(b.nom));
  return liste.length ? `<div class="grille-projets">${liste.map(carteCoffre).join("")}</div>`
    : `<div class="vide">${tous.length ? t("Nothing matches.") : cof.onglet === "secret" ? t("No secret yet.") : t("No variable yet.")}</div>`;
}
function filtrerCoffre(q, cat) { cof.q = q; cof.cat = cat; $("#cof-grille").innerHTML = grilleCoffre(); }
pages.coffre = async () => {
  const [d] = await Promise.all([api("coffre"), lireCategories()]); cof.d = d;
  if (cof.cat && cof.cat !== "sans" && !nomCategorie(cof.cat)) cof.cat = ""; // the category of the filter is gone
  const e = d.etat || {}, m = d.migration || {}, entrees = d.entrees || [], n = (f) => entrees.filter((x) => x.famille === f).length;
  const onglet = (f, nom) => `<button type="button" class="${cof.onglet === f ? "actif" : ""}" data-cof-onglet="${f}">${nom} <span class="muet">${n(f)}</span></button>`;
  return `<div class="coffre">
    ${e.mot_de_passe && !e.infra ? `<form class="bloc cof-verrou" id="cof-verrou"><span class="croit">${t("Vault locked: the keys of your servers open only with your password")}</span>
      <span class="ligne m0"><input type="password" id="cof-mdp" autocomplete="current-password" placeholder="${h(t("Password"))}" aria-label="${h(t("Password"))}"><button type="submit" class="btn btn-primaire">${t("Unlock")}</button></span></form>` : ""}
    <div class="ligne cof-tete"><div class="onglets">${onglet("secret", t("Secrets"))}${onglet("variable", t("Variables"))}</div><span class="espace"></span><button type="button" class="btn" data-cof-categories aria-expanded="${cof.cats}">${t("Categories")}</button><button type="button" class="btn" data-cof-coller>${t("Paste")}</button><button type="button" class="btn${cof.form ? "" : " btn-primaire"}" data-cof-ajouter>${t("Add")}</button></div>
    ${e.mot_de_passe ? "" : `<p class="petit attention ligne m0 cof-sans-mdp"><span class="croit">${t("Set a password for Athanor to keep the keys of your servers in the vault.")}</span><a class="btn btn-petit" href="#options@bloc-verrou">${t("Set a password")}</a></p>`}
    ${cof.colle ? formulaireColle() : cof.form ? formulaireCoffre() : cof.cats ? panneauCategories() : ""}
    ${n(cof.onglet) ? choixAPI("cof-q", "Search by name or category", cof.q, cof.cat) : ""}
    <div id="cof-grille">${grilleCoffre()}</div>
    <p class="muet petit cof-explication">${t("Your project keys reopen alone on this PC; the keys of your servers open only with your password, and a copy of the disk opens nothing.")}</p>
    ${m.importees || m.annulee ? `<details class="plus-options"><summary>${t("More options")}</summary>${m.importees ? `<p class="muet petit cof-migration">${t("{0} keys imported from your old files.", [m.importees])} <button type="button" class="btn btn-petit" data-cof-mig-annuler>${t("Undo the import")}</button></p>`
      : `<p class="muet petit cof-migration">${t("Import from your old files undone (the files themselves are unchanged).")} <button type="button" class="btn btn-petit" data-cof-mig-importer>${t("Import again")}</button></p>`}</details>` : ""}
  </div>`;
};
// rendrePage, then the field asked for gets the focus
const rendreCoffre = (champ) => rendrePage().then(() => { const c = champ && document.getElementById(champ); if (c) c.focus(); });
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "coffre") return;
  const b = ev.target.closest("[data-cof-portee-info], [data-cof-onglet], [data-cof-ajouter], [data-cof-env], [data-cof-coller], [data-cof-analyser]:not([type=submit]), [data-cof-annuler], [data-cof-modifier], [data-cof-remplacer], [data-cof-supprimer], [data-cof-tester], [data-cof-fiche], [data-cof-test], [data-cof-p-tester], [data-cof-note], [data-cof-mig-annuler], [data-cof-mig-importer], [data-cof-categories], [data-cof-cat-supprimer], [data-cof-cat-sugg]");
  if (!b) return;
  const d = b.dataset, menu = b.closest("details"); if (menu) menu.open = false;
  if (d.cofPorteeInfo !== undefined) { const z = $("#cof-portee-aide"); z.hidden = !z.hidden; b.setAttribute("aria-expanded", String(!z.hidden)); return; }
  if (d.cofOnglet) { cof.onglet = d.cofOnglet; cof.form = cof.colle = null; return rendrePage(); }
  if (d.cofCategories !== undefined) { cof.cats = !cof.cats; cof.form = cof.colle = null; return rendreCoffre(cof.cats ? "cof-cat-nouvelle" : ""); }
  if (d.cofCatSugg) { if (await action(api("coffre/categories", "POST", { nom: d.cofCatSugg }))) rendreCoffre("cof-cat-nouvelle"); return; }
  if (d.cofCatSupprimer) { // its entries stay in the vault: the Go takes them out of the category
    const nom = nomCategorie(d.cofCatSupprimer);
    if (!await confirmer(t("Delete the category {0}? Its entries stay in the vault, without category.", [nom]), { danger: true, ok: t("Delete") })) return;
    if (await action(api("coffre/categories/" + encodeURIComponent(d.cofCatSupprimer), "DELETE"))) { toast(t("{0} deleted.", [nom]), "ok"); rendreCoffre("cof-cat-nouvelle"); }
    return;
  }
  if (d.cofMigAnnuler !== undefined) {
    if (!await confirmer(t("Remove the {0} keys imported from your old files? The old files stay as they are.", [cof.d.migration.importees]), { danger: true, ok: t("Undo the import") })) return;
    const r = await action(api("coffre/migration/annuler", "POST")); if (r) { toast(t("{0} keys removed from the vault.", [r.retirees]), "ok"); rendrePage(); }
    return;
  }
  if (d.cofMigImporter !== undefined) {
    const r = await action(api("coffre/migration", "POST")); if (r) { toast(t("{0} keys imported.", [r.importees]), "ok"); rendrePage(); }
    return;
  }
  if (d.cofAnnuler !== undefined) { cof.form = cof.colle = null; return rendrePage(); }
  if (d.cofColler !== undefined) { cof.form = null; cof.cats = false; cof.colle = {}; return rendreCoffre("cof-texte"); }
  if (d.cofAnalyser !== undefined) return analyserColle();
  if (d.cofAjouter !== undefined) { cof.form = {}; cof.colle = null; cof.cats = false; return rendreCoffre("cof-nom"); }
  if (d.cofNote !== undefined) { (b.closest("[data-cof-prop]")?.querySelector(".cof-p-note") || $("#cof-note")).value = d.cofNote; return b.remove(); }
  if (d.cofPTester !== undefined) {
    const l = b.closest("[data-cof-prop]"), type = l.querySelector(".cof-p-type");
    return testerCoffre({ texte: cof.colle.analyse, i: +l.dataset.cofProp, type: type && type.value }, l.querySelector(".cof-resultat"), l.querySelector(".cof-p-note"));
  }
  if (d.cofFiche) { // M289: Test on the card of a Cloudflare API; its sheet (zones, rights) is read again with the page
    b.disabled = true; b.textContent = t("Testing…");
    const r = await action(api("coffre/tester", "POST", { id: d.cofFiche }));
    if (r) toast(r.resultat.map((m) => t(m.cle, m.args)).join(" "), r.ok ? "ok" : "erreur");
    return rendrePage();
  }
  if (d.cofTester) { cof.form = { id: d.cofTester }; cof.colle = null; cof.cats = false; await rendreCoffre("cof-note"); }
  if (d.cofTester || d.cofTest !== undefined) {
    const hote = $("#cof-hote");
    return testerCoffre({ id: cof.form.id, type: $("#cof-type").value, hote: hote ? hote.value.trim() : "" }, $("#cof-test"), $("#cof-note"));
  }
  if (d.cofModifier || d.cofRemplacer) { cof.form = { id: d.cofModifier || d.cofRemplacer }; cof.colle = null; cof.cats = false; return rendreCoffre(d.cofRemplacer ? "cof-valeur" : "cof-nom"); }
  const x = entreeCoffre(d.cofSupprimer); if (!x) return;
  if (!await confirmer(t("Delete {0} from the vault? This cannot be undone.", [x.nom]), { danger: true, ok: t("Delete") })) return;
  if (await action(api("coffre/" + encodeURIComponent(x.id), "DELETE"))) { if (cof.form && cof.form.id === x.id) cof.form = null; toast(t("{0} deleted.", [x.nom]), "ok"); rendrePage(); }
});
// a type proposes its scope (infra only when Athanor has a password)
$("#page").addEventListener("input", (ev) => {
  if (ev.target.id === "cof-texte" && cof.colle) cof.colle.texte = ev.target.value;
});
$("#page").addEventListener("change", (ev) => {
  if (ev.target.matches(".cof-p-type")) {
    const p = ev.target.parentElement.querySelector(".cof-p-portee"), infra = INFRA_COFFRE.has(ev.target.value) && !p.querySelector('[value="infra"]').disabled;
    p.value = infra ? "infra" : "code";
  }
  if (ev.target.id === "cof-deux") return void ($("#cof-prod-bloc").hidden = !ev.target.checked);
  if (ev.target.id === "cof-service") {
    const sv = SERVICES_SMTP.find(([id]) => id === ev.target.value);
    if (sv) [["SMTP_HOST", sv[2]], ["SMTP_PORT", sv[3]], ["SMTP_SECURE", sv[4]]].forEach(([n, v]) => { const c = $(`[data-cof-champ="${n}"]`); if (c) c.value = v; });
    return;
  }
  if (ev.target.id !== "cof-type") return;
  const p = $("#cof-portee"), infra = INFRA_COFFRE.has(ev.target.value) && !p.querySelector('[value="infra"]').disabled;
  p.value = infra ? "infra" : "code";
  const z = $("#cof-champs-zone"); if (z) z.innerHTML = champsCoffre(ev.target.value, cof.form && cof.form.id && entreeCoffre(cof.form.id));
});
$("#page").addEventListener("submit", async (ev) => {
  if (etat.page !== "coffre") return;
  ev.preventDefault();
  if (ev.target.id === "cof-verrou") {
    const champ = $("#cof-mdp"), mdp = champ.value, r = await action(api("deverrouiller", "POST", { mot_de_passe: mdp }));
    if (r) { champ.value = ""; rendrePage(); if (r.changer_mdp) exigerNouveauMdp(mdp); }
    return;
  }
  if (ev.target.id === "cof-colle") {
    const c = cof.colle; // a text changed since its analysis is analysed again, never saved with the old proposals
    if (!c.props || !c.props.length || c.texte !== c.analyse || ev.submitter && ev.submitter.dataset.cofAnalyser !== undefined) return analyserColle();
    const enregistrer = [...document.querySelectorAll("[data-cof-prop]")].filter((l) => l.querySelector(".cof-garder").checked).map((l) => {
      const q = (c) => l.querySelector(c), o = { i: +l.dataset.cofProp, nom: q(".cof-p-nom").value.trim(), note: q(".cof-p-note").value.trim() };
      if (q(".cof-p-type")) { o.type = q(".cof-p-type").value; o.portee = q(".cof-p-portee").value; }
      return o;
    });
    if (!enregistrer.length) return;
    const r = await action(api("coffre/coller", "POST", { texte: c.analyse, enregistrer }));
    if (!r) return;
    cof.colle = null; // the pasted text leaves the page
    toast(r.entrees.length === 1 ? t("{0} added.", [r.entrees[0].nom]) : t("{0} entries added.", [r.entrees.length]), "ok");
    return rendrePage();
  }
  if (ev.target.matches(".cof-cat-ligne")) { // a category made, or renamed in place
    const id = ev.target.dataset.cofCat || "", nom = ev.target.querySelector("input").value.trim();
    if (!nom || nom === nomCategorie(id)) return;
    const r = await action(api("coffre/categories" + (id ? "/" + encodeURIComponent(id) : ""), "POST", { nom }));
    if (r) { toast(id ? t("{0} saved.", [r.nom]) : t("{0} added.", [r.nom]), "ok"); rendreCoffre("cof-cat-nouvelle"); }
    return;
  }
  if (ev.target.id !== "cof-form") return;
  const x = cof.form.id && entreeCoffre(cof.form.id), secret = (x ? x.famille : cof.onglet) === "secret";
  const corps = { nom: $("#cof-nom").value.trim(), note: $("#cof-note").value.trim() }, valeur = $("#cof-valeur").value, categorie = $("#cof-categorie");
  if (categorie && categorie.value !== ((x && x.categorie) || "")) corps.categorie = categorie.value;
  if (secret) { corps.type = $("#cof-type").value; corps.portee = $("#cof-portee").value; }
  const champs = [...document.querySelectorAll("#cof-form [data-cof-champ]")].map((c) => ({ nom: c.dataset.cofChamp, valeur: c.value.trim() })).filter((c) => c.valeur);
  if (secret && (champs.length || (x && (x.champs || []).length))) corps.champs = champs; // none left: the fields go
  if (!x) { corps.famille = cof.onglet; if (!secret) corps.type = "autre"; }
  if (!x || (secret ? valeur !== "" : valeur !== x.valeur)) corps.valeur = valeur; // an empty secret field keeps the value
  if (x && x.deux_valeurs) { // an older entry's second value: kept, replaced, or dropped (one value everywhere)
    const prod = $("#cof-prod").value;
    if (!$("#cof-deux").checked) corps.prod = "";
    else if (secret ? prod !== "" : prod !== (x.prod || "")) corps.prod = prod;
  }
  if (x && x.portee === "infra" && corps.portee === "code") { // C35: code reopens alone on this PC
    const p = await preuveMdp(t("Moving a key from infra to code: retype Athanor's password."), { ok: t("Move to code") });
    if (!p) return;
    Object.assign(corps, p);
  }
  const r = await action(api(x ? "coffre/" + encodeURIComponent(x.id) : "coffre", "POST", corps));
  if (!r) return;
  $("#cof-valeur").value = ""; cof.form = null; // the page is rendered again: the second value's field goes with it
  toast(x ? t("{0} saved.", [r.nom]) : t("{0} added.", [r.nom]), "ok"); rendrePage();
});

// "error: <English message>" written by the Go: shown in the page's language (other results are codes)
function resultatAudit(r) {
  const m = /^error: (.*)$/s.exec(r); if (m) return t("error: {0}", [t(m[1])]);
  const o = /^(.*) · error: (.*)$/s.exec(r); if (o) return resultatAudit(o[1]) + " · " + t("error: {0}", [t(o[2])]); // a tool's error after its arguments and output (N11)
  const c = /^(lancée|refusée|échec) : (.*)$/s.exec(r);
  if (c) { // a home card's outcome: its message key, then its arguments
    const [cle, ...args] = c[2].split(" | ");
    return t("{0}: {1}", [t({ "lancée": "Launched", "refusée": "Refused" }[c[1]] || "Failed"), t(cle, args.map((x) => t(x)))]);
  }
  // M313a2 (R2): a tool's arguments are read as "name: value", never as raw JSON (a cut one stays as written)
  if (r.startsWith("{")) for (let i = r.indexOf("}"); i >= 0; i = r.indexOf("}", i + 1)) { // the object, then " · code 0 · output"
    try { return Object.entries(JSON.parse(r.slice(0, i + 1))).map(([k, v]) => t("{0}: {1}", [k, typeof v === "object" ? JSON.stringify(v) : v])).join(" · ") + r.slice(i + 1); } catch (e) { /* not the end of the object yet */ }
  }
  // a message Athanor knows, alone or after a name ("Account → address : message"), is said in the page's language
  if (dictionnaireCourant[r] !== undefined) return t(r);
  for (let i = r.indexOf(": "); i >= 0; i = r.indexOf(": ", i + 1)) { const fin = r.slice(i + 2); if (dictionnaireCourant[fin] !== undefined) return r.slice(0, i + 2) + t(fin); }
  return r;
}
const actionAudit = (a) => a.replace(/^(chat d'accueil : )(.+?)( \(.*\))$/s, (_, p, q, s) => p + t(q) + s);
// --- Audit log (#audit): what the modules asked, answered and did, newest first; read only (also from a paired device)
const aud = { f: { mois: "", projet: "", type: "", q: "" }, pages: 1, verif: null };
const TYPES_AUDIT = { demande: "Requests", reponse: "Answers", evenement: "Events" };
const RAISONS_AUDIT = { modifiee: "changed", retiree: "removed", inseree: "inserted", illisible: "unreadable" };
const quiAudit = (x) => x === "fenetre" ? t("window") : x === "hub" ? "hub" : x && x.startsWith("appareil:") ? t("device {0}", [x.slice(9)])
  : t((etat.hubModules || []).find((m) => m.id === x)?.nom || x || "?"); // a module by its name (dev: Studio); the hub itself stays "hub", not its home page
function ligneAudit(l, lang) {
  const d = new Date(l.t), heure = isNaN(d) ? l.t : d.toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" });
  const qui = [l.mission, l.agent].filter(Boolean).join(" · ");
  return `<li class="aud-ligne aud-${h(l.type)}"><span class="muet aud-heure">${h(heure)}</span>
    <span class="aud-texte"><b>${h(quiAudit(l.de))}</b> → ${h(quiAudit(l.vers))}${l.projet ? ", " + h(l.projet) : ""} : <code>${h(actionAudit(l.action || l.type))}</code>${l.resultat ? " — " + h(resultatAudit(l.resultat)) : ""}${qui ? ` <span class="muet">(${h(qui)})</span>` : ""}</span>
    <span class="muet petit aud-n" title="${h(l.id)}">#${l.n}</span></li>`;
}
// --- Servers (#serveurs): inventory cards and the add wizard (address → fingerprint to confirm → one of three ways)
const srv = { aj: null, texte: "", ouvertes: new Set() }; // aj: the wizard ({etape: "adresse" | "empreinte" | "cle" | "coupure", …}), kept across renders
// M244k2: Ignore permissions shown wherever the server is, not only in its assistant's panel
const etatServeur = (e) => [{ ok: t("Reachable"), injoignable: t("Unreachable"), empreinte_changee: t("Host fingerprint changed") }[e] || t("Waiting for its key"), "pastille " + (e === "ok" ? "travaille" : "attend")];
const pastilleServeur = (x) => { const [txt, cls] = etatServeur(x.etat); return `<span class="${cls}" data-srv-etat="${h(x.id)}">${txt}</span>`; };
// M313b4: while a Servers page is shown, the hub asks each server's SSH port (30 s apart at most); only the
// pill is rewritten, never the page: an open form or an unfolded task stays as it is
async function majEtatServeurs() {
  const r = await api("serveurs").catch(() => null);
  for (const x of (r || {}).serveurs || []) {
    const p = document.querySelector(`[data-srv-etat="${CSS.escape(x.id)}"]`), [txt, cls] = etatServeur(x.etat);
    if (p && p.textContent !== txt) { p.textContent = txt; p.className = cls; }
  }
}
function carteServeur(x, fiche, envs, santeSites) {
  const f = fiche || {};
  const tourne = [...(f.conteneurs || []).filter((c) => /^(up|running)/i.test(c.etat)).map((c) => c.nom), ...(f.services || [])];
  const resume = !fiche ? t("Its sheet is not made yet.")
    : tourne.length ? t("Running: {0}", [tourne.slice(0, 6).join(", ") + (tourne.length > 6 ? " +" + (tourne.length - 6) : "")]) : t("Nothing seen running.");
  return `<div class="bloc carte-serveur" data-srv-id="${h(x.id)}">
    <div class="cp-tete"><a class="cp-nom" href="#serveur/${encodeURIComponent(x.id)}"><b>${h(x.nom)}</b></a>${pastilleServeur(x)}</div>
    <div class="muet petit"><code>${h(x.utilisateur)}@${h(x.hote)}${x.port === 22 ? "" : ":" + x.port}</code>${f.systeme && f.systeme.nom ? " · " + h(f.systeme.nom) : ""}</div>
    ${(x.roles || []).includes("prod") ? `<div class="ligne m0"><span class="badge badge-infra">${t("Production")}</span></div>` : ""}
    <div class="petit srv-tourne" title="${h(tourne.join(", "))}">${h(resume)}</div>
    ${(envs || []).length ? `<div class="ligne m0 petit srv-sante">${envs.map((pe) => { const st = ((santeSites || {}).envs || {})[pe], [icone, et] = ETATS_SANTE[st] || ["", "Not checked yet"];
      const [p, e] = pe.split("/"), nom = e && e !== "site" ? `${p} (${e})` : p; // the project's one deployment: its internal name "site" is never shown
      return `<span class="badge srv-sante-${h(st || "aucun")}" title="${h(t(et))}">${icone ? ic(icone) : "·"} ${h(nom)}</span>`; }).join("")}</div>` : ""}
    <div class="muet petit">${x.vu ? h(t("Seen {0}", [dateLisible(x.vu)])) : h(t("Added {0}", [dateLisible(x.cree)]))}</div>
    ${x.etat !== "inconnu" && (!(etat.vue || {}).distant || srv.termDistance) ? `<div class="ligne m0"><a class="btn btn-petit" href="#terminal/${encodeURIComponent(x.id)}" data-srv-connecter>${t("Connect")}</a></div>` : ""}
    ${x.etat === "inconnu" && !(etat.vue || {}).distant ? `<div class="ligne m0"><button type="button" class="btn btn-petit btn-primaire" data-srv-verifier="${h(x.id)}">${t("Verify")}</button><span class="muet petit">${t("once its public key is on the server")}</span></div>` : ""}
  </div>`;
}
// what the vault lets the wizard do: no password for Athanor, or locked (null from a paired device)
function messagesCoffreServeurs(c) {
  const e = (c || {}).etat || {};
  if (!c) return "";
  if (!e.mot_de_passe) return `<p class="bloc petit attention srv-msg">${t("No password for Athanor: the keys of your servers need one (they open only with it).")} <a href="#options@bloc-verrou">${t("Settings › Options › Lock")}</a></p>`;
  if (!e.infra) return `<form class="bloc cof-verrou" id="srv-verrou"><span class="croit">${t("Vault locked: the keys of your servers open only with your password")}</span>
      <span class="ligne m0"><input type="password" id="srv-deverrou" autocomplete="current-password" placeholder="${h(t("Password"))}" aria-label="${h(t("Password"))}"><button type="submit" class="btn btn-primaire">${t("Unlock")}</button></span></form>`;
  return "";
}
function assistantServeur(c) {
  const a = srv.aj, cles = ((c || {}).entrees || []).filter((e) => e.famille === "secret" && e.type === "ssh"), v = etat.vue || {};
  if (a.etape === "cle") return `<div class="bloc cof-form srv-form" id="srv-cle">
    <h2>${h(t("Put this key on {0}", [a.serveur.nom]))}</h2>
    <p class="petit">${t("Athanor made a key for this server and keeps its private part in the vault. Add its public part to the server, then press Verify.")}</p>
    <label class="champ"><span>${t("Public key")}</span><textarea readonly rows="2" class="code" id="srv-public">${h(a.public)}</textarea></label>
    <div class="ligne m0"><button type="button" class="btn btn-petit" data-srv-copier="srv-public">${t("Copy")}</button></div>
    <label class="champ"><span>${h(t("Or run this command on the server (as {0})", [a.serveur.utilisateur]))}</span><textarea readonly rows="3" class="code" id="srv-commande">${h(a.commande)}</textarea></label>
    <div class="ligne m0"><button type="button" class="btn btn-petit" data-srv-copier="srv-commande">${t("Copy")}</button></div>
    <div class="ligne"><button type="button" class="btn btn-primaire" data-srv-verifier="${h(a.serveur.id)}">${t("Verify")}</button><button type="button" class="btn" data-srv-fermer>${t("Later")}</button></div>
  </div>`;
  if (a.etape === "coupure") return `<div class="bloc cof-form srv-form" id="srv-coupure">
    <h2>${h(t("{0} added", [a.serveur.nom]))}</h2>
    <p class="petit">${t("Athanor now connects with its own key; your password was not kept. Cut password logins on this server? Nobody could then try passwords on it (recommended).")}</p>
    <div class="ligne"><button type="button" class="btn btn-primaire" data-srv-couper="${h(a.serveur.id)}">${t("Cut password logins")}</button><button type="button" class="btn" data-srv-fermer>${t("Later")}</button></div>
  </div>`;
  const empreinte = a.etape === "empreinte", fige = empreinte ? " readonly" : "";
  return `<form class="bloc cof-form srv-form" id="srv-form" autocomplete="off">
    <h2>${t("Add a server")}</h2>
    <div class="cof-choix">
      <label class="champ"><span>${t("Address")}</span><input type="text" id="srv-hote" maxlength="253" spellcheck="false" placeholder="vps.example.org" value="${h(a.hote || "")}"${fige} required></label>
      <label class="champ"><span>${t("Port")}</span><input type="number" id="srv-port" min="1" max="65535" value="${a.port || 22}"${fige}></label>
      <label class="champ"><span>${t("User")}</span><input type="text" id="srv-utilisateur" maxlength="32" spellcheck="false" placeholder="root" value="${h(a.utilisateur || "")}"${fige} required></label>
      <label class="champ"><span>${t("Name (optional)")}</span><input type="text" id="srv-nom" maxlength="100" placeholder="${h(t("e.g. Production VPS"))}" value="${h(a.nom || "")}"></label>
    </div>
    ${empreinte ? `<div class="srv-empreinte">
      <h3 class="m0">${t("The server's identity")}</h3>
      <p class="petit">${t("An SSH server proves who it is with its host key. Athanor has just read it: below is its fingerprint, a short summary of that key. Once you confirm it, Athanor remembers it and refuses to connect if one day the server shows another one (reinstalled, or someone posing as it).")}</p>
      <p class="m0"><span class="muet petit">${a.typeCle ? h(t("Host key {0}", [a.typeCle])) : t("Key")}</span> <code class="srv-empreinte-valeur">${h(a.empreinte)}</code></p>
      <p class="petit m0">${t("To check it (recommended): run this command on the server, or in your host's web console; its answer must hold the same fingerprint.")}</p>
      <div class="ligne m0"><textarea readonly rows="1" class="code croit" id="srv-empreinte-cmd" aria-label="${h(t("Command to check the fingerprint"))}">${h(a.commande || "for f in /etc/ssh/ssh_host_*_key.pub; do ssh-keygen -lf $f; done")}</textarea><button type="button" class="btn btn-petit" data-srv-copier="srv-empreinte-cmd">${t("Copy")}</button></div>
      <p class="muet petit m0">${t("A server has several host keys (ED25519, ECDSA, RSA): this is the one Athanor will use. The ssh command of your computer may show another one: that is normal.")}</p>
      <label class="radio"><input type="checkbox" id="srv-confirme"${a.confirme ? " checked" : ""} required> ${t("It is my server's fingerprint")}</label>
      <fieldset class="srv-facons"><legend>${t("How should Athanor connect?")}</legend>
        <label class="radio srv-facon"><input type="radio" name="srv-mode" value="generee"${a.mode === "generee" ? " checked" : ""}> <span><b>${t("A new key made by Athanor")}</b><br><span class="muet petit">${t("Give the server's password once and Athanor puts the key there (the password is not kept), or leave it empty to copy the public part onto the server yourself.")}</span></span></label>
        ${a.mode === "generee" ? `<div class="srv-sous"><input type="password" id="srv-mdp-serveur" autocomplete="off" aria-label="${h(t("The server's password (optional, used once)"))}" placeholder="${h(t("The server's password (optional, used once)"))}"></div>` : ""}
        <label class="radio srv-facon"><input type="radio" name="srv-mode" value="mot_de_passe"${a.mode === "mot_de_passe" ? " checked" : ""}> <span><b>${t("The server's password")}</b><br><span class="muet petit">${t("Athanor keeps it in the vault and connects with it. No key is made.")}</span></span></label>
        ${a.mode === "mot_de_passe" ? `<div class="srv-sous"><input type="password" id="srv-mdp-serveur" autocomplete="off" aria-label="${h(t("The server's password"))}" placeholder="${h(t("The server's password"))}" required></div>` : ""}
        <label class="radio srv-facon"><input type="radio" name="srv-mode" value="importee"${a.mode === "importee" ? " checked" : ""}> <span><b>${t("An SSH key you already have")}</b><br><span class="muet petit">${t("Paste its private key or choose its file. Athanor keeps it in the vault.")}</span></span></label>
        ${a.mode === "importee" ? `<div class="srv-sous srv-import">
          <textarea id="srv-cle-importee" rows="4" class="code" spellcheck="false" autocomplete="off" aria-label="${h(t("Private key"))}" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" required></textarea>
          <p class="petit m0" id="srv-cle-chargee" role="status" hidden></p>
          <div class="ligne m0"><label class="btn btn-petit">${t("Choose a file")}<input type="file" id="srv-cle-fichier" class="cache-visuel"></label><input type="password" id="srv-phrase" autocomplete="off" aria-label="${h(t("Passphrase (if the key has one)"))}" placeholder="${h(t("Passphrase (if the key has one)"))}"></div></div>` : ""}
        <label class="radio srv-facon"><input type="radio" name="srv-mode" value="coffre"${a.mode === "coffre" ? " checked" : ""}${cles.length ? "" : " disabled"}> <span><b>${t("A key of the vault")}</b><br><span class="muet petit">${cles.length ? t("An SSH key you already use for this server.") : t("No SSH key in the vault yet.")}</span></span></label>
        ${a.mode === "coffre" && cles.length ? `<div class="srv-sous"><select id="srv-cle-coffre" aria-label="${h(t("A key of the vault"))}">${cles.map((e) => `<option value="${h(e.id)}"${e.id === a.cle ? " selected" : ""}>${h(e.nom)}</option>`).join("")}</select>
          ${v.natif ? `<label class="champ"><span>${t("Athanor's password")}</span><input type="password" id="srv-mdp-athanor" autocomplete="current-password"></label><p class="muet petit">${t("Native Windows mode: any program of this PC can drive this window, so giving an existing server key asks for Athanor's password.")}</p>` : ""}</div>` : ""}
      </fieldset></div>` : `<p class="muet petit">${t("Athanor first reads the server's fingerprint, for you to confirm.")}</p>`}
    <div class="ligne"><button type="submit" class="btn btn-primaire">${empreinte ? t("Add the server") : t("Continue")}</button><button type="button" class="btn" data-srv-fermer>${t("Cancel")}</button></div>
  </form>`;
}
// --- Old missions (M300, 3.0.0 and before): read (state, sentence, journal) at #missions/<id>, deleted on request
const ETATS_MISSION = { preparation: "Being prepared", proposee: "Proposed", acceptee: "Accepted", lancee: "Launched", terminee: "Finished", annulee: "Cancelled", echec: "Failed", en_pause: "Paused", arretee: "Stopped", arret_demande: "Stopping after the milestone" };
const POLITIQUES_MISSION = [["prod", "Ask me for production"], ["tout", "Ask me for everything"], ["autonome", "Autonomous"]];
// raisonEchec (M266): the event that put the mission in echec; the owner's changes after it are "modifiee"
const raisonEchec = (m) => [...(m.historique || [])].reverse().find((x) => x.etat === "echec") || {};
const MISSION_FINIE = ["terminee", "annulee", "echec", "arretee"]; // etatsFinis in Go
// S21 (M319): a mission that was not finished says "No longer followed", not the state it was left in ("Paused" read as
// if it could resume): that state stays in the tooltip
const badgeMission = (m, id) => { const e = t(ETATS_MISSION[m.etat] || m.etat), fini = MISSION_FINIE.includes(m.etat);
  return `<span class="badge${fini ? " mis-etat-" + h(m.etat) : ""}"${id ? ` id="${id}"` : ""}${fini ? "" : ` title="${h(e)}"`}>${h(fini ? e : t("No longer followed"))}</span>`; };
// the @project of its sentence opens that project, when it is still in the list
// shortcut: a project whose name holds a space is not linked, upgrade if old missions named such projects
const phraseMission = (s) => { const noms = projetsVisibles(etat.vue || {}).map((p) => p.nom);
  return h(s).replace(/@([\w-]+(?:\.[\w-]+)*)/g, (tout, n) => noms.includes(n) ? `<a href="#suivi" data-mis-projet="${n}">${tout}</a>` : tout); };
// One old mission (#missions/<id>), read only: its sentence, the state it was left in, its journal
pages.mission = async () => {
  const cheminMission = "missions/" + encodeURIComponent(etat.missionId || ""), d = suivreDonnees(cheminMission, await api(cheminMission));
  etat.missionVue = d;
  if (d.mission.suivie) return `<div class="missions mis-detail"><div class="ligne m0"><a class="btn btn-petit" href="#missions">${ic("gauche")} ${t("Missions")}</a></div>${cadreMission(d.mission)}</div>`; // a mission of 3.1: its frame
  const m = d.mission, titre = (m.carte || {}).titre, fin = m.etat === "echec" ? raisonEchec(m) : {};
  if (etat.missionJournalDe !== m.id) { etat.missionJournalDe = m.id; etat.missionJournalN = 50; }
  return `<div class="missions mis-detail"><div class="ligne m0"><a class="btn btn-petit" href="#missions">${ic("gauche")} ${t("Missions")}</a><span class="espace"></span><button type="button" class="btn btn-petit btn-danger" data-mis-suppr="${h(m.id)}">${t("Delete the mission")}</button></div>
    <div><div class="ligne m0 tuile-tete"><h2 class="m0" id="mis-titre">${titre ? h(titre) : phraseMission(m.phrase)}</h2>${badgeMission(m, "mis-badge")}</div>
      ${titre ? `<p class="muet petit mis-phrase">${phraseMission(m.phrase)}</p>` : ""}${fin.detail ? `<p class="mis-avert" role="note">${h(fin.message ? texteMessage(fin.message) : fin.detail)}</p>` : ""}
      ${MISSION_FINIE.includes(m.etat) ? "" : `<p class="m0" role="note">${t("No longer followed: its project continues on its own.")}</p>`}</div>
    <div id="mission-journal" class="mis-detail">${journalMission(m)}</div>
  </div>`;
};
// a journal parameter said in the page's language: who acted, a state, a policy, an action; names and URLs as they are
// shortcut: a parameter equal to one of these words is translated wherever it stands (an environment named "auto"), fine for the names a card uses
const MOTS_JOURNAL = { fenetre: "from this computer", "emergency stop": "emergency stop", refusee: "refused", expiree: "expired", echec: "failed",
  arretee: "stopped", accord: "after your accord", auto: "automatically", deploiement: "deployment", mission: "launch", plan_serveurs: "Servers plan" };
function motJournal(cle, x) {
  if (cle.startsWith("Policy changed")) return t((POLITIQUES_MISSION.find((p) => p[0] === x) || [, x])[1]);
  if (x.startsWith("appareil:")) return t("from a paired phone");
  if (MOTS_JOURNAL[x]) return t(MOTS_JOURNAL[x]);
  return PREFIXES.some((p) => x.startsWith(p)) ? t(x) : x;
}
const texteJournal = (e) => t(e.cle, (e.params || []).map((x) => motJournal(e.cle, x)));
function ligneJournal(e) {
  const d = new Date(e.t), lang = document.documentElement.lang || "en";
  const quand = d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" }) : d.toLocaleString(lang, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  return `<li class="mis-j-${h(e.niveau)}"><time datetime="${h(e.t)}">${h(quand)}</time><span>${h(texteJournal(e))}</span></li>`;
}
function journalMission(m) {
  const j = [...(m.journal || [])].reverse(), n = etat.missionJournalN || 50;
  return `<section class="bloc" aria-labelledby="mis-journal-titre"><h2 id="mis-journal-titre">${t("Journal")} <span class="muet">${j.length}</span></h2>
      ${j.length ? `<ol class="mis-journal">${j.slice(0, n).map(ligneJournal).join("")}</ol>${j.length > n ? `<button type="button" class="btn btn-petit" id="mis-plus" data-mis-plus>${t("See more")} (${j.length - n})</button>` : ""}`
        : `<p class="muet m0">${t("Nothing in its journal.")}</p>`}
    </section>`;
}
// M261, M302: delete an old mission (mission_supprimer.go): what goes is read first; its project and folder only
// when ticked (unticked by default); nothing is stopped, an old mission is no longer followed
const lienDepot = (d) => /^[\w.-]+\/[\w.-]+$/.test(d) ? `<a href="https://github.com/${h(d)}" target="_blank" rel="noopener noreferrer">${h(d)}</a>` : `<b>${h(d)}</b>`;
async function supprimerMissionUI(id) {
  const d = await api(`missions/${encodeURIComponent(id)}`).catch((e) => { toast(e.message, "erreur"); return null; });
  if (!d) return;
  const a = d.suppression || {};
  const enLigne = ["preparation", "proposee", "acceptee"].includes(d.mission.etat) ? [] : (a.envs || []).filter((e) => e.url);
  const corps = `<div class="mis-suppr">
    <p>${h(t("The mission, its journal and its follow-up files are deleted."))}</p>
    ${a.arrete ? `<p>${h(t("Its work stops first: the project's pilot and its server tasks."))}</p>` : ""}
    ${a.projet ? `<label class="case"><input type="checkbox" data-suppr="projet"${a.dossier_ok ? "" : " disabled"}><span>${h(t("Also remove the project “{0}” from Studio and send its folder to the recycle bin", [a.projet]))}
      ${a.dossier ? `<code class="petit">${h(a.dossier)}</code>` : ""}${a.dossier_non ? `<span class="muet petit">${h(t(a.dossier_non))}</span>` : ""}</span></label>` : ""}
    ${a.depot ? `<p class="muet petit">${h(t("The GitHub repository stays:"))} ${lienDepot(a.depot)}</p>` : ""}
    ${enLigne.length ? `<p class="muet petit">${h(t("What it put online stays on the servers:"))} ${enLigne.map((e) => `${h(e.nom)} <span class="mis-url">${h(e.url)}</span>`).join(", ")}</p>` : ""}</div>`;
  let r = null, enVol = null, arreter = [];
  const fini = () => { toast(t("Mission deleted."), "ok"); if (etat.page !== "missions") location.hash = "#missions"; else return rendrePage(); };
  const choix = await modaleSftp(t("Delete this mission?"), corps, [{ id: "", texte: t("Cancel") }, { id: "ok", texte: t("Delete the mission"), danger: true }], {
    large: true, enCours: t("Deleting…"), valider: async (b, el) => {
      if (b !== "ok") return true;
      enVol = api(`missions/${encodeURIComponent(id)}`, "DELETE", { projet: !!el.querySelector('[data-suppr="projet"]:checked'), arreter }).then((x) => (r = x)).catch((e) => {
        const l = ((e.data && e.data.bloquants) || []).filter((x) => x.arretable);
        if (!el.isConnected) { toast(e.message, "erreur"); return null; }
        erreurModale(el, e.message);
        if (l.length) { arreter = l.map((x) => x.pid); el.querySelector('[data-m="ok"]').dataset.texte = t("Stop them and delete"); }
        return null;
      });
      const ok = !!(await enVol);
      const bouton = el.querySelector('[data-m="ok"]');
      if (!ok && bouton && bouton.dataset.texte) setTimeout(() => { bouton.textContent = bouton.dataset.texte; }); // after the window puts its label back
      return ok;
    } });
  if (choix === "ok" && r) return fini();
  if (enVol) enVol.then((x) => { if (x) fini(); }); // closed while it worked: its end is said here
}
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-mis-suppr]"); if (!b) return;
  ev.preventDefault();
  supprimerMissionUI(b.dataset.misSuppr);
});
document.addEventListener("click", (ev) => {
  const a = ev.target.closest("[data-mis-projet]"); if (!a) return;
  ev.preventDefault();
  allerProjet(a.dataset.misProjet, a.dataset.page || "suivi");
});
document.addEventListener("click", (ev) => {
  if (!ev.target.closest("[data-mis-plus]") || !etat.missionVue) return;
  etat.missionJournalN = (etat.missionJournalN || 50) + 50;
  const z = $("#mission-journal"); if (z) garderFocus(z, () => { z.innerHTML = journalMission(etat.missionVue.mission); });
});

// --- Missions (3.1, mission_nouvelle.go): a mission links a Studio project, at most one server and one API key.
// #missions: one frame per mission, its project and server read now, managed in place; #nouvelle-mission: the one
// form that launches a mission (by hand, or filled by the home's assistant) or changes one
const STATUTS_MISSION = { en_cours: ["ok", "In progress"], arret_jalon: ["", "Stops after this milestone"], pause: ["attention", "Paused"], arretee: ["", "Stopped"], terminee: ["ok", "Finished"],
  perdue: ["attention", "Its project no longer exists"], attente: ["attention", "Waiting for your decision"], echec: ["echec", "Failed"] };
const ETATS_SRV_MISSION = { aucun: ["muet", "Not used"], attente: ["", "Ready, waits for the project's work"], prepare: ["ok", "Being prepared"], deploie: ["ok", "Going online"], en_ligne: ["ok", "Online"], echec: ["echec", "Failed"], a_preparer: ["attention", "First deployment to make"], arrete: ["", "Stopped"] };
// the three choices of a mission for its servers (mission_nouvelle.go modesMission): label and what it means
const MODES_MISSION = [["manuel", "Needs me", "Claude reads the server freely and asks your accord before each change."],
  ["auto", "Autonomous with the AI", "Claude works on the server without waiting for you; it still asks before a dangerous command (deleting, stopping, firewall…)."],
  ["ignorer", "Full autonomy", "No human action needed: Claude never asks you anything on the server, dangerous commands and putting it online included. For a server you can rebuild."]];
const nomModeMission = (m) => t((MODES_MISSION.find(([x]) => x === m) || MODES_MISSION[0])[1]);
const EVENEMENTS_MISSION = { lancee: "Launched", modifiee: "Changed", pause: "Paused", arretee: "Stopped", reprise: "Resumed", serveur_arrete: "Server work stopped", serveur_relance: "Server work launched again",
  planification: "Planning the milestones", jalons: "Milestones planned", jalon: "Milestone started", terminee: "Finished", attente: "Waiting for you", echec: "Failed", erreur: "Error" };
// a servers mission's milestones (mission_serveurs.go), drawn like a project's
const ETATS_JALON_SRV = { a_faire: ["", "To do"], en_cours: ["pv-claude", "In progress"], fait: ["pv-ok", "Done"], echec: ["pv-vous", "Failed"] };
const jalonsServeursMission = (m) => `<ol class="mis-jalons-srv">${m.jalons_serveurs.map((j) => { const [cl, lib] = ETATS_JALON_SRV[j.etat] || ["", j.etat];
  return `<li><span class="pv-etat ${cl}">${t(lib)}</span> <span>${h(j.titre)}</span>${j.etat === "echec" && j.resultat ? `<div class="petit attention">${h(j.resultat)}</div>` : ""}</li>`; }).join("")}</ol>`;
const dateMission = (x) => new Date(x).toLocaleString(document.documentElement.lang || "en", { dateStyle: "short", timeStyle: "short" });
// a mission's servers: each with its role and its terminal, one click away
const machinesMission = (m, perdue) => (m.machines || []).map((x) => `<span class="mis-machine"><b>${h(x.nom)}</b> ${m.projet || x.role ? `<span class="muet petit">${x.role ? h(x.role) : t(x.site ? "receives the project" : "another role")}</span>` : ""}${perdue ? "" : ` <a class="btn btn-petit local-seul" href="#terminal/${encodeURIComponent(x.id)}" aria-label="${h(t("Terminal") + " " + x.nom)}">${t("Terminal")}</a>`}</span>`).join("");
function cadreMission(m) {
  const id = h(m.id);
  if (!m.suivie) return `<section class="bloc mis-cadre mis-ancienne" data-mission="${id}"><div class="ligne m0 tuile-tete"><a class="croit" href="#missions/${encodeURIComponent(m.id)}"><b>${h((m.carte || {}).titre || (m.phrase.length > 140 ? m.phrase.slice(0, 140) + "…" : m.phrase))}</b></a>${badgeMission(m)}</div>
    <div class="ligne m0"><span class="muet petit">${h(dateMission(m.cree))}</span><span class="espace"></span><button type="button" class="btn btn-petit" data-mis-suppr="${id}">${t("Delete")}</button></div></section>`;
  const taches = !m.projet, [cl, lib] = STATUTS_MISSION[m.statut] || ["", m.statut], a = m.avance || {}, pct = a.total ? Math.round(100 * a.fait / a.total) : 0;
  const actif = ["en_cours", "arret_jalon", "attente"].includes(m.statut), perdue = m.statut === "perdue";
  const [scl, slib] = ETATS_SRV_MISSION[m.serveur_etat] || ["", m.serveur_etat || ""];
  const srvErr = m.serveur_message ? texteMessage(m.serveur_message) : m.serveur_erreur ? t(m.serveur_erreur) : "";
  const histo = [...(m.historique || [])].reverse().slice(0, 30), avecServeurs = (m.machines || []).length > 0;
  const actions = taches ? (actif ? `<button type="button" class="btn btn-petit" data-mis-act="arreter">${t("Stop")}</button>` : `<button type="button" class="btn btn-petit" data-mis-act="reprendre">${t("Launch again")}</button>`)
    : perdue ? "" : actif ? `<button type="button" class="btn btn-petit" data-mis-act="pause">${t("Pause")}</button><button type="button" class="btn btn-petit" data-mis-act="arreter">${t("Stop")}</button>`
    : `<button type="button" class="btn btn-petit" data-mis-act="reprendre">${t("Resume")}</button>`;
  return `<section class="bloc mis-cadre" data-mission="${id}" aria-labelledby="mis-t-${id}">
    <div class="ligne m0 tuile-tete"><h3 class="m0 croit" id="mis-t-${id}">${h(m.phrase.split("\n")[0].slice(0, 120))}</h3><span class="badge ${cl}">${t(lib)}</span></div>
    ${taches && m.planif && !a.total ? `<p class="petit m0">${t("Planning the milestones…")}</p>` : ""}
    ${perdue || taches && !a.total ? "" : `<div class="mis-progres" role="progressbar" aria-label="${h(t("Progress"))}" aria-valuemin="0" aria-valuemax="${a.total || 0}" aria-valuenow="${a.fait || 0}"><span style="width:${pct}%"></span></div>
    <p class="petit m0">${a.total ? h(t("{0}: {1}", [t("Milestones"), a.fait + "/" + a.total])) : t("The plan is being written")}${a.titre ? " · " + h(a.titre) : ""}</p>
    ${a.activite && actif ? `<p class="muet petit m0">${h(a.activite)}</p>` : ""}`}
    ${taches && (m.jalons_serveurs || []).length ? jalonsServeursMission(m) : ""}
    ${m.statut === "attente" ? `<p class="petit m0"><a href="#approbations">${t("Accept or refuse its plan on the Approvals page")}</a></p>` : ""}
    ${taches && m.bilan ? `<p class="petit m0 mis-bilan">${h(m.bilan.length > 280 ? m.bilan.slice(0, 280) + "…" : m.bilan)}</p>` : ""}
    <dl class="mis-liens">
      <div><dt>${t("Project")}</dt><dd>${taches ? `<span class="muet">${t("None: servers only")}</span>` : perdue ? h(m.projet) : `<a href="#suivi" data-mis-projet="${h(m.projet)}">${h(m.projet)}</a>`}</dd></div>
      <div><dt>${t("Servers")}</dt><dd>${avecServeurs ? `<div class="mis-machines">${machinesMission(m, perdue)}</div>` : ""}
        ${taches ? "" : `<span class="${scl}">${t(slib)}</span>${m.url && /^https?:\/\//.test(m.url) ? ` · <a href="${h(m.url)}" target="_blank" rel="noopener">${h(m.url)}</a>` : ""}`}
        ${srvErr ? `<p class="petit attention m0">${h(srvErr)}</p>` : ""}
        ${!taches && avecServeurs && !perdue ? `<div class="ligne m0 mt-1 si-missions">
          <button type="button" class="btn btn-petit" data-mis-act="serveur-arreter"${m.serveur_tache ? "" : " disabled"}>${t("Stop the server's work")}</button>
          <button type="button" class="btn btn-petit" data-mis-act="serveur-relancer">${t("Launch the server's work again")}</button></div>` : ""}</dd></div>
      <div><dt>${t("API keys")}</dt><dd>${(m.api_noms || []).length ? h(m.api_noms.join(", ")) : `<span class="muet">${t("No API key")}</span>`}</dd></div>
      ${avecServeurs || (m.api_noms || []).length ? `<div><dt>${t("On the servers")}</dt><dd>${h(nomModeMission(m.mode))}</dd></div>` : ""}
    </dl>
    <div class="ligne m0 si-missions">${actions}
      ${perdue ? "" : `<button type="button" class="btn btn-petit" data-mis-modifier="${id}">${t("Edit")}</button>`}<span class="espace"></span>
      <button type="button" class="btn btn-petit" data-mis-suppr="${id}">${t("Delete")}</button></div>
    <details class="plus-options mis-details"><summary>${t("Details")}</summary>
      <ol class="mis-journal">${histo.map((e) => `<li><time datetime="${h(e.t)}">${h(dateMission(e.t))}</time><span>${h(t(EVENEMENTS_MISSION[e.etat] || e.etat))}</span></li>`).join("")}</ol>
      <p class="petit m0">${h(m.phrase)}</p>
      ${m.plan_serveurs ? `<p class="petit m0"><b>${t("Plan for the servers")}</b><br>${h(m.plan_serveurs)}</p>` : ""}
      ${taches && m.bilan && m.bilan.length > 280 ? `<p class="petit m0">${h(m.bilan)}</p>` : ""}
      ${taches || perdue ? "" : `<p class="petit m0"><a href="#journal" data-mis-projet="${h(m.projet)}" data-page="journal">${t("Full log of the project")}</a></p>`}</details>
  </section>`;
}
pages.missions = async () => {
  const d = await api("missions"), l = d.missions || [];
  etat.missionsSig = JSON.stringify(l);
  return `<div class="missions">
    <div class="ligne cof-tete"><h2 class="m0 croit">${t("Missions")} <span class="muet">${l.length}</span></h2><button type="button" class="btn btn-primaire si-missions" data-nm-nouvelle>${t("New mission")}</button></div>
    <p class="petit muet m0 distant-seul sans-missions">${t("From this device the missions are read only. To create, change or stop one from here, allow it on the computer: Remote › Permissions.")}</p>
    <p class="muet m0">${t("A mission links a Studio project, servers and API keys, or servers only. Follow and manage each one in its frame.")}</p>
    ${l.length ? `<div class="mis-cadres">${l.map(cadreMission).join("")}</div>` : `<div class="vide">${t("No mission yet: launch one with New mission, or ask the assistant of the home page.")}</div>`}
  </div>`;
};
// a mission's frame follows its project and server live, unless a field or a menu of the page is in use
async function suivreMissions() {
  if (etat.page !== "missions" || document.activeElement.matches("input, textarea, select") || document.querySelector(".modale")) return;
  const d = await api("missions").catch(() => null);
  if (d && etat.page === "missions" && JSON.stringify(d.missions || []) !== etat.missionsSig) rendrePage();
}
document.addEventListener("click", async (ev) => {
  const b = ev.target.closest("[data-mis-act], [data-mis-modifier], [data-nm-nouvelle]"); if (!b) return;
  if (b.dataset.nmNouvelle !== undefined) return nouvelleMission();
  const id = b.closest("[data-mission]")?.dataset.mission || b.dataset.misModifier;
  if (b.dataset.misModifier) {
    const d = await api("missions/" + encodeURIComponent(id)).catch((e) => { toast(e.message, "erreur"); return null; });
    const m = d && d.mission; if (!m) return;
    return nouvelleMission({ id: m.id, texte: m.phrase, plan: m.plan || "", projet: m.projet || "", sans_projet: !m.projet, serveurs: m.serveurs || [], autres: m.autres || [], apis: m.apis || [],
      plan_deploiement: m.plan_serveurs || "", mode: m.mode || "manuel", modeAvant: m.mode || "manuel", url: m.url || "", roles: m.roles || {} });
  }
  b.disabled = true;
  const r = await action(api(`missions/${encodeURIComponent(id)}/${b.dataset.misAct}`, "POST"));
  b.disabled = false;
  if (r) rendrePage();
});

// the New mission form, everything in view, no fold: the goal of the mission on top (with Improve with Claude), then
// two blocks to tick, side by side on a computer: Studio project (any kind of project: its name, its plan, a new
// project's settings) and Server management (the servers and their role, the permission choice, the servers' plan,
// the public address); the Vault's API keys below, always there. nm.f: the form as typed, kept across a refresh until
// Launch, Save or Cancel; index: the home conversation's proposal it comes from
const nm = { f: null };
const MISSION_VIDE = () => ({ texte: "", plan: "", projet: "", dossier: "", sans_projet: false, serveurs: [], autres: [], roles: {}, apis: [], url: "", plan_deploiement: "", moment: "livraison", mode: "manuel",
  modes: null, github: "", depot: "", sans_pousse: false, atelier: false, reglages: {} });
function nouvelleMission(pre) {
  nm.f = { ...MISSION_VIDE(), ...(pre || {}) };
  for (const k of ["serveurs", "autres", "apis"]) nm.f[k] = [...(nm.f[k] || [])];
  if (nm.f.serveur && !nm.f.serveurs.includes(nm.f.serveur)) nm.f.serveurs.unshift(nm.f.serveur); // a proposal of the first 3.1 builds
  if (nm.f.api && !nm.f.apis.includes(nm.f.api)) nm.f.apis.unshift(nm.f.api);
  delete nm.f.serveur; delete nm.f.api;
  if (nm.f.gestion === undefined) nm.f.gestion = !!(nm.f.sans_projet || nm.f.serveurs.length || nm.f.autres.length); // Server management ticked when servers come with it
  nm.f.reglages = { ...(nm.f.reglages || {}) }; nm.f.roles = { ...(nm.f.roles || {}) };
  if (etat.page === "nouvelle-mission") { $("#nm-form")?.remove(); rendrePage(); } else location.hash = "#nouvelle-mission"; // the form shown is not read into the new one
}
// a new project's name from the mission's first words (the owner can change it)
const nomMissionPropose = (texte) => String(texte || "").split("\n")[0].replace(/[^\p{L}\p{N} -]+/gu, " ").trim().split(/\s+/).slice(0, 4).join(" ").slice(0, 40);
pages["nouvelle-mission"] = async () => {
  if (!nm.f) nm.f = MISSION_VIDE();
  lireFormMission(); // drawn again (a choice, an answer): what is typed now, Claude's rewrite included
  const f = nm.f, edition = !!f.id, distant = !permis("missions"), studio = !f.sans_projet, gestion = !!f.gestion;
  const [sv, cof, mis, mod, md] = await Promise.all([api("serveurs").catch(() => ({})), api("coffre").catch(() => ({})), api("missions").catch(() => ({})),
    etat.cpModeles ? { modeles: etat.cpModeles } : api("modeles").catch(() => ({})), etat.modeDefaut && etat.modeDefaut.cadrage_global !== undefined ? etat.modeDefaut : api("mode?defaut=1").catch(() => ({})), lireCategories(), connexionConnueGH()]);
  etat.cpModeles = mod.modeles || []; etat.modeDefaut = md;
  const serveurs = sv.serveurs || [], cles = serveurs.map((x) => x.cle).filter(Boolean);
  const apis = (cof.entrees || []).filter((e) => !cles.includes(e.id)).sort((a, b) => a.nom.localeCompare(b.nom));
  const projets = projetsVisibles(etat.vue || {}).map((p) => p.nom), existant = projets.find((n) => n.toLowerCase() === f.projet.trim().toLowerCase());
  const pris = [...f.serveurs, ...f.autres], srvInconnus = gestion ? pris.filter((x) => !serveurs.some((s) => s.id === x)) : [], clesInconnues = f.apis.filter((x) => !apis.some((a) => a.id === x));
  const avecServeurs = gestion && pris.some((x) => serveurs.some((s) => s.id === x)), recoit = studio && gestion && f.serveurs.some((x) => serveurs.some((s) => s.id === x));
  etat.rp = { reglages: (mis.reglages || []).filter((r) => r.cle !== "permission").map((r) => ({ ...r, propre: f.reglages[r.cle] || "" })) };
  const v = (x) => h(String(x || "")), mdv = { cadrage_global: 25, duree_max_global: 0, ...md, parallele_max: 3, ...(f.modes || {}) };
  const ligneServeur = (x) => { const coche = pris.includes(x.id), autre = f.autres.includes(x.id);
    return `<div class="nm-choix"><label class="case m0"><input type="checkbox" name="nm-srv" id="nm-srv-${h(x.id)}" value="${h(x.id)}"${coche ? " checked" : ""}> <span><b>${h(x.nom)}</b> <span class="muet petit">${h(x.hote || "")}</span></span></label>
      ${coche && studio ? `<select id="nm-role-${h(x.id)}" aria-label="${h(t("Role of {0}", [x.nom]))}"><option value="site"${autre ? "" : " selected"}>${t("The project is deployed here")}</option><option value="autre"${autre ? " selected" : ""}>${t("Another role (database, worker…)")}</option></select>` : ""}
      ${coche && (!studio || autre) ? `<input type="text" class="nm-fait" id="nm-fait-${h(x.id)}" data-srv="${h(x.id)}" maxlength="200" value="${v((f.roles || {})[x.id])}" autocomplete="off" placeholder="${h(t(studio ? "What it does: PostgreSQL database, worker…" : "Its role (optional): web server, database…"))}" aria-label="${h(t("What {0} does", [x.nom]))}"${studio ? ' aria-required="true"' : ""}>` : ""}</div>`; };
  nm.nomsCles = Object.fromEntries(apis.map((e) => [e.id, e.nom])); // the chips' names, drawn again in place
  const projetNeuf = studio && !edition && !existant;
  const bloc = (id, coche, titre, aide, desactive) => `<label class="nm-bloc-choix${coche ? " actif" : ""}"><input type="checkbox" id="${id}"${coche ? " checked" : ""}${desactive ? " disabled" : ""}> <span><b>${t(titre)}</b><br><span class="muet petit">${t(aide)}</span></span></label>`;
  return `<div class="missions nm">
    <div class="ligne m0"><a class="btn btn-petit" href="#missions" data-nm-annuler>${ic("gauche")} ${t("Missions")}</a></div>
    <form class="bloc" id="nm-form" novalidate>
      <h2 class="m0">${t(edition ? "Edit the mission" : "New mission")}</h2>
      ${f.index !== undefined ? `<p class="muet petit m0" role="note">${t("Filled by the assistant from your request: check it, change what you want, then launch it.")}</p>` : ""}
      <div class="champ nm-but"><label for="nm-texte"><b>${t("Goal of the mission")}</b></label>
        <p class="muet petit m0" id="nm-texte-aide">${t("The end result you want, in your words. Improve with Claude turns it into a clear brief.")}${edition && studio ? " " + t("A changed text is added to the project as a new request.") : ""}</p>
        <textarea id="nm-texte" rows="5" maxlength="20000" required aria-describedby="nm-texte-aide" role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="nm-texte-liste">${v(f.texte)}</textarea>${listeMentionMission("nm-texte")}${barreAmeliorer("nm-texte", studio ? "" : "serveurs")}</div>
      <div class="nm-blocs" role="group" aria-label="${h(t("What the mission uses"))}">
        ${bloc("nm-studio", studio, "Studio project", "Claude develops a project of any kind: plan, milestones, code, tests.", edition)}
        ${bloc("nm-gestion", gestion, "Server management", "Claude installs, configures and links your servers, and deploys the project there when there is one.", false)}
      </div>
      <div class="nm-colonnes">
        ${studio ? `<section class="nm-col nm-bloc" aria-labelledby="nm-t-studio"><h3 class="m0" id="nm-t-studio">${t("Studio project")}</h3>
          <div class="champ"><label for="nm-nom">${t("Project")}</label>
            <input type="text" id="nm-nom" list="nm-projets" value="${v(f.projet)}" maxlength="60" autocomplete="off" spellcheck="false"${edition ? " readonly" : ""} aria-describedby="nm-projet-aide">
            <datalist id="nm-projets">${projets.map((n) => `<option value="${h(n)}">`).join("")}</datalist>
            <p class="muet petit m0" id="nm-projet-aide">${edition ? t("The mission's project.") : existant ? t("One of your projects: the mission becomes its next request. Its settings stay in Studio, under Manage.") : t("A new project in Studio. Type the name of one of yours to add the mission to it.")}</p></div>
          <div class="champ"><label for="nm-plan">${t("Plan (optional)")}</label><textarea id="nm-plan" rows="4" maxlength="8000" placeholder="${h(t("The steps you already have in mind. Without them, the project's architect writes the plan."))}">${v(f.plan)}</textarea>${barreAmeliorer("nm-plan")}</div>
          ${projetNeuf ? `<div class="nm-projet-reglages"><h4 class="m0">${t("Project settings")}</h4>
            <div class="champ"><label for="nm-dossier">${t("Folder")}</label><div class="ligne m0"><input type="text" id="nm-dossier" class="croit" value="${v(f.dossier)}"${distant ? " readonly" : ""} aria-describedby="nm-dossier-aide">
              ${distant ? "" : `<button type="button" class="btn btn-petit" data-parcourir="nm-dossier" data-titre="${h(t("Choose the project's folder"))}">${t("Choose…")}</button>`}</div>
              <p class="muet petit m0" id="nm-dossier-aide">${t("An empty folder, or a new one in an existing folder. By default, next to your other projects.")}</p></div>
            <div id="nm-mode">${blocMode(mdv, true)}</div>
            <fieldset class="mis-github"><legend>${t("GitHub repository")}</legend>${choixGitHub("nm", nomDepot(f.projet), f)}</fieldset>
            <h4 class="m0">${t("This project's settings")}</h4>
            <p class="muet petit m0">${t("Each setting follows Settings by default. A value chosen here applies to this project only, from its next cycle.")}</p>
            <div class="nm-reglages">${lignesReglagesProjet()}</div></div>` : ""}
        </section>` : ""}
        ${gestion ? `<section class="nm-col nm-bloc" aria-labelledby="nm-t-serveurs"><h3 class="m0" id="nm-t-serveurs">${t("Server management")}</h3>
          <fieldset class="nm-liste"><legend>${t("Servers")}</legend>
            ${serveurs.length ? serveurs.map(ligneServeur).join("") : `<p class="muet petit m0">${t("No server yet: add one on the Servers page.")}</p>`}
            ${studio && avecServeurs ? `<p class="muet petit m0">${t("The project is deployed on the servers marked so; for each of the others, say what it does.")}</p>` : ""}</fieldset>
          ${avecServeurs || f.apis.length ? `<fieldset class="nm-mode m0" id="nm-mode-srv"><legend>${t("On the servers")}</legend>
            ${MODES_MISSION.map(([x, nom, aide]) => `<label class="radio"><input type="radio" name="nm-perm" value="${x}"${(f.mode || "manuel") === x ? " checked" : ""}> <span><b>${t(nom)}</b><br><span class="muet petit">${t(aide)}</span></span></label>`).join("")}</fieldset>` : ""}
          <div class="champ"><label for="nm-plan-dep">${t("Plan for the servers")}</label><p class="muet petit m0" id="nm-plan-dep-aide">${t("Type @ to name a server or an API key.")}</p><textarea id="nm-plan-dep" rows="5" maxlength="4000" aria-describedby="nm-plan-dep-aide" role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="nm-plan-dep-liste" placeholder="${h(t("What each server does and how they are linked, for example: nginx on web-1 on port 8080, PostgreSQL on db-1 reachable from web-1 only, web-2 a copy of web-1, an uptime check."))}">${v(f.plan_deploiement)}</textarea>${listeMentionMission("nm-plan-dep")}${barreAmeliorer("nm-plan-dep", "serveurs")}</div>
          ${recoit ? `<div class="champ"><label for="nm-url">${t("Public address (optional)")}</label><input type="text" inputmode="url" id="nm-url" value="${v(f.url)}" placeholder="https://app.example.com" autocomplete="off" spellcheck="false" aria-describedby="nm-url-aide">
            <p class="muet petit m0" id="nm-url-aide">${t("If the project answers on the web (a site, an API…). Leave it empty otherwise.")}</p></div>
            <fieldset class="m0" role="radiogroup"><legend>${t("When to deploy")}</legend>
            ${[["livraison", "At delivery"], ["jalon", "After each milestone"]].map(([x, l]) => `<label class="radio"><input type="radio" name="nm-moment" value="${x}"${(f.moment || "livraison") === x ? " checked" : ""}> ${t(l)}</label>`).join("")}</fieldset>` : ""}
        </section>` : ""}
      </div>
      <section class="nm-coffre" aria-labelledby="nm-t-coffre"><div class="ligne m0"><h3 class="m0 croit" id="nm-t-coffre">${t("API keys for this mission")}</h3>${apis.length ? `<span class="muet petit">${h(tn(apis.length, "1 key in the vault", "{0} keys in the vault", [apis.length]))}</span>` : ""}</div>
        <p class="muet petit m0">${t("The keys this mission may use. Their values are never shown to Claude: Athanor's tools use them.")}</p>
        ${apis.length ? `<div class="ligne m0 mis-res-puces" id="nm-cles-choisies" role="group" aria-labelledby="nm-t-coffre">${pucesClesMission()}</div>
        ${distant ? "" : choixAPI("nm-api-q", "Find an API")}`
        : `<p class="muet petit m0">${t("No API key in the vault yet.")}</p>`}</section>
      ${srvInconnus.length || clesInconnues.length ? `<p class="attention petit m0" role="alert">${h([srvInconnus.length ? tn(srvInconnus.length, "1 proposed server is not among your servers any more.", "{0} proposed servers are not among your servers any more.", [srvInconnus.length]) : "",
        clesInconnues.length ? tn(clesInconnues.length, "1 proposed API key is no longer in the vault.", "{0} proposed API keys are no longer in the vault.", [clesInconnues.length]) : ""].filter(Boolean).join(" "))}
        <button type="button" class="btn btn-petit" data-nm-retirer-inconnus>${t("Remove them")}</button></p>` : ""}
      <p class="petit attention m0" id="nm-erreur" role="alert"${studio || gestion ? " hidden" : ""}>${studio || gestion ? "" : t("Tick Studio project, Server management, or both.")}</p>
      ${distant ? `<p class="muet petit">${t("From this device the missions are read only. To create, change or stop one from here, allow it on the computer: Remote › Permissions.")}</p>` : `<div class="ligne mt-1"><button type="submit" class="btn btn-primaire" id="nm-lancer"${studio || gestion ? "" : " disabled"}>${t(edition ? "Save" : "Launch")}</button><a class="btn" href="#missions" data-nm-annuler>${t("Cancel")}</a></div>`}
    </form></div>`;
};
// every change is kept in nm.f at once: a refresh of the page (a choice, the GitHub connection) loses nothing
function lireFormMission() {
  const f = nm.f, z = $("#nm-form"); if (!f || !z) return f;
  const val = (id) => ($("#" + id) || {}).value;
  const studio = $("#nm-studio") ? $("#nm-studio").checked : !f.sans_projet, gestion = $("#nm-gestion") ? $("#nm-gestion").checked : !!f.gestion;
  const coches = [...z.querySelectorAll("[name=nm-srv]")].filter((x) => x.checked).map((x) => x.value), affiches = [...z.querySelectorAll("[name=nm-srv]")].map((x) => x.value);
  const garde = (l) => l.filter((x) => !affiches.includes(x)); // a proposed server not found here (or the block not shown) stays
  const role = (id) => (($("#nm-role-" + CSS.escape(id)) || {}).value || (f.autres.includes(id) ? "autre" : "site"));
  const autres = studio ? coches.filter((id) => role(id) === "autre") : [], roles = { ...(f.roles || {}) };
  z.querySelectorAll(".nm-fait").forEach((i) => { roles[i.dataset.srv] = i.value; });
  Object.assign(f, { texte: val("nm-texte") ?? f.texte, projet: val("nm-nom") ?? f.projet, sans_projet: !studio, gestion, roles, plan: val("nm-plan") ?? f.plan, url: (val("nm-url") ?? f.url).trim(),
    plan_deploiement: val("nm-plan-dep") ?? f.plan_deploiement, serveurs: [...garde(f.serveurs), ...coches.filter((id) => !autres.includes(id))], autres: [...garde(f.autres), ...autres],
    apis: [...f.apis.filter((x) => !z.querySelector(`[name=nm-api][value="${CSS.escape(x)}"]`)), ...[...z.querySelectorAll("[name=nm-api]:checked")].map((x) => x.value)],
    mode: (z.querySelector("[name=nm-perm]:checked") || {}).value || f.mode || "manuel", moment: (z.querySelector("[name=nm-moment]:checked") || {}).value || f.moment || "livraison" });
  if ($("#nm-dossier")) f.dossier = val("nm-dossier").trim();
  return f;
}
// the mission's API keys: chips (as the Deployment tab's) and the one API picker (choixAPI) to add one
const pucesClesMission = () => ((nm.f || {}).apis || []).filter((id) => (nm.nomsCles || {})[id]).map((id) => `<span class="puce-mention puce-api">${typeMention({ type: "api" })}${h(nm.nomsCles[id])}${!permis("missions") ? "" : `<button type="button" class="puce-x" data-nm-retirer-api="${h(id)}" aria-label="${h(t("Remove {0}", [nm.nomsCles[id]]))}">×</button>`}</span>`).join("")
  || `<span class="muet petit">${t("No API chosen yet.")}</span>`;
// a key added or removed: its chips in place; the form is drawn again only when "On the servers" comes or goes with it
function changerClesMission() {
  const f = lireFormMission(), voulu = !!$("#nm-gestion")?.checked && (!!document.querySelector("#nm-form [name=nm-srv]:checked") || f.apis.length > 0);
  if (voulu !== !!$("#nm-mode-srv")) return rendrePage();
  const z = $("#nm-cles-choisies"); if (z) garderFocus(z, () => { z.innerHTML = pucesClesMission(); });
}
function choisirCleMission(m, champ) {
  if (!nm.f.apis.includes(m.ref)) nm.f.apis.push(m.ref);
  (nm.nomsCles ||= {})[m.ref] = m.nom; champ.value = "";
  fermerListeMentions(champ.id); changerClesMission(); champ.focus();
}
document.addEventListener("focusin", (ev) => { if (ev.target.id === "nm-api-q") chercherMentions(ev.target); }); // the whole list at once, the field narrows it
document.addEventListener("change", (ev) => { if (ev.target.id === "nm-api-q-cat") $("#nm-api-q")?.focus(); }); // the filtered list opens under its field
document.addEventListener("focusout", (ev) => { if (ev.target.id === "nm-api-q") setTimeout(() => { if (document.activeElement !== ev.target) fermerListeMentions(ev.target.id); }, 150); });
document.addEventListener("click", (ev) => {
  const b = ev.target.closest("[data-nm-retirer-api]"); if (!b) return;
  nm.f.apis = nm.f.apis.filter((x) => x !== b.dataset.nmRetirerApi); changerClesMission(); $("#nm-api-q")?.focus();
});
document.addEventListener("input", (ev) => { if (ev.target.closest("#nm-form")) lireFormMission(); });
// what the assistant proposed and is gone (a removed server or vault key): out of the mission in one click (the Go refuses them)
document.addEventListener("click", (ev) => {
  if (!ev.target.closest("[data-nm-retirer-inconnus]")) return;
  const f = lireFormMission(), srv = [...document.querySelectorAll("#nm-form [name=nm-srv]")].map((x) => x.value), cles = Object.keys(nm.nomsCles || {});
  if ($("#nm-gestion")?.checked) { f.serveurs = f.serveurs.filter((x) => srv.includes(x)); f.autres = f.autres.filter((x) => srv.includes(x)); }
  f.apis = f.apis.filter((x) => cles.includes(x)); rendrePage();
});
document.addEventListener("change", (ev) => {
  const i = ev.target; if (!i.closest("#nm-form")) return;
  const f = lireFormMission();
  // a choice that shows or hides a part of the form: drawn again from nm.f
  if (i.id === "nm-studio" || i.id === "nm-gestion" || i.name === "nm-srv" || i.id.startsWith("nm-role-") || i.id === "nm-nom") rendrePage();
  else if (i.name === "nm-gh") { Object.assign(f, { github: i.value === "existant" ? "lier" : i.value, depot: "" }); rendrePage(); } // the connection's notice only with a repository chosen
  else if (i.id === "nm-gh-auto") f.sans_pousse = !i.checked;
  else if (i.id === "nm-gh-atelier") f.atelier = i.checked;
  else if (i.id === "nm-gh-nom" || i.id === "nm-gh-depot") Object.assign(f, i.id === "nm-gh-depot" ? { github: "lier", depot: depotSaisi(i.value) || i.value.trim() } : { github: "creer", depot: i.value.trim() ? nomDepot(i.value) : "" });
  else if (i.closest(".nm-reglages")) f.reglages = { ...f.reglages, [i.id.slice(3)]: i.value };
});
document.addEventListener("focusout", (ev) => { // the goal written first: the new project's name proposed from it
  if (ev.target.id !== "nm-texte" || !nm.f || nm.f.id) return;
  const p = $("#nm-nom"); if (p && !p.value.trim()) { p.value = nomMissionPropose(ev.target.value); lireFormMission(); }
});
document.addEventListener("click", (ev) => { if (ev.target.closest("[data-nm-annuler]")) nm.f = null; });
// @ in the goal and the servers' plan, as on the home page: a server or a key of the vault, its name written in the
// text; one not ticked yet is ticked (a server: Server management with it)
const listeMentionMission = (id) => `<ul id="${id}-liste" class="liste-mentions" role="listbox" aria-label="${h(t("Mentions"))}" hidden></ul>`;
for (const id of ["nm-texte", "nm-plan-dep"]) LISTES_MENTIONS[id] = { liste: id + "-liste", opt: id + "-opt", cle: "liste_" + id, mot: motMention, pris: () => [], garder: (m) => m.type === "serveur" || m.type === "api", choisir: choisirMentionMission };
async function choisirMentionMission(m, champ, ml) {
  const v = champ.value, avant = v.slice(0, ml.debut) + m.nom + " ", id = champ.id;
  champ.value = avant + v.slice(champ.selectionStart).replace(/^\s*/, "");
  fermerListeMentions(id);
  const f = lireFormMission(), deja = m.type === "serveur" ? [...f.serveurs, ...f.autres].includes(m.ref) : f.apis.includes(m.ref);
  if (!deja) { // a server: its box ticked (a server of a hidden block is added to the form); a key: added, drawn as a chip
    const sorte = m.type === "serveur" ? "srv" : "api", b = $(`#nm-${sorte}-${CSS.escape(m.ref)}`), g = $("#nm-gestion");
    if (b) b.checked = true; else f[m.type === "serveur" ? "serveurs" : "apis"].push(m.ref);
    if (m.type === "serveur" && g) g.checked = true;
    await rendrePage();
  }
  const c = $("#" + id); if (c) { c.focus(); c.setSelectionRange(avant.length, avant.length); }
}
document.addEventListener("focusout", (ev) => { const id = ev.target.id; if ((id === "nm-texte" || id === "nm-plan-dep") && etat["liste_" + id]) fermerListeMentions(id); });
document.addEventListener("submit", async (ev) => {
  if (ev.target.id !== "nm-form") return;
  ev.preventDefault();
  const f = lireFormMission(), err = $("#nm-erreur"), b = $("#nm-lancer");
  if (f.sans_projet && !f.gestion) { err.textContent = t("Tick Studio project, Server management, or both."); err.hidden = false; return; }
  if (!f.sans_projet && !f.projet.trim() && !f.id) { f.projet = nomMissionPropose(f.texte); $("#nm-nom").value = f.projet; }
  const sansRole = f.gestion && !f.sans_projet && f.autres.find((id) => !(f.roles[id] || "").trim());
  if (sansRole) { err.textContent = t("Say what each server with another role does."); err.hidden = false; $("#nm-fait-" + CSS.escape(sansRole))?.focus(); return; }
  // what a block left unticked holds is kept in the form, never sent
  const corps = { ...f, ...(f.gestion ? {} : { serveurs: [], autres: [], plan_deploiement: "", url: "" }) };
  corps.moment = corps.serveurs.length ? f.moment : "";
  if (f.sans_projet) Object.assign(corps, { projet: "", plan: "", dossier: "", autres: [], serveurs: [...corps.serveurs, ...corps.autres] }); // the Studio block's fields stay in the form
  corps.roles = Object.fromEntries([...corps.serveurs, ...corps.autres].map((id) => [id, (f.roles[id] || "").trim()]).filter(([, r]) => r));
  delete corps.id; delete corps.modeAvant; delete corps.gestion;
  if (corps.mode === "ignorer" && f.modeAvant !== "ignorer" && (corps.serveurs.length || corps.apis.length)) { // full autonomy: confirmed once, with Athanor's password, when it is chosen
    const p = await confirmerIgnorer(t("Full autonomy: Claude will do everything on these servers without asking you, dangerous commands and putting it online included. Choose it only for servers you can rebuild."));
    if (!p) return;
    Object.assign(corps, { confirmer: true }, p);
  }
  if (!corps.serveurs.length && !corps.apis.length) corps.mode = "manuel"; // no server, no key: no permission to give
  if (!corps.reglages || !Object.values(corps.reglages).some(Boolean)) delete corps.reglages;
  b.disabled = true; err.hidden = true;
  const r = await api(f.id ? "missions/" + encodeURIComponent(f.id) : "missions", "POST", corps).catch((e) => { err.textContent = e.message; err.hidden = false; return null; });
  b.disabled = false;
  if (!r) return;
  toast(t(r.message_key || "Mission saved.", (r.args || []).map((x) => t(x))), "ok");
  nm.f = null;
  location.hash = "#missions";
});

pages.serveurs = async () => {
  const distant = !!(etat.vue || {}).distant;
  const [d, c] = await Promise.all([api("serveurs"), distant ? null : api("coffre").catch(() => null)]);
  // shortcut: one request per server for its sheet; fine up to the tens of servers aimed at (E12: 10)
  srv.termDistance = !!d.terminal_distance;
  const fiches = await Promise.all(d.serveurs.map((x) => api("serveurs/" + encodeURIComponent(x.id)).then((r) => r.fiche).catch(() => null)));
  const liste = d.serveurs.map((x, i) => carteServeur(x, fiches[i], (d.environnements || {})[x.id], d.sante)).join("");
  return `<div class="serveurs">
    ${srv.aj ? messagesCoffreServeurs(c) : ""}
    <div class="ligne cof-tete"><h2 class="m0">${t("Servers")} <span class="muet">${d.serveurs.length}</span></h2><span class="espace"></span>${distant ? `<span class="muet petit">${t("Adding a server is done on the computer.")}</span>` : srv.aj ? "" : `<button type="button" class="btn${liste && !liste.includes("btn-primaire") ? " btn-primaire" : ""}" data-srv-ajouter>${t("Add a server")}</button>`}</div>
    ${srv.aj ? assistantServeur(c) : ""}
    ${liste ? `<div class="grille-projets">${liste}</div>` : srv.aj ? "" : `<div class="vide srv-vide"><p><b>${t("No server yet")}</b></p>
      <p class="muet">${t("Add your VPS or your home server: Athanor checks its fingerprint, connects with a key kept in the vault, then reads what runs on it.")}</p>
      ${distant ? "" : `<button type="button" class="btn btn-primaire" data-srv-ajouter>${t("Add a server")}</button>`}</div>`}
    ${d.serveurs.length && !srv.aj ? `<details class="plus-options"><summary>${t("More options")}</summary>${reglageSante(d.sante || {}, distant)}${distant ? "" : `<p class="petit muet m0 srv-reglage-terminal">${t(d.terminal_distance ? "The terminal and the server's files are allowed from paired devices." : "The terminal and the server's files are off from paired devices.")} <a href="#distance">${t("Remote › Permissions")}</a></p>`}</details>` : ""}
  </div>`;
};
// the wizard's fields as typed, kept before each render (the address step, then the chosen way)
// how Athanor connects to a server (ServeurInventaire.Auth); none: a key (servers added before 3.0.0)
const AUTH_SRV = { mot_de_passe: "its password, kept in the vault", cle_generee: "a key made by Athanor", cle_importee: "an imported SSH key", cle_coffre: "a key of the vault" };
function lireAssistantServeur() {
  const a = srv.aj, val = (id) => { const e = document.getElementById(id); return e ? e.value : undefined; };
  if (!a || !$("#srv-form")) return a;
  Object.assign(a, { hote: val("srv-hote").trim(), port: +val("srv-port") || 22, utilisateur: val("srv-utilisateur").trim(), nom: val("srv-nom").trim() });
  const m = document.querySelector('[name="srv-mode"]:checked'), cle = val("srv-cle-coffre"), conf = $("#srv-confirme");
  if (m) a.mode = m.value;
  if (cle !== undefined) a.cle = cle;
  if (conf) a.confirme = conf.checked;
  return a;
}
// a server reached: its sheet's error told, then the next step (key put by password: propose to cut password logins)
function serveurAjoute(r, mode) {
  if (r.fiche_erreur) toast(t(r.fiche_erreur), "erreur");
  toast(t("{0} added", [r.serveur.nom]), "ok");
  srv.aj = mode === "pose" && !r.serveur.mot_de_passe_coupe ? { etape: "coupure", serveur: r.serveur } : null;
  return rendrePage();
}
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "serveurs") return;
  const b = ev.target.closest("[data-srv-ajouter], [data-srv-fermer], [data-srv-verifier], [data-srv-couper], [data-srv-copier], [name=srv-mode]");
  if (!b) return;
  const d = b.dataset;
  if (b.name === "srv-mode") { lireAssistantServeur(); return rendrePage().then(() => { const c = $("#srv-mdp-serveur") || $("#srv-cle-importee") || $("#srv-cle-coffre"); if (c) c.focus(); }); }
  if (d.srvAjouter !== undefined) { srv.aj = { etape: "adresse" }; return rendrePage().then(() => $("#srv-hote").focus()); }
  if (d.srvFermer !== undefined) { srv.aj = null; return rendrePage(); }
  if (d.srvCopier) { const c = document.getElementById(d.srvCopier); return navigator.clipboard.writeText(c.value).then(() => toast(t("Copied."), "ok"), () => c.select()); }
  b.disabled = true;
  if (d.srvVerifier) { const r = await action(api("serveurs/ajouter", "POST", { id: d.srvVerifier })); b.disabled = false; return r ? serveurAjoute(r, "generee") : null; }
  const r = await action(api("serveurs/" + encodeURIComponent(d.srvCouper), "POST", { couper_mot_de_passe: true }));
  b.disabled = false;
  if (r) { toast(t("Password logins are cut on {0}.", [srv.aj.serveur.nom]), "ok"); srv.aj = null; rendrePage(); }
});
// an SSH key read from its file into the paste field (it stays in the page until the form is sent)
$("#page").addEventListener("change", (ev) => {
  if (etat.page !== "serveurs" || ev.target.id !== "srv-cle-fichier") return;
  const f = ev.target.files[0];
  ev.target.value = "";
  if (!f) return;
  if (f.size > 16384) return toast(t("This file is too large to be an SSH key."), "erreur");
  // M315: a key read from a file is not shown: its file's name stands for it (the field keeps it for the form)
  f.text().then((v) => { const c = $("#srv-cle-importee"), n = $("#srv-cle-chargee"); c.value = v; c.hidden = true; n.textContent = t("Key loaded: {0}", [f.name]); n.hidden = false; $("#srv-phrase").focus(); });
});
$("#page").addEventListener("submit", async (ev) => {
  if (etat.page !== "serveurs") return;
  ev.preventDefault();
  if (ev.target.id === "srv-verrou") {
    const champ = $("#srv-deverrou"), mdp = champ.value, r = await action(api("deverrouiller", "POST", { mot_de_passe: mdp }));
    if (r) { champ.value = ""; rendrePage(); if (r.changer_mdp) exigerNouveauMdp(mdp); }
    return;
  }
  if (ev.target.id !== "srv-form") return;
  const a = lireAssistantServeur(), bouton = ev.submitter || ev.target.querySelector("[type=submit]");
  bouton.disabled = true;
  try {
    if (a.etape === "adresse") { // the fingerprint first, never accepted silently
      const r = await action(api("serveurs/empreinte", "POST", { hote: a.hote, port: a.port }));
      if (r) { Object.assign(a, { etape: "empreinte", empreinte: r.empreinte, typeCle: r.type, commande: r.commande, confirme: false, mode: a.mode || "generee" }); await rendrePage(); $("#srv-confirme").focus(); }
      return;
    }
    const corps = { nom: a.nom, hote: a.hote, port: a.port, utilisateur: a.utilisateur, empreinte: a.empreinte, mode: a.mode };
    if (a.mode === "coffre") { corps.cle = a.cle; const m = $("#srv-mdp-athanor"); if (m) corps.mot_de_passe = m.value; }
    // secrets read here, never kept in srv.aj
    if (a.mode === "mot_de_passe" || a.mode === "generee") corps.mot_de_passe_serveur = $("#srv-mdp-serveur").value;
    if (a.mode === "importee") Object.assign(corps, { cle_importee: $("#srv-cle-importee").value, passphrase: $("#srv-phrase").value });
    const r = await action(api("serveurs/ajouter", "POST", corps));
    if (!r) return;
    if (a.mode === "generee" && !corps.mot_de_passe_serveur) { srv.aj = { etape: "cle", serveur: r.serveur, public: r.cle_publique, commande: r.commande }; return rendrePage(); }
    return serveurAjoute(r, a.mode === "generee" ? "pose" : a.mode);
  } finally { bouton.disabled = false; }
});
// --- One server (#serveur/<id>): its sheet as read on it, its roles, Refresh, cut password logins, Remove (read only from a paired device)
const goLisible = (mo) => t("{0} GB", [(mo / 1024).toFixed(mo >= 10240 ? 0 : 1)]);
function ficheServeur(f) {
  const s = f.systeme || {}, r = f.ressources || {}, j = Math.floor((s.allume_s || 0) / 86400);
  const lignes = (l) => l.filter(([, v]) => v !== "" && v != null).map(([k, v]) => `<div class="srv-kv"><span class="muet">${t(k)}</span><span>${v}</span></div>`).join("");
  const bloc = (titre, corps, n) => n === 0 && corps === vide("None seen.") // an empty list folds into one line
    ? `<div class="bloc srv-section srv-section-vide"><h3>${t(titre)} <span class="muet">0</span> <span class="muet petit">· ${t("None seen.")}</span></h3></div>`
    : `<div class="bloc srv-section"><h3>${t(titre)}${n == null ? "" : ` <span class="muet">${n}</span>`}</h3>${corps}</div>`;
  // long lists show their first items; "See all (n)" unfolds them, kept open across renders
  const plafond = (cle, n, max, corps) => n <= max ? corps : `<div class="srv-plafond${srv.ouvertes.has(cle) ? " ouvert" : ""}">${corps}<button type="button" class="btn btn-petit srv-tout" data-srv-tout="${cle}" aria-expanded="${srv.ouvertes.has(cle)}">${srv.ouvertes.has(cle) ? t("Show less") : t("See all ({0})", [n])}</button></div>`;
  const plus = (i, max) => i >= max ? ' class="srv-plus"' : "";
  const table = (tetes, rangs, max = Infinity) => `<div class="srv-table"><table><thead><tr>${tetes.map((x) => `<th>${t(x)}</th>`).join("")}</tr></thead><tbody>${rangs.map((r, i) => `<tr${plus(i, max)}>${r.map((c) => `<td>${c}</td>`).join("")}</tr>`).join("")}</tbody></table></div>`;
  const vide = (x) => `<p class="muet petit">${t(x)}</p>`;
  const ports = f.ports || [], logiciels = f.logiciels || [], services = f.services || [], conteneurs = f.conteneurs || [];
  const presents = logiciels.filter((l) => l.present), absents = logiciels.filter((l) => !l.present);
  const pareFeu = { actif: t("on"), inactif: t("off"), absent: t("not installed") }[f.pare_feu] || t("unknown");
  return `<div class="srv-sections">
    ${bloc("System", lignes([["Name", h(s.nom || "?")], ["Host name", s.nom_hote && `<code>${h(s.nom_hote)}</code>`], ["Kernel", s.noyau && h(s.noyau + (s.architecture ? " · " + s.architecture : ""))],
      ["Up for", s.allume_s ? h(j >= 2 ? t("{0} days", [j]) : t("{0} h", [Math.floor(s.allume_s / 3600)])) : ""], ["Sudo without a password", f.sudo ? t("yes") : t("no")], ["Firewall", h(pareFeu)]]))}
    ${bloc("Resources", lignes([["Processors", r.processeurs || ""], ["Memory", r.memoire_mo ? h(t("{0} free of {1}", [goLisible(r.memoire_libre_mo), goLisible(r.memoire_mo)])) : ""],
      ["Disk (/)", r.disque_mo ? h(t("{0} free of {1}", [goLisible(r.disque_libre_mo), goLisible(r.disque_mo)])) : ""]]))}
    ${bloc("Listening ports", ports.length ? plafond("sec:ports", ports.length, 10, table(["Port", "Protocol", "Address", "Program"], ports.map((p) => [`<b>${p.port}</b>`, h(p.proto), `<code>${h(p.adresse)}</code>`, h(p.processus || "—")]), 10)) : vide("None seen."), ports.length)}
    ${bloc("Software", (presents.length ? `<div class="ligne m0">${presents.map((l) => `<span class="badge">${h(l.nom)}${l.version ? ` <span class="muet">${h(l.version)}</span>` : ""}</span>`).join("")}</div>` : vide("None of the usual software."))
      + (absents.length ? `<p class="muet petit">${h(t("Not installed: {0}", [absents.map((l) => l.nom).join(", ")]))}</p>` : ""), presents.length)}
    ${bloc("Services", services.length ? plafond("sec:services", services.length, 15, `<div class="ligne m0">${services.map((x, i) => `<span class="badge${i >= 15 ? " srv-plus" : ""}">${h(x)}</span>`).join("")}</div>`) : vide("None seen."), services.length)}
    ${bloc("Containers", conteneurs.length ? table(["Name", "Image", "State"], conteneurs.map((c) => [`<b>${h(c.nom)}</b>`, `<code>${h(c.image)}</code>`, h(c.etat)])) : vide("None seen."), conteneurs.length)}
    ${(f.remarques || []).length ? `<div class="bloc srv-section srv-remarques"><h3>${t("Not read")}</h3><ul>${f.remarques.map((x) => `<li class="petit">${h(t(x))}</li>`).join("")}</ul></div>` : ""}
  </div>`;
}
pages.serveur = async () => {
  const distant = !!(etat.vue || {}).distant;
  const [d, c, ta] = await Promise.all([api("serveurs/" + encodeURIComponent(srv.id || "")), distant ? null : api("coffre").catch(() => null),
    api("serveurs/" + encodeURIComponent(srv.id || "") + "/taches").catch(() => null)]);
  srv.tachesSig = JSON.stringify(ta);
  const x = d.serveur, f = d.fiche, attente = x.etat === "inconnu";
  srv.fiche = x; // the actions below act on the server shown
  return `<div class="serveurs srv-fiche">
    <p class="m0"><a href="#serveurs" class="petit">${ic("gauche")} ${t("Servers")}</a></p>
    ${distant ? "" : messagesCoffreServeurs(c)}
    <div class="bloc srv-tete">
      <div class="cp-tete"><h2 class="m0 cp-nom">${h(x.nom)}</h2>${(x.roles || []).includes("prod") ? `<span class="badge badge-infra">${t("Production")}</span>` : ""}${pastilleServeur(x)}</div>
      <div class="muet petit"><code>${h(x.utilisateur)}@${h(x.hote)}${x.port === 22 ? "" : ":" + x.port}</code>${x.empreinte_hote ? ` · ${t("Fingerprint")} <code class="srv-empreinte-courte">${h(x.empreinte_hote)}</code>` : ""}</div>
      <div class="ligne m0 srv-utilise"><span class="muet petit">${t("Used by")}</span>${(d.environnements || []).length ? [...new Set(d.environnements.map(projetDeSite))].map((p) => `<a class="badge" href="#acces" data-projet="${h(p)}" data-cible="acces">${h(p)}</a>`).join("") : `<span class="muet petit">${t("No project uses this server yet.")}</span>`}</div>
      <div class="muet petit srv-auth">${t("Athanor connects with: {0}", [t(AUTH_SRV[x.auth] || "an SSH key")])}${x.auth === "mot_de_passe" ? "" : " · " + (x.mot_de_passe_coupe ? t("Password logins are cut: Athanor and you connect with keys only.") : t("Password logins are still open on this server."))}</div>
      ${!distant && (x.roles || []).includes("prod") ? `<div class="ligne m0 srv-role-prod"><span class="muet petit">${t("Old Production role: every plan on this server waits for your accord. Production is now chosen on each project's deployment.")}</span><button type="button" class="btn btn-petit" data-srv-sans-prod>${t("Remove the Production role")}</button></div>` : ""}
      <div class="muet petit">${f && f.date ? h(t("Sheet read {0}", [dateLisible(f.date)])) : ""}${x.vu ? (f && f.date ? " · " : "") + h(t("Seen {0}", [dateLisible(x.vu)])) : ""}</div>
      ${distant ? `<p class="muet petit m0">${t("Read only from this device: the server is changed on the computer.")}</p>${srv.termDistance && !attente ? `<div class="ligne m0"><a class="btn btn-primaire" href="#terminal/${encodeURIComponent(x.id)}">${t("Connect")}</a></div>` : ""}` : `<div class="ligne m0">
        ${attente ? "" : `<a class="btn btn-primaire" href="#terminal/${encodeURIComponent(x.id)}" data-srv-connecter>${t("Connect")}</a>`}
        ${attente ? `<button type="button" class="btn btn-primaire" data-srv-verifier="${h(x.id)}">${t("Verify")}</button>` : `<button type="button" class="btn" data-srv-rafraichir>${ic("actualiser")} ${t("Refresh")}</button>`}
        ${!attente && !x.mot_de_passe_coupe && x.auth !== "mot_de_passe" ? `<button type="button" class="btn" data-srv-couper="${h(x.id)}">${t("Cut password logins")}</button>` : ""}
        ${attente || x.auth === "mot_de_passe" ? "" : `<button type="button" class="btn" data-srv-durcir="${h(x.id)}" title="${h(t("A fixed plan: a user with sudo instead of root, SSH keys only, no root login, a firewall that refuses all but SSH, 80 and 443, security updates, the clock synchronised, Caddy. Each step already in place is skipped; you accept the plan first."))}">${t("Harden this server")}</button>`}</div>`}
    </div>
    ${blocTaches(ta, distant, (d.annulations || []).length ? `<div class="srv-annulations"><h4 class="m0">${t("Changes waiting for confirmation")}</h4>
      <p class="muet petit">${t("Athanor put a safety net on these firewall or SSH changes: unless you keep them, the server undoes them by itself when the countdown ends.")}</p>
      ${d.annulations.map((a) => `<div class="ligne m0"><code>${h(a.quoi)}</code><span class="muet petit" data-srv-echeance="${h(a.echeance)}"></span>${distant ? "" : `<button type="button" class="btn btn-primaire" data-srv-garder="${h(a.id)}">${t("Keep this change")}</button>`}</div>`).join("")}</div>` : "", d.environnements || [])}
    ${f ? ficheServeur(f) : `<div class="vide">${attente ? t("Its sheet is made once Athanor reaches the server with its key.") : t("Its sheet is not made yet.")}</div>`}
    ${d.runbook ? `<details class="bloc srv-runbook"><summary><b>${t("Server logbook")}</b> <span class="muet petit">${t("What was done on this server, its backups and how to go back, kept by Athanor and its agents.")}</span></summary><pre class="chat-code srv-runbook-texte">${h(d.runbook)}</pre></details>` : ""}
    ${distant ? "" : `<div class="bloc srv-retirer"><h3>${t("Remove this server")}</h3>
      <p class="muet petit">${t("Athanor forgets it and its sheet; nothing is changed on the server. Its key stays in the vault unless you tick the box.")}</p>
      <label class="radio"><input type="checkbox" id="srv-retirer-cle"${x.cle ? "" : " disabled"}> ${t("Also remove its key from the vault")}</label>
      <div class="ligne m0"><button type="button" class="btn btn-danger" data-srv-retirer>${t("Remove")}</button></div></div>`}
  </div>`;
};
// --- A server's tasks (M99): asked here, run by the ops lead agent; its plans are decided on their approval cards
const ETATS_TACHE_SRV = () => ({ preparation: [t("Reading the server"), "pv-claude"], critique: [t("Security critic reading the plan"), "pv-claude"],
  attente_accord: [t("Waiting for your decision"), "pv-vous"], application: [t("Applying the plan"), "pv-claude"], verification: [t("External check"), "pv-claude"],
  finie: [t("Done"), "pv-ok"], echec: [t("Failed"), "pv-vous"], arretee: [t("Stopped"), "pv-vous"] });
const tacheFinie = (x) => ["finie", "echec", "arretee"].includes(x.etat);
// the two tasks Athanor launches itself for a project's deployment carry an English brief for their agent: the list says them in the page's language
function titreTache(x) {
  const a = /^First deployment of project (.+?) \(/.exec(x.texte), b = /^Project "([^"]+)": .*Prepare these servers now/s.exec(x.texte);
  return a ? t("First deployment of project {0}", [a[1]]) : b ? t("Preparation of the servers of project {0}", [b[1]]) : x.texte;
}
function dureeTache(x) {
  const s = Math.max(0, Math.round(((x.fin ? Date.parse(x.fin) : Date.now()) - Date.parse(x.cree)) / 1000));
  return s < 60 ? t("{0} s", [s]) : s < 3600 ? t("{0} min", [Math.round(s / 60)]) : t("{0} h", [(s / 3600).toFixed(1)]);
}
// N10: a failure Athanor knows what to do about says it right after its reason (the task's card, the assistant's thread)
const raisonEtConseil = (d) => t(d) + (SOLUTIONS_TERMINAL[d] ? ". " + t(SOLUTIONS_TERMINAL[d]) : "");
function carteTacheServeur(x, plans, distant) {
  const [lib, cl] = ETATS_TACHE_SRV()[x.etat] || [x.etat, ""], heure = (d) => new Date(d).toLocaleTimeString(document.documentElement.lang || "en", { hour: "2-digit", minute: "2-digit" });
  const etapes = (x.historique || []).map((e) => `<li><span class="muet">${h(heure(e.t))}</span> ${h((ETATS_TACHE_SRV()[e.etat] || [e.etat])[0])}${["echec", "arretee"].includes(e.etat) && e.detail ? ` <span class="muet">— ${h(raisonEtConseil(e.detail))}</span>` : ""}</li>`).join("");
  const blocsPlans = (x.plans || []).map((id, i) => {
    const p = plans[id], attend = x.etat === "attente_accord" && i === x.plans.length - 1;
    if (!p) return `<p class="muet petit">${h(t("Plan {0}: no longer kept.", [i + 1]))}</p>`;
    const faites = (p.etapes || []).filter((e) => e.etat === "ok").length;
    return `<div class="srv-tache-plan"><h4 class="m0">${h(t("Plan {0}", [i + 1]))} <span class="muet petit">${h(t("Steps applied: {0} of {1}", [faites, (p.etapes || []).length]))}</span></h4>${blocPlan({}, p)}
      ${attend ? `<p class="m0"><a href="#pourvous" class="btn btn-primaire" data-srv-tache-carte="${h(id)}">${t("Decide on its card")}</a></p>` : ""}</div>`;
  }).join("");
  const v = x.verification;
  return `<details class="srv-tache" data-tache="${h(x.id)}"${srv.ouvertes.has(x.id) ? " open" : ""}><summary><span class="pv-etat ${cl}">${h(lib)}</span> <span class="srv-tache-texte" title="${h(titreTache(x))}">${h(titreTache(x))}</span>
      <span class="muet petit">${h(dateLisible(x.cree))} · ${h(dureeTache(x))}</span></summary>
    <div class="srv-tache-corps">${titreTache(x) === x.texte ? `<p class="pv-details">${h(x.texte)}</p>` /* B2: Athanor's own task says what it is in the page's language, its agent's English brief folded under it */
        : `<p class="pv-details">${h(titreTache(x))}</p><details class="petit"><summary class="muet">${t("The brief Athanor gave its agent (in English)")}</summary><p class="pv-details">${h(x.texte)}</p></details>`}
      ${x.forcee ? `<p class="petit pv-vous">${t("Forced in native Windows mode, without the barrier.")}</p>` : ""}
      <ol class="srv-tache-etapes petit">${etapes}</ol>
      ${blocsPlans || (tacheFinie(x) ? `<p class="muet petit">${t("No plan: nothing was changed on the server.")}</p>` : "")}
      ${v ? `<div class="pv-note"><strong>${t("External check")}</strong> <span class="pv-etat ${v.verdict === "ok" ? "pv-ok" : "pv-vous"}">${v.verdict === "ok" ? t("Passed") : t("Failed")}</span>
        ${(v.lignes || []).length ? `<ul class="petit m0">${v.lignes.map((l) => `<li>${h(l)}</li>`).join("")}</ul>` : ""}</div>` : ""}
      ${x.resultat ? `<div class="pv-note"><strong>${t("The agent's answer")}</strong><p class="m0 srv-tache-resultat">${h(x.resultat)}</p></div>` : ""}
      ${!tacheFinie(x) && !distant ? `<div class="ligne m0"><button type="button" class="btn btn-danger" data-srv-tache-arreter="${h(x.id)}">${t("Stop")}</button></div>` : ""}
    </div></details>`;
}
function blocTaches(ta, distant, annulations, envs) {
  const l = (ta || {}).taches || [];
  return `<div class="bloc srv-taches"><h3>${t("Tasks")}${l.length ? ` <span class="muet">${l.length}</span>` : ""}</h3>
    ${distant ? `<p class="muet petit">${t("Tasks are launched from the computer; their plans are decided on their cards, on the For you page.")}</p>` : `<form id="srv-tache-form" class="srv-tache-form">
      <label for="srv-tache-texte"><b>${t("What should be done on this server?")}</b></label>
      <textarea id="srv-tache-texte" rows="3" maxlength="4000" placeholder="${h(t("e.g. Install nginx and serve my site over HTTPS"))}">${h(srv.texte)}</textarea>
      <p class="muet petit m0">${t("The Servers agent reads the server, then proposes a plan. Nothing changes before you accept it on its card; a security critic reads it first, the paths a step names are archived before it runs, a file the agent rewrites keeps its previous copy, and an external check follows.")}</p>
      ${(ta || {}).natif ? `<p class="petit pv-vous m0">${t((ta || {}).sans_rappels ? "Native Windows mode has no barrier: your tasks are forced without asking (warnings turned off in Settings › Options), and logged." : "Native Windows mode has no barrier: a task runs only if you force it, with Athanor's password.")}</p>` : ""}
      ${envs.length ? `<label class="petit" for="srv-tache-env">${t("For the project")} <select id="srv-tache-env"><option value="">${t("None (this server only)")}</option>${envs.map((pe) => `<option value="${h(pe)}">${h(envs.filter((x) => projetDeSite(x) === projetDeSite(pe)).length > 1 ? pe : projetDeSite(pe))}</option>`).join("")}</select></label>
      <p class="muet petit m0">${t("With a project, the agent can also change the DNS, HTTPS and protection of its site's address, on that name only.")}</p>` : ""}
      <div class="ligne m0"><button type="submit" class="btn">${t("Launch")}</button></div></form>`}
    ${annulations}
    ${ta ? l.length ? l.map((x) => carteTacheServeur(x, ta.plans || {}, distant)).join("") : `<p class="muet petit">${t("No task yet on this server.")}</p>` : `<p class="muet petit">${t("The tasks cannot be read right now.")}</p>`}
  </div>`;
}
$("#page").addEventListener("toggle", (ev) => { // a task opened stays open across a live refresh
  const d = ev.target; if (etat.page !== "serveur" || !d.matches || !d.matches(".srv-tache")) return;
  if (d.open) srv.ouvertes.add(d.dataset.tache); else srv.ouvertes.delete(d.dataset.tache);
}, true);
$("#page").addEventListener("input", (ev) => { if (etat.page === "serveur" && ev.target.id === "srv-tache-texte") srv.texte = ev.target.value; });
$("#page").addEventListener("submit", async (ev) => {
  if (etat.page !== "serveur" || ev.target.id !== "srv-tache-form") return;
  ev.preventDefault();
  const champ = $("#srv-tache-texte"), texte = champ.value.trim(), b = ev.submitter || ev.target.querySelector("[type=submit]");
  if (!texte) return champ.focus();
  b.disabled = true;
  try {
    const r = await lancerTacheSrv(srv.fiche.id, texte, ($("#srv-tache-env") || {}).value || "");
    if (!r) return;
    srv.texte = ""; srv.ouvertes.add(r.tache.id);
    toast(t("Task launched: the agent reads the server first."), "ok");
    rendrePage();
  } finally { b.disabled = false; }
});
// a task launched on a server (its sheet, the assistant beside its terminal); native Windows mode proposes WSL, or
// forcing it with Athanor's password; null when nothing was launched (the error already shown)
// "project/site", the server's name for a project's deployment → the project (an older project may have several sites)
const projetDeSite = (pe) => pe.slice(0, pe.lastIndexOf("/"));
const lancerTacheSrv = (id, texte, env, terminal, depuis, suite) => lancerSansBarriere("serveurs/" + encodeURIComponent(id) + "/taches", { texte, env, terminal, depuis, suite });
function lancerSansBarriere(url, corps) { // M293: also the project's first deployment ("Prepare now")
  return api(url, "POST", corps).catch(async (e) => {
    if (!e.data || !e.data.proposer_wsl) throw e;
    const { choix: c, coche } = await choisir(t("Athanor runs directly on Windows, with no barrier: Claude, while working on your servers, would act with all your rights on this PC. Switch to WSL, the Linux built into Windows, which puts that barrier, or force this task if you accept the risk."),
      [{ id: "wsl", texte: t("Switch to WSL"), primaire: true }, { id: "forcer", texte: t("Force this task"), danger: true }, { id: "", texte: t("Cancel") }], { titre: t("Native Windows mode"), case: t("Don't remind me again") });
    if (c === "wsl") { location.hash = "#options@bloc-direct"; return null; }
    if (c !== "forcer") return null;
    // M240r2: the same switch as Settings › Options, the password once; this task then goes through without asking
    if (coche) return (await rappelsNatif(true)) ? api(url, "POST", corps) : null;
    const p = await preuveMdp(t("Forcing a Servers task without the barrier: retype Athanor's password."), { ok: t("Force this task"), danger: true }, t("Force this task without the barrier?"));
    return p ? api(url, "POST", { ...corps, forcer: true, ...p }) : null;
  }).catch((e) => { if (e.message !== t("Locked")) toast(e.message, "erreur"); return null; });
}
// native mode's reminders (the one switch, kept in the preferences): turning them off asks for Athanor's password
async function rappelsNatif(off) {
  const p = off ? await preuveMdp(t("Turning off native Windows mode's warnings: retype Athanor's password. Servers tasks will then be forced without asking; every forcing stays logged."), { ok: t("Turn off the warnings"), danger: true }, t("Turn off native Windows mode's warnings?")) : {};
  if (!p) return false;
  return !!(await action(api("options/rappels-natif", "POST", { actif: off, ...p })));
}
// auto-lock (note 12h28 §3): a longer delay asks for the password; the select goes back on a refusal
async function verrouAuto(i) {
  const ordre = ["15m", "1h", "8h", "fermeture", "jamais"], avant = i.dataset.avant || "1h";
  const p = ordre.indexOf(i.value) > ordre.indexOf(avant) ? await preuveMdp(t("A longer automatic lock delay: retype Athanor's password."), { ok: t("Change") }, t("Lock automatically less often?")) : {};
  const r = p ? await action(api("options/verrou-auto", "POST", { valeur: i.value, ...p })) : null;
  if (r) { i.dataset.avant = r.verrou_auto; rafraichir(); } else i.value = avant;
}
// the countdown of the changes waiting for confirmation; at its end the server has undone the change: read it again
setInterval(() => {
  let fini = false;
  for (const e of document.querySelectorAll("[data-srv-echeance]")) {
    const s = Math.max(0, Math.round((Date.parse(e.dataset.srvEcheance) - Date.now()) / 1000));
    e.textContent = t("Undone automatically in {0}", [`${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`]);
    if (s === 0 && !e.dataset.fini) { e.dataset.fini = "1"; fini = true; }
  }
  if (fini && etat.page === "serveur") setTimeout(rendrePage, 3000);
}, 1000);
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "serveur") return;
  const tout = ev.target.closest("[data-srv-tout]");
  if (tout) { const c = tout.dataset.srvTout; if (srv.ouvertes.has(c)) srv.ouvertes.delete(c); else srv.ouvertes.add(c); return rendrePage(); }
  const b = ev.target.closest("[data-srv-rafraichir], [data-srv-couper], [data-srv-durcir], [data-srv-verifier], [data-srv-retirer], [data-srv-garder], [data-srv-tache-arreter], [data-srv-tache-carte], [data-srv-sans-prod]");
  if (!b) return;
  const x = srv.fiche, url = "serveurs/" + encodeURIComponent(x.id), d = b.dataset;
  if (d.srvTacheCarte) { etat.apprCible = d.srvTacheCarte; return; } // the link opens For you, where the card is scrolled to
  if (d.srvTacheArreter) {
    if (!(await confirmer(t("Stop this task? Its agent is cut at once and its access revoked; a change already made stays (see the server logbook)."), { ok: t("Stop"), danger: true }))) return;
    b.disabled = true;
    if (await action(api(url + "/taches/" + encodeURIComponent(d.srvTacheArreter) + "/arreter", "POST"))) toast(t("Task stopped."), "ok");
    return rendrePage();
  }
  if (d.srvGarder) {
    b.disabled = true;
    if (await action(api(url, "POST", { garder: d.srvGarder }))) toast(t("Change kept: its automatic rollback is cancelled."), "ok");
    return rendrePage();
  }
  if (d.srvSansProd !== undefined) {
    const q = t("Remove the Production role from {0}? Its plans then follow the permissions, unless it serves a project's Production deployment.", [x.nom]);
    const p = await preuveMdp(q + " " + t("Retype Athanor's password."), { ok: t("Remove the role") }, q); // C37
    if (!p || !(await action(api(url, "POST", { roles: (x.roles || []).filter((r) => r !== "prod"), ...p })))) return;
    toast(t("{0} no longer has the Production role.", [x.nom]), "ok");
    return rendrePage();
  }
  if (d.srvRetirer !== undefined) {
    const cle = $("#srv-retirer-cle").checked;
    const texte = cle ? t("Remove {0} and its key from the vault? Nothing is changed on the server.", [x.nom]) : t("Remove {0}? Its key stays in the vault; nothing is changed on the server.", [x.nom]);
    const p = await preuveMdp(texte + " " + t("Retype Athanor's password."), { ok: t("Remove"), danger: true }, texte); // C37
    if (!p || !(await action(api(url, "DELETE", p)))) return;
    if (cle) await action(api("coffre/" + encodeURIComponent(x.cle), "DELETE"));
    toast(t("{0} removed.", [x.nom]), "ok");
    location.hash = "#serveurs"; return;
  }
  const texte = b.textContent;
  b.disabled = true;
  if (d.srvRafraichir !== undefined || d.srvDurcir) b.textContent = t("Reading the server…");
  try {
    // a refusal the terminal knows what to do about says it here too (M313b3)
    const r = await action(api(d.srvVerifier ? "serveurs/ajouter" : url, "POST", d.srvVerifier ? { id: x.id } : d.srvCouper ? { couper_mot_de_passe: true } : d.srvDurcir ? { durcir: true } : { rafraichir: true })
      .catch((e) => { const sol = SOLUTIONS_TERMINAL[e.data && e.data.erreur_key]; if (sol) e.message += ". " + t(sol); throw e; }));
    if (!r) return;
    if (d.srvDurcir) { toast(r.deja ? t("{0} is already hardened: every step is in place.", [x.nom]) : t("Hardening plan ready ({0} steps): read it and accept it in Approvals.", [String(r.etapes.length)]), "ok"); return; }
    if (r.fiche_erreur) toast(t(r.fiche_erreur), "erreur");
    toast(d.srvCouper ? t("Password logins are cut on {0}.", [x.nom]) : d.srvVerifier ? t("{0} added", [x.nom]) : t("Sheet of {0} read again.", [x.nom]), "ok");
  } finally { b.disabled = false; b.textContent = texte; }
  rendrePage();
});

// --- Terminal (#terminal/<id>, M231b): the shell is opened by the Go side (serveurs_terminal.go) with the vault's
// key; the page only exchanges bytes with it and draws them with xterm.js (app/static/xterm, MIT, loaded here only)
const term = { id: "", serveur: "", session: "", nom: "", x: null, fit: null, el: null, lecteur: null, attente: "", enVol: false, msg: null, obs: null, essai: null, reco: "" };
const FINS_TERMINAL = { disconnected: "You disconnected.", ended: "The session ended on the server (exit, or the connection was lost).",
  idle: "Closed after 15 minutes without activity.", abandoned: "Closed: nobody looked at it for a minute.",
  reconnect_failed: "The server stopped answering: Athanor tried to reconnect {0} times without success. Check that the server is on, then try again.",
  unstable: "The connection kept dropping (lost again after 3 reconnections in 5 minutes): Athanor stopped trying. Check the network or the server, then try again.",
  password_refused: "The connection was lost and the server now refuses the password: Athanor did not try again (repeated failures can get this computer banned). Update the password in the vault, then connect again.",
  key_refused: "The connection was lost and the server now refuses the key: Athanor did not try again. Check that its public part is still in ~/.ssh/authorized_keys, then connect again.",
  fingerprint_changed: "The connection was lost and the server's host fingerprint changed: Athanor did not reconnect (someone may be in the middle). Check the server, then remove it and add it again.",
  server_removed: "The connection was lost and this server is no longer in your list: Athanor did not reconnect." };
// a refusal in plain words, then what to do about it (the Go side already says it for a refused key or a changed fingerprint)
const SOLUTIONS_TERMINAL = {
  "The server did not answer": "Check that the server is on and that its address and port are right, then try again.",
  "The vault is locked: unlock Athanor to use this secret": "Unlock Athanor with its password, then connect again.",
  "Too many terminals are open: close one first": "Disconnect a terminal you no longer use, or wait a minute for a closed page's terminal to end.",
  "This terminal is already open in another window": "Use that window, or close it: this one can read the terminal a moment later.",
  "The server refused to open a terminal": "The server accepted the key but not a shell for this user: check the user's shell on the server.",
  "Not available from a remote device": "The terminal is off from paired devices: allow it on the computer, in Remote › Permissions.",
};
// the terminal's themes (M231d), written by hand from each project's published colours (all MIT, docs/CREDITS.md) and
// lightened where a colour read below 4.5:1 on its background: TestPalettesTerminal checks every contrast
const PALETTES_TERMINAL = {
  "athanor-sombre": { background: "#141b24", foreground: "#e9eef3", cursor: "#3fc6a5", cursorAccent: "#141b24", selectionBackground: "#3a4b60",
    black: "#1b2430", red: "#f2777a", green: "#7fd88f", yellow: "#f0c674", blue: "#6cb6ff", magenta: "#d6a0f5", cyan: "#5fd7d7", white: "#c9d1d9",
    brightBlack: "#7d8b99", brightRed: "#ff9a9c", brightGreen: "#a3f0ae", brightYellow: "#ffe08a", brightBlue: "#9ccfff", brightMagenta: "#e8c1ff", brightCyan: "#8ff0f0", brightWhite: "#ffffff" },
  "athanor-clair": { background: "#fbfbf9", foreground: "#1f2933", cursor: "#0f7a62", cursorAccent: "#fbfbf9", selectionBackground: "#c8dbf5",
    black: "#1f2933", red: "#b42318", green: "#1f7a33", yellow: "#8a5a00", blue: "#1f5fbf", magenta: "#8e3fb0", cyan: "#0e6f78", white: "#59636e",
    brightBlack: "#4a5560", brightRed: "#c9372c", brightGreen: "#256f3a", brightYellow: "#7a4f00", brightBlue: "#2c69cb", brightMagenta: "#7a4fd6", brightCyan: "#0b6570", brightWhite: "#2b3640" },
  solarized: { background: "#002b36", foreground: "#93a1a1", cursor: "#2aa198", cursorAccent: "#002b36", selectionBackground: "#093844",
    black: "#073642", red: "#e46a68", green: "#859900", yellow: "#b58900", blue: "#3a96dd", magenta: "#de66a0", cyan: "#2aa198", white: "#eee8d5",
    brightBlack: "#83959b", brightRed: "#e5703a", brightGreen: "#9cb500", brightYellow: "#d4a10f", brightBlue: "#6aaee6", brightMagenta: "#9c9fe0", brightCyan: "#4fc0b5", brightWhite: "#fdf6e3" },
  nord: { background: "#2e3440", foreground: "#d8dee9", cursor: "#88c0d0", cursorAccent: "#2e3440", selectionBackground: "#4c566a",
    black: "#3b4252", red: "#da878e", green: "#a3be8c", yellow: "#ebcb8b", blue: "#81a1c1", magenta: "#b895b2", cyan: "#88c0d0", white: "#e5e9f0",
    brightBlack: "#949fb3", brightRed: "#e0959b", brightGreen: "#b5cfa0", brightYellow: "#f2d9a6", brightBlue: "#9bb6d3", brightMagenta: "#c8a6c2", brightCyan: "#8fbcbb", brightWhite: "#eceff4" },
  dracula: { background: "#282a36", foreground: "#f8f8f2", cursor: "#f8f8f2", cursorAccent: "#282a36", selectionBackground: "#44475a",
    black: "#21222c", red: "#ff5555", green: "#50fa7b", yellow: "#f1fa8c", blue: "#bd93f9", magenta: "#ff79c6", cyan: "#8be9fd", white: "#f8f8f2",
    brightBlack: "#8691be", brightRed: "#ff6e6e", brightGreen: "#69ff94", brightYellow: "#ffffa5", brightBlue: "#d6acff", brightMagenta: "#ff92df", brightCyan: "#a4ffff", brightWhite: "#ffffff" },
  gruvbox: { background: "#282828", foreground: "#ebdbb2", cursor: "#ebdbb2", cursorAccent: "#282828", selectionBackground: "#504945",
    black: "#3c3836", red: "#ed645b", green: "#a9a823", yellow: "#d79921", blue: "#5f9ea2", magenta: "#c67999", cyan: "#7aae7c", white: "#a89984",
    brightBlack: "#9c8e80", brightRed: "#fb5946", brightGreen: "#b8bb26", brightYellow: "#fabd2f", brightBlue: "#83a598", brightMagenta: "#d3869b", brightCyan: "#8ec07c", brightWhite: "#ebdbb2" },
  "one-dark": { background: "#282c34", foreground: "#abb2bf", cursor: "#528bff", cursorAccent: "#282c34", selectionBackground: "#3e4451",
    black: "#3a3f4b", red: "#e2757d", green: "#98c379", yellow: "#e5c07b", blue: "#61afef", magenta: "#c678dd", cyan: "#56b6c2", white: "#abb2bf",
    brightBlack: "#91959e", brightRed: "#ec8b92", brightGreen: "#addb8e", brightYellow: "#f0d197", brightBlue: "#86c3f5", brightMagenta: "#d896e8", brightCyan: "#79c9d3", brightWhite: "#e6e9ef" },
};
const NOMS_PALETTES = { "athanor-clair": "Athanor light", "athanor-sombre": "Athanor dark", solarized: "Solarized", nord: "Nord", dracula: "Dracula", gruvbox: "Gruvbox", "one-dark": "One Dark" };
// theme "" follows Athanor's own light or dark look; term.essai is what the open Settings panel shows live, until Save or Cancel
const REGLAGES_TERMINAL = { theme: "", taille: 14, curseur: "block", interligne: 1 };
const reglagesTerminal = () => { try { return { ...REGLAGES_TERMINAL, ...JSON.parse(localStorage.getItem("athanor.terminal.reglages") || "{}") }; } catch { return { ...REGLAGES_TERMINAL }; } };
const reglagesActifs = () => term.essai || reglagesTerminal();
const paletteTerminal = (r = reglagesActifs()) => PALETTES_TERMINAL[r.theme] || PALETTES_TERMINAL[["clair", "sable"].includes(etat.theme) ? "athanor-clair" : "athanor-sombre"];
function appliquerReglagesTerminal() {
  const hote = $("#term-hote"), r = reglagesActifs(), p = paletteTerminal(r); if (hote) hote.style.background = p.background;
  if (!term.x) return;
  Object.assign(term.x.options, { theme: p, fontSize: r.taille, cursorStyle: r.curseur, lineHeight: r.interligne });
  if (term.el.isConnected && term.el.offsetWidth) term.fit.fit();
}
function panneauReglagesTerminal() {
  const r = term.essai, choix = (v, n) => `<label class="term-theme${r.theme === v ? " actif" : ""}"><input type="radio" name="term-theme" value="${v}"${r.theme === v ? " checked" : ""} data-term-reglage="theme">
    ${v ? `<span class="term-apercu" aria-hidden="true" style="background:${PALETTES_TERMINAL[v].background};color:${PALETTES_TERMINAL[v].foreground}">$ ${["red", "green", "yellow", "blue", "magenta"].map((c) => `<i style="background:${PALETTES_TERMINAL[v][c]}"></i>`).join("")}</span>` : `<span class="term-apercu term-apercu-auto" aria-hidden="true"></span>`}
    <span class="term-theme-nom">${t(n)}</span></label>`;
  return `<div class="bloc term-reglages" id="term-reglages" role="group" aria-label="${h(t("Terminal settings"))}">
    <fieldset class="m0"><legend>${t("Theme")}</legend><div class="term-themes">${choix("", "Like Athanor (light or dark)")}${Object.entries(NOMS_PALETTES).map(([v, n]) => choix(v, n)).join("")}</div></fieldset>
    <div class="term-reglages-ligne">
      <label>${t("Text size")} <input type="range" min="10" max="24" step="1" value="${r.taille}" data-term-reglage="taille"> <output>${r.taille}</output></label>
      <label>${t("Line spacing")} <input type="range" min="1" max="1.6" step="0.1" value="${r.interligne}" data-term-reglage="interligne"> <output>${r.interligne.toFixed(1)}</output></label>
      <label>${t("Cursor")} <select data-term-reglage="curseur">${[["block", "Block"], ["underline", "Underline"], ["bar", "Bar"]].map(([v, n]) => `<option value="${v}"${r.curseur === v ? " selected" : ""}>${t(n)}</option>`).join("")}</select></label>
    </div>
    <div class="ligne m0"><button type="button" class="btn btn-primaire" data-term-reglages-ok>${t("Save")}</button><button type="button" class="btn" data-term-reglages-annuler>${t("Cancel")}</button></div>
  </div>`;
}
// Settings opens the panel on a copy (live preview); Save keeps it, Cancel (or Escape, or leaving the page) puts the old one back
function reglagesTerminalOuverts(ouvrir, garder) {
  if (garder && term.essai) localStorage.setItem("athanor.terminal.reglages", JSON.stringify(term.essai));
  term.essai = ouvrir ? reglagesTerminal() : null;
  const z = $("#term-reglages-zone"); if (z) z.innerHTML = term.essai ? panneauReglagesTerminal() : "";
  $("[data-term-reglages]")?.setAttribute("aria-expanded", !!term.essai);
  hauteurTerminal(); appliquerReglagesTerminal();
  if (ouvrir) $("#term-reglages input:checked")?.focus(); else if (term.x && !term.msg) term.x.focus();
}
let xtermCharge;
function chargerXterm() {
  if (window.Terminal) return Promise.resolve();
  const script = (src) => new Promise((ok, ko) => { const s = document.createElement("script"); s.src = src; s.onload = ok; s.onerror = () => ko(new Error(t("Error {0}", [src]))); document.head.append(s); });
  if (!document.querySelector('link[href="xterm/xterm.css"]')) { const l = document.createElement("link"); l.rel = "stylesheet"; l.href = "xterm/xterm.css"; document.head.append(l); }
  return (xtermCharge ||= script("xterm/xterm.js").then(() => script("xterm/addon-fit.js")).catch((e) => { xtermCharge = null; throw e; }));
}
// The connection's tabs (one server): several terminals (each its own SSH session, kept reading while another is
// shown), several SFTP views, and the assistant's own connection when it works apart (what it types, what comes back).
// term holds the terminal shown; the others wait in their tab (etat); sf.local/sf.serveur the SFTP shown.
const ong = { serveur: "", liste: [], ssh: "", sftp: "", n: 0, ia: [], dep: [], vue: "ia", minuteur: null };
const TACHE_FINIE = ["finie", "echec", "arretee"];
const CHAMPS_TERM = ["x", "fit", "el", "session", "lecteur", "msg", "attente", "enVol", "reco", "obs"];
const cleSession = () => "athanor.terminal." + term.id + (ong.ssh && ong.ssh !== "t1" ? "." + ong.ssh : "");
function initOnglets() {
  if (ong.serveur === term.id) return;
  for (const o of ong.liste) if (o.etat && o.etat.lecteur) o.etat.lecteur.abort(); // another server: its tabs' readers stop
  Object.assign(ong, { serveur: term.id, liste: [{ cle: "t1", type: "ssh", num: 1 }, { cle: "s1", type: "sftp", num: 1 }], ssh: "t1", sftp: "s1", n: 1, ia: [] });
}
const nomOnglet = (o) => o.nom || (o.type === "ssh" ? t("Terminal {0}", [o.num]) : t("SFTP {0}", [o.num]));
function ongletsConnexion() {
  initOnglets();
  const vue = sf.onglet, bouton = (o) => {
    const actif = o.type === "ssh" ? vue === "terminal" && ong.ssh === o.cle : vue === "sftp" && ong.sftp === o.cle, seul = ong.liste.filter((x) => x.type === o.type).length === 1;
    return `<span class="term-tab${actif ? " actif" : ""}"><button type="button" role="tab" aria-selected="${actif}" data-term-tab="${o.cle}" title="${h(t("Double-click to rename"))}">${h(nomOnglet(o))}</button>${seul ? "" : `<button type="button" class="term-tab-x" data-term-tab-fermer="${o.cle}" aria-label="${h(t("Close {0}", [nomOnglet(o)]))}">×</button>`}</span>`;
  };
  const projets = [...new Set(ong.dep.map((x) => x.env.split("/")[0]))];
  const tabIA = (cle, nom, l) => `<span class="term-tab term-tab-ia${vue === "ia-vue" && ong.vue === cle ? " actif" : ""}"><button type="button" role="tab" aria-selected="${vue === "ia-vue" && ong.vue === cle}" data-term-tab="${h(cle)}">${l.some((x) => !TACHE_FINIE.includes(x.etat)) ? ic("lecture") + " " : ""}${h(nom)}</button></span>`;
  return `<div class="onglets term-onglets term-tabs" role="tablist" aria-label="${h(t("Connection views"))}">
    ${ong.liste.map(bouton).join("")}
    ${ong.ia.length ? tabIA("ia", t("AI · assistant (separate connection)"), ong.ia) : ""}
    ${projets.map((p) => tabIA("dep:" + p, t("Deployment · {0}", [p]), ong.dep.filter((x) => x.env.split("/")[0] === p))).join("")}
    <button type="button" class="btn btn-petit" data-term-tab-nouveau="ssh">+ ${t("Terminal")}</button><button type="button" class="btn btn-petit" data-term-tab-nouveau="sftp">+ ${t("SFTP")}</button>
    <span class="espace"></span>
    <button type="button" role="tab" class="term-onglet-ia" aria-selected="${vue === "ia"}" data-term-onglet="ia">${t("Assistant")}</button></div>`;
}
// a tab's name being typed is never drawn over by a refresh (the assistant's tasks): its end draws the tabs (force)
function majOnglets(force) { const z = $(".term-tabs"); if (z && (force || !(document.activeElement && document.activeElement.matches(".term-tab-champ")))) z.outerHTML = ongletsConnexion(); }
// the terminal shown changes: the one left keeps its session and its reader, only its screen leaves the page
function montrerSsh(cle) {
  const avant = ong.liste.find((o) => o.cle === ong.ssh), cible = ong.liste.find((o) => o.cle === cle);
  if (!cible) return;
  if (cle !== ong.ssh) {
    if (avant) { avant.etat = Object.fromEntries(CHAMPS_TERM.map((k) => [k, term[k]])); if (term.el) term.el.remove(); if (term.obs) term.obs.disconnect(); }
    Object.assign(term, { x: null, fit: null, el: null, session: "", lecteur: null, msg: null, attente: "", enVol: false, reco: "", obs: null }, cible.etat || {}, { serveur: term.id });
    ong.ssh = cle;
    if (!term.msg) messageTerminal(null); // the message of the terminal left stays with it
  }
  ongletTerminal("terminal"); majOnglets(); monterTerminal();
}
function montrerSftp(cle) {
  const avant = ong.liste.find((o) => o.cle === ong.sftp), cible = ong.liste.find((o) => o.cle === cle);
  if (!cible) return;
  if (cle !== ong.sftp) {
    if (avant) avant.etat = { local: sf.local, serveur: sf.serveur };
    sf.local = cible.etat ? cible.etat.local : panneauSftp(); sf.serveur = cible.etat ? cible.etat.serveur : panneauSftp();
    ong.sftp = cle;
    if (!cible.etat) { chargerPanneau("local", ""); chargerPanneau("serveur", ""); }
  }
  ongletTerminal("sftp"); majOnglets();
}
function fermerOnglet(cle) {
  const o = ong.liste.find((x) => x.cle === cle); if (!o) return;
  const autre = ong.liste.find((x) => x.type === o.type && x.cle !== cle); if (!autre) return;
  if (o.type === "ssh") {
    const montre = cle === ong.ssh;
    if (montre) { if (term.session) agirTerminal({ fermer: true }); montrerSsh(autre.cle); }
    const e = o.etat || {};
    if (e.lecteur) e.lecteur.abort();
    if (e.session && !montre) fetch(`api/serveurs/${encodeURIComponent(term.id)}/terminal/${encodeURIComponent(e.session)}`, { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: '{"fermer":true}' }).catch(() => {});
    if (e.obs) e.obs.disconnect(); if (e.x) e.x.dispose();
  } else if (cle === ong.sftp) montrerSftp(autre.cle);
  ong.liste = ong.liste.filter((x) => x.cle !== cle); majOnglets();
}
// the assistant's work in its own connection on this server (and a project's deployment there): read every 3 s
// while the page shows the server; its tab appears once there is something to see
async function suivreIA() {
  clearTimeout(ong.minuteur);
  if (etat.page !== "terminal" || !term.id) return;
  const id = term.id, r = await api(`serveurs/${encodeURIComponent(id)}/taches`).catch(() => null);
  if (etat.page !== "terminal" || id !== term.id) return;
  if (r) {
    const vus = (r.taches || []).filter((x) => (x.actions || []).length), sig = (l) => JSON.stringify(l.map((x) => [x.id, x.etat, (x.actions || []).length]));
    const avant = sig([...ong.ia, ...ong.dep]);
    ong.ia = vus.filter((x) => !x.env && !x.direct).slice(-3); // the owner's assistant in its own connection
    ong.dep = vus.filter((x) => x.env).slice(-3); // a project's deployment on this server: its own session and settings
    if (sig([...ong.ia, ...ong.dep]) !== avant) { majOnglets(); rendreVueIA(); }
  }
  ong.minuteur = setTimeout(suivreIA, 3000);
}
function rendreVueIA() {
  const z = $("#term-ia-vue"); if (!z) return;
  const l = ong.vue === "ia" ? ong.ia : ong.dep.filter((x) => "dep:" + x.env.split("/")[0] === ong.vue);
  z.innerHTML = l.map((x) => `<div class="ia-vue-tache"><div class="ia-vue-tete">${h(x.env ? t("Deployment · {0}", [x.env.split("/")[0]]) : t("AI · assistant (separate connection)"))} <span class="muet">· ${t(TACHE_FINIE.includes(x.etat) ? "finished" : "working")}</span></div>
    ${(x.actions || []).map((a) => `<div class="ia-vue-cmd${a.etat === "erreur" || a.etat === "refusee" ? " erreur" : ""}">$ ${h(a.quoi || a.outil)}</div>${a.sortie ? `<pre class="ia-vue-sortie">${h(a.sortie)}</pre>` : ""}`).join("")}</div>`).join("")
    || `<p class="muet">${t("Nothing yet.")}</p>`;
  if (sf.onglet === "ia-vue") z.scrollTop = z.scrollHeight;
}
$("#page").addEventListener("click", (ev) => {
  if (etat.page !== "terminal") return;
  const b = ev.target.closest("[data-term-tab], [data-term-tab-nouveau], [data-term-tab-fermer]"); if (!b) return;
  const d = b.dataset;
  if (d.termTabFermer) return fermerOnglet(d.termTabFermer);
  if (d.termTabNouveau) {
    const type = d.termTabNouveau, num = Math.max(0, ...ong.liste.filter((x) => x.type === type).map((x) => x.num)) + 1, cle = (type === "ssh" ? "t" : "s") + (++ong.n) + "_" + num;
    const apres = ong.liste.findLastIndex((x) => x.type === type); // the terminals together, then the SFTP views
    ong.liste.splice(apres + 1, 0, { cle, type, num });
    return type === "ssh" ? montrerSsh(cle) : montrerSftp(cle);
  }
  if (d.termTab === "ia" || d.termTab.startsWith("dep:")) { ong.vue = d.termTab; ongletTerminal("ia-vue"); majOnglets(); return rendreVueIA(); }
  const o = ong.liste.find((x) => x.cle === d.termTab); if (!o) return;
  // a double click renames (counted here: the first click draws the tabs again, the browser's dblclick is lost)
  const maint = Date.now(), double = ong.clic && ong.clic.cle === o.cle && maint - ong.clic.t < 450;
  ong.clic = double ? null : { cle: o.cle, t: maint };
  if (double) return renommerOnglet(o);
  return o.type === "ssh" ? montrerSsh(o.cle) : montrerSftp(o.cle);
});
function renommerOnglet(o) { // in place: Enter keeps, Escape leaves
  const b = $(`.term-tabs [data-term-tab="${o.cle}"]`); if (!b) return;
  b.outerHTML = `<input type="text" class="term-tab-champ" maxlength="40" value="${h(nomOnglet(o))}" aria-label="${h(t("Name of this tab"))}">`;
  const c = $(".term-tab-champ"); c.focus(); c.select();
  let fait = false; // Enter draws the tabs again, which blurs the field: once only
  const fin = (garder) => { if (fait) return; fait = true; if (garder && c.value.trim()) o.nom = c.value.trim(); majOnglets(true); };
  c.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); fin(true); } else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); fin(false); } });
  c.addEventListener("blur", () => fin(true), { once: true });
}
pages.terminal = async () => {
  const distant = !!(etat.vue || {}).distant, d = await api("serveurs"), x = d.serveurs.find((s) => s.id === term.id);
  srv.termDistance = !!d.terminal_distance;
  const retour = `<p class="m0"><a href="#serveurs" class="petit">${ic("gauche")} ${t("Servers")}</a></p>`;
  if (!x) return `<div class="serveurs">${retour}<div class="vide"><p><b>${t(d.serveurs.length ? "This server is not in your list." : "No server yet")}</b></p>
    <p class="muet">${t("Add a server first, then press Connect on its card: its terminal opens here.")}</p><a class="btn btn-primaire" href="#serveurs">${t("Servers")}</a></div></div>`;
  const avis = distant && !d.terminal_distance ? [t("The terminal is off from paired devices: a shell is the strongest right on a server."), t("It can be allowed on the computer, in Remote › Permissions.")]
    : x.etat === "inconnu" ? [t("Athanor cannot reach this server with its key yet."), t("Put its public key on the server, then press Verify on its sheet.")] : null;
  term.nom = x.nom;
  return `<div class="serveurs terminal-page" data-onglet="${sf.onglet}">
    <div class="ligne m0 term-barre"><a href="#serveur/${encodeURIComponent(x.id)}" class="petit">${ic("gauche")} ${h(x.nom)}</a>
      <code class="muet petit term-adresse">${h(x.utilisateur)}@${h(x.hote)}</code><span class="pastille attend" id="term-etat">${t("Connecting…")}</span><span class="espace"></span>
      ${avis ? "" : `<span class="muet petit term-aide term-seul">${t(MAC ? "Copy: Cmd+C · Paste: Cmd+V" : "Copy: Ctrl+Shift+C · Paste: Ctrl+Shift+V")}</span>
      <button type="button" class="btn btn-petit term-seul" data-term-copier title="${h(t(MAC ? "Copy: Cmd+C · Paste: Cmd+V" : "Copy: Ctrl+Shift+C · Paste: Ctrl+Shift+V"))}">${t("Copy")}</button><button type="button" class="btn btn-petit term-seul" data-term-coller title="${h(t(MAC ? "Copy: Cmd+C · Paste: Cmd+V" : "Copy: Ctrl+Shift+C · Paste: Ctrl+Shift+V"))}">${t("Paste")}</button>
      <button type="button" class="btn btn-petit term-bascule-ia" data-term-ia aria-pressed="${ia.visible}">${t("Assistant")}</button>
      <button type="button" class="btn btn-petit term-bouton-reglages term-seul" data-term-reglages aria-expanded="${!!term.essai}" aria-controls="term-reglages-zone" title="${h(t("Theme, text size, cursor"))}">${t("Settings")}</button>
      <button type="button" class="btn btn-petit" data-term-deconnecter>${t("Disconnect")}</button>`}</div>
    ${avis ? `<div class="bloc term-message"><p class="m0"><b>${h(avis[0])}</b></p><p class="muet m0">${h(avis[1])}</p><div class="ligne m0"><a class="btn" href="#serveur/${encodeURIComponent(x.id)}">${t("Back to the server")}</a></div></div>`
      : `<div class="bloc term-message" id="term-message" role="alert" hidden></div><div id="term-reglages-zone">${term.essai ? panneauReglagesTerminal() : ""}</div>
      ${ongletsConnexion()}
      <div class="term-zones${ia.visible ? " avec-ia" : ""}" id="term-zones"${largeurIAGardee() ? ` style="--ia-largeur:${largeurIAGardee()}px"` : ""}><div class="term-hote" id="term-hote" role="tabpanel" aria-labelledby="term-onglet-terminal"></div><section class="sftp" id="sftp" role="tabpanel" aria-labelledby="term-onglet-sftp"></section><section class="term-ia-vue" id="term-ia-vue" role="tabpanel" aria-label="${h(t("What the AI types on this server"))}"></section><div class="term-separateur" role="separator" tabindex="0" aria-orientation="vertical" aria-controls="ia" aria-label="${h(t("Width of the assistant"))}" title="${h(t("Drag or use the arrow keys to resize; double-click to reset"))}" data-term-separateur></div>${panneauIA(distant)}</div>`}
  </div>`;
};
// note 19h03 §8: the line between the terminal and the assistant sets the assistant's width, kept on this device;
// the grid keeps both above their minimum (CSS); stacked (tablet, phone) the line is hidden
const IA_MIN = 300, TERM_MIN = 320, SEPARATEUR = 12;
function largeurIAGardee() { try { return +localStorage.getItem("athanor.terminal.iaLargeur") || 0; } catch (e) { return 0; } }
function largeurIA(l) { // l = null: back to the default width
  const z = $("#term-zones"); if (!z) return;
  const v = l == null ? 0 : Math.round(Math.min(Math.max(IA_MIN, z.clientWidth - TERM_MIN - SEPARATEUR), Math.max(IA_MIN, l)));
  if (v) z.style.setProperty("--ia-largeur", v + "px"); else z.style.removeProperty("--ia-largeur");
  try { if (v) localStorage.setItem("athanor.terminal.iaLargeur", v); else localStorage.removeItem("athanor.terminal.iaLargeur"); } catch (e) { /* this window only */ }
  ariaSeparateur();
}
function ariaSeparateur() {
  const s = $("[data-term-separateur]"), z = $("#term-zones"), p = $("#ia"); if (!s || !z || !p) return;
  s.setAttribute("aria-valuemin", IA_MIN); s.setAttribute("aria-valuemax", Math.max(IA_MIN, z.clientWidth - TERM_MIN - SEPARATEUR)); s.setAttribute("aria-valuenow", p.offsetWidth);
}
$("#page").addEventListener("pointerdown", (ev) => {
  const s = ev.target.closest && ev.target.closest("[data-term-separateur]"); if (!s || ev.button !== 0) return;
  ev.preventDefault(); s.setPointerCapture(ev.pointerId); s.classList.add("glisse");
  const droite = $("#term-zones").getBoundingClientRect().right, bouger = (e) => largeurIA(droite - e.clientX - SEPARATEUR / 2);
  const fin = () => { s.classList.remove("glisse"); s.removeEventListener("pointermove", bouger); s.removeEventListener("pointerup", fin); s.removeEventListener("pointercancel", fin); };
  s.addEventListener("pointermove", bouger); s.addEventListener("pointerup", fin); s.addEventListener("pointercancel", fin);
});
$("#page").addEventListener("dblclick", (ev) => { if (ev.target.closest && ev.target.closest("[data-term-separateur]")) largeurIA(null); });
$("#page").addEventListener("focusin", (ev) => { if (ev.target.matches && ev.target.matches("[data-term-separateur]")) ariaSeparateur(); });
$("#page").addEventListener("keydown", (ev) => { // the arrows move the line (left: a wider assistant), Shift for big steps
  if (!ev.target.matches || !ev.target.matches("[data-term-separateur]") || !["ArrowLeft", "ArrowRight"].includes(ev.key)) return;
  ev.preventDefault(); largeurIA($("#ia").offsetWidth + (ev.key === "ArrowLeft" ? 1 : -1) * (ev.shiftKey ? 80 : 20));
});
// the terminal fills the content area down to its bottom edge (a fixed calc() overflowed under the page's header)
function hauteurTerminal() {
  const p = $("#page"), zones = $("#term-zones"); if (!p || !zones) return;
  const v = window.visualViewport, clavier = v ? Math.max(0, innerHeight - v.height - v.offsetTop) : 0; // phone: the on-screen keyboard covers the bottom
  const bas = Math.min(p.getBoundingClientRect().bottom - parseFloat(getComputedStyle(p).paddingBottom), innerHeight - clavier);
  zones.classList.toggle("clavier", clavier > 0);
  zones.style.height = Math.max(clavier ? 160 : 220, Math.floor(bas - zones.getBoundingClientRect().top - 2)) + "px";
}
// the keyboard opens or closes: the zones shrink so that the assistant's input stays just above it
if (window.visualViewport) visualViewport.addEventListener("resize", () => {
  if (!$("#term-zones")) return;
  hauteurTerminal();
  const f = document.activeElement; if (f && f.closest("#term-zones")) requestAnimationFrame(() => f.scrollIntoView({ block: "nearest" }));
});
function etatTerminal(texte, classe) { const e = $("#term-etat"); if (e) { e.textContent = texte; e.className = "pastille " + classe; } }
// a message above the terminal: what happened, what to do, and Connect again
function messageTerminal(titre, solution, bouton = "Connect again") {
  term.msg = titre ? [titre, solution, bouton] : null;
  const m = $("#term-message"); if (!m) return;
  m.hidden = !titre;
  const hote = $("#term-hote"); if (hote) { hote.inert = !!titre; hauteurTerminal(); } // no keyboard into a terminal that is not connected
  if (titre) m.innerHTML = `<p class="m0"><b>${h(titre)}</b></p>${solution ? `<p class="muet m0">${h(solution)}</p>` : ""}<div class="ligne m0"><button type="button" class="btn btn-primaire" data-term-reconnecter>${t(bouton)}</button><a class="btn" href="#serveur/${encodeURIComponent(term.id)}">${t("Back to the server")}</a></div>`;
  $(".term-barre")?.querySelectorAll("[data-term-copier], [data-term-coller], [data-term-deconnecter]").forEach((b) => (b.disabled = !!titre));
}
function erreurTerminal(cle, texte) {
  etatTerminal(t("Not connected"), "attend");
  messageTerminal(texte || t(cle), SOLUTIONS_TERMINAL[cle] ? t(SOLUTIONS_TERMINAL[cle]) : "");
}
async function monterTerminal() {
  const hote = $("#term-hote"); if (!hote) return;
  try { await chargerXterm(); } catch (e) { return erreurTerminal("", e.message); }
  if (!$("#term-hote") || etat.page !== "terminal") return;
  if (!term.x) {
    term.el = document.createElement("div"); term.el.className = "term-ecran";
    hote.append(term.el);
    const r = reglagesActifs();
    term.x = new window.Terminal({ cursorBlink: true, scrollback: 5000, fontSize: r.taille, cursorStyle: r.curseur, lineHeight: r.interligne, theme: paletteTerminal(r),
      fontFamily: 'ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", Menlo, monospace' });
    term.fit = new window.FitAddon.FitAddon(); term.x.loadAddon(term.fit); term.x.open(term.el);
    term.x.textarea?.setAttribute("aria-label", t("Terminal input")); // xterm names it in English only
    term.x.onData(taperTerminal);
    term.x.onResize(({ cols, rows }) => { if (term.session) agirTerminal({ cols, lignes: rows }); });
    term.x.attachCustomKeyEventHandler((e) => {
      if (e.type !== "keydown") return true;
      const k = e.key.toLowerCase(), ctrl = e.ctrlKey || e.metaKey;
      if (ctrl && e.shiftKey && k === "c" || (e.ctrlKey && !e.shiftKey || e.metaKey) && k === "c" && term.x.hasSelection()) { e.preventDefault(); copierTerminal(); return false; }
      if (ctrl && k === "v") return false; // the browser's paste event: xterm pastes it (bracketed paste kept)
      return true;
    });
    term.obs = new ResizeObserver(() => requestAnimationFrame(() => { hauteurTerminal(); ariaSeparateur(); if (term.el.isConnected && term.el.offsetWidth) term.fit.fit(); rendreLignes("local"); rendreLignes("serveur"); }));
  } else hote.append(term.el);
  term.obs.disconnect(); term.obs.observe($("#page")); term.obs.observe(hote); majIA(); hauteurTerminal(); rendreSftp(); suivreIA(); rendreVueIA();
  appliquerReglagesTerminal();
  if (term.msg) return messageTerminal(...term.msg);
  if (term.serveur !== term.id) { // another server: its own screen and session
    if (term.session) agirTerminal({ fermer: true });
    term.x.reset(); term.session = sessionStorage.getItem("athanor.terminal." + term.id) || ""; term.serveur = term.id;
  }
  if (!term.lecteur) connecterTerminal();
  else { etatTerminal(t("Connected"), "travaille"); focusTerminal(); }
}
// the terminal takes the keyboard, unless the owner is typing in a field (a tab being renamed, the assistant)
const focusTerminal = () => { const a = document.activeElement; if (term.x && !(a && a.matches && a.matches("input, textarea, select"))) term.x.focus(); };
async function connecterTerminal() {
  messageTerminal(null); etatTerminal(t("Connecting…"), "attend");
  const id = term.id, neuve = !term.session;
  if (!term.session) {
    try {
      const r = await api("serveurs/" + encodeURIComponent(id) + "/terminal", "POST", { cols: term.x.cols, lignes: term.x.rows });
      term.session = r.session; sessionStorage.setItem(cleSession(), r.session);
    } catch (e) { return id === term.id && erreurTerminal((e.data || {}).erreur_key || "", e.message); }
  }
  lireTerminal(id, term.session, neuve);
}
// the output, read as a byte stream until the terminal ends (or the page leaves: aborted)
async function lireTerminal(id, session, neuve) {
  const ctl = new AbortController(), x = term.x, cleS = cleSession(); term.lecteur = ctl;
  try {
    const r = await fetch(`api/serveurs/${encodeURIComponent(id)}/terminal/${encodeURIComponent(session)}`, { headers: { "X-Athanor": CSRF }, signal: ctl.signal });
    if (!r.ok) {
      const d = await r.json().catch(() => ({}));
      term.lecteur = null;
      if (d.reconnexion) return suivreReconnexion(id, session, d);
      if (r.status === 410) { // closed meanwhile (a reload after it ended): a new one, once; never for one just
        // opened (C1-19: a shell that exits at once, nologin, would loop and could trip fail2ban)
        sessionStorage.removeItem(cleS); term.session = "";
        return !neuve && (d.fin === "abandoned" || d.fin === "ended") ? connecterTerminal() : finTerminal(d.fin, d.tentatives);
      }
      return erreurTerminal(d.erreur_key || "", d.erreur_key ? t(d.erreur_key) : t("Error {0}", [r.status]));
    }
    term.x.reset(); // the Go side replays the screen so far
    etatTerminal(t("Connected"), "travaille"); term.x.options.disableStdin = !!ia.verrou; focusTerminal();
    agirTerminal({ cols: term.x.cols, lignes: term.x.rows }); // the size it had when the page was away
    chargerPanneau("serveur", sf.serveur.serveur === id && sf.serveur.chemin || "", "actualiser");
    const lu = r.body.getReader();
    for (;;) { const { value, done } = await lu.read(); if (done) break; x.write(value); }
  } catch (e) { if (ctl.signal.aborted) return; }
  if (term.lecteur !== ctl) { for (const o of ong.liste) if (o.etat && o.etat.lecteur === ctl) o.etat.lecteur = null; return; }
  term.lecteur = null;
  // the stream ended: the terminal closed; the Go side says why
  const f = await fetch(`api/serveurs/${encodeURIComponent(id)}/terminal/${encodeURIComponent(session)}`, { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: "{}" })
    .then((r) => r.json()).catch(() => ({}));
  if (term.session !== session) return;
  if (f.reconnexion) return suivreReconnexion(id, session, f);
  if (f.ok) return setTimeout(() => term.session === session && !term.lecteur && etat.page === "terminal" && lireTerminal(id, session, false), 500); // still alive (reconnected meanwhile)
  finTerminal(f.fin || "ended", f.tentatives);
}
// the connection to the server was lost (serveurs_terminal.go reconnecter): the attempt shown, no input, then the
// screen read again on the new shell, or the reason it gave up (with Try again)
async function suivreReconnexion(id, session, f) {
  if (term.reco === session) return;
  term.reco = session;
  if (term.x) term.x.options.disableStdin = true;
  while (term.session === session && etat.page === "terminal" && f && f.reconnexion) {
    etatTerminal(t("Reconnecting… (attempt {0}/{1})", [f.reconnexion, f.tentatives]), "attend");
    await new Promise((ok) => setTimeout(ok, 1000));
    if (term.session !== session || etat.page !== "terminal") break;
    f = await agirTerminal({});
  }
  term.reco = "";
  if (term.session !== session || etat.page !== "terminal") return;
  if (f && f.ok) { toast(t("Reconnected: a new shell started on the server."), "ok"); return lireTerminal(id, session, false); }
  finTerminal((f && f.fin) || "ended", f && f.tentatives);
}
function finTerminal(raison, tentatives) {
  sessionStorage.removeItem(cleSession()); term.session = "";
  if (term.x) term.x.options.disableStdin = true;
  etatTerminal(t("Disconnected"), "attend"); chargerPanneau("serveur");
  messageTerminal(t("Disconnected"), t(FINS_TERMINAL[raison] || FINS_TERMINAL.ended, [String(tentatives || 10)]), raison === "reconnect_failed" || raison === "unstable" ? "Try again" : "Connect again");
}
async function agirTerminal(corps) {
  if (!term.session) return null;
  const r = await fetch(`api/serveurs/${encodeURIComponent(term.serveur)}/terminal/${encodeURIComponent(term.session)}`, { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: JSON.stringify(corps) }).catch(() => null);
  return r && r.json().catch(() => ({}));
}
// keystrokes in order, gathered while one request is on its way (a paste: in pieces under the Go side's limit)
async function taperTerminal(d) {
  term.attente += d;
  if (term.enVol) return;
  term.enVol = true;
  while (term.attente && term.session) {
    let n = Math.min(term.attente.length, 16000);
    if (n < term.attente.length && /[\ud800-\udbff]/.test(term.attente[n - 1])) n--; // never half a character
    const morceau = term.attente.slice(0, n); term.attente = term.attente.slice(n);
    await agirTerminal({ entree: morceau });
  }
  term.attente = ""; term.enVol = false;
}
function copierTerminal() {
  const s = term.x && term.x.getSelection();
  if (!s) return toast(t("Select text in the terminal first."));
  navigator.clipboard.writeText(s).then(() => toast(t("Copied."), "ok"), () => toast(t("The browser refused to copy."), "erreur"));
}
// leaving the page: the stream stops; the Go side ends the terminal a minute later unless the page comes back
function quitterTerminal() { clearTimeout(ia.minuteur); clearTimeout(ong.minuteur); for (const o of ong.liste) if (o.etat && o.etat.lecteur) { o.etat.lecteur.abort(); o.etat.lecteur = null; } if (term.lecteur) { term.lecteur.abort(); term.lecteur = null; } if (term.obs) term.obs.disconnect(); term.msg = null; term.essai = null; }
// --- SFTP tab (note 12h34): this computer's files on the left (serveurs_sftp_local.go), the server's on the right
// through the terminal's own SSH connection (serveurs_sftp.go). Each panel: a path bar (crumbs, or a field on a click
// or Ctrl+L), back / forward / parent, a filter, sortable columns, folders first, hidden files faded or hidden, and a
// virtual list (only the rows on screen are in the page: 10,000 entries stay smooth). Names go in with textContent.
const MAC = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent); // Cmd instead of Ctrl in the terminal's help
const LIGNE_SFTP = 44, RACINES_SFTP = ":racines"; // px per row (a 44 px target); the list of this computer's disks
const panneauSftp = () => ({ chemin: null, entrees: [], vues: [], tronque: false, charge: false, erreur: "", code: 0, erreurChemin: "", saisie: false,
  avant: [], apres: [], filtre: "", tri: "nom", sens: 1, actif: -1, ancre: -1, choisi: new Set(), racines: [], sep: "/", parent: "", serveur: "", jeton: 0 });
const sf = { onglet: "terminal", vue: "serveur", caches: localStorage.getItem("athanor.sftp.caches") !== "0", dernier: "serveur", local: panneauSftp(), serveur: panneauSftp(),
  transferts: [], envois: [], etats: {}, minuteur: 0, question: "", ecartes: new Set(), glisse: "" }; // envois: files dropped from the system's explorer, sent by the page itself
const urlSftp = (suite = "") => `api/serveurs/${encodeURIComponent(term.serveur)}/sftp/${encodeURIComponent(term.session)}${suite}`;
const joindreSftp = (dossier, nom) => (dossier === "/" ? "" : dossier) + "/" + nom;
const erreurSftp = (r, d) => d.erreur_key ? t(d.erreur_key) : d.erreur || t("Error {0}", [r ? r.status : 0]);
function cheminDe(cote, nom) {
  const p = sf[cote];
  if (cote === "serveur") return joindreSftp(p.chemin, nom);
  return p.chemin === RACINES_SFTP ? nom : p.chemin.endsWith(p.sep) ? p.chemin + nom : p.chemin + p.sep + nom;
}
// the crumbs of a panel's path: [label, where it goes]
function miettesSftp(cote) {
  const p = sf[cote], l = [];
  if (cote === "local" && p.racines.length > 1) l.push([t("This computer"), RACINES_SFTP]);
  if (!p.chemin || p.chemin === RACINES_SFTP) return l;
  const win = p.sep === "\\", racine = win ? p.chemin.slice(0, 3) : "/";
  l.push([racine, racine]);
  const parts = p.chemin.slice(racine.length).split(p.sep).filter(Boolean);
  parts.forEach((x, i) => l.push([x, racine + parts.slice(0, i + 1).join(p.sep)]));
  return l;
}
function typeSftp(x) {
  if (x.lien) return t("Link");
  if (x.dossier) return t("Folder");
  const i = x.nom.lastIndexOf(".");
  return i > 0 && i < x.nom.length - 1 ? t("{0} file", [x.nom.slice(i + 1).toUpperCase()]) : t("File");
}
function tailleSftp(n) {
  const u = n >= 1e9 ? ["gigabyte", 1e9] : n >= 1e6 ? ["megabyte", 1e6] : n >= 1e3 ? ["kilobyte", 1e3] : ["byte", 1];
  return new Intl.NumberFormat(document.documentElement.lang || "en", { style: "unit", unit: u[0], unitDisplay: u[1] > 1 ? "short" : "long" /* "220 bytes", never the short "220 byte" */, maximumFractionDigits: u[1] > 1 ? 1 : 0 }).format(n / u[1]);
}
function vuesSftp(p) {
  const f = p.filtre.trim().toLowerCase(), c = new Intl.Collator(document.documentElement.lang || "en", { numeric: true, sensitivity: "base" });
  const cmp = { nom: () => 0, date: (a, b) => a.modifie - b.modifie, taille: (a, b) => a.taille - b.taille, type: (a, b) => c.compare(typeSftp(a), typeSftp(b)) }[p.tri];
  p.vues = p.entrees.filter((x) => (sf.caches || !x.nom.startsWith(".")) && (!f || x.nom.toLowerCase().includes(f)))
    .sort((a, b) => (b.dossier - a.dossier) || p.sens * (cmp(a, b) || c.compare(a.nom, b.nom)));
  if (p.actif >= p.vues.length) p.actif = -1;
}
async function chargerPanneau(cote, cible, mode = "nouveau") {
  const p = sf[cote];
  if (cote === "serveur") {
    if (p.serveur !== term.serveur) Object.assign(p, panneauSftp(), { serveur: term.serveur, tri: p.tri, sens: p.sens });
    if (!term.session) { p.chemin = null; p.charge = false; return rendrePanneau(cote); }
  }
  const jeton = ++p.jeton; p.charge = true; rendreListe(cote);
  let d, code = 0;
  try {
    if (cible === RACINES_SFTP) d = { chemin: RACINES_SFTP, parent: "", entrees: p.racines.map((nom) => ({ nom, dossier: true, taille: 0, modifie: 0, mode: "" })) };
    else {
      const r = await fetch(cote === "local" ? "api/serveurs/local/sftp?chemin=" + encodeURIComponent(cible || "") : urlSftp("?chemin=" + encodeURIComponent(cible || "")), { headers: { "X-Athanor": CSRF } });
      d = await r.json().catch(() => ({}));
      const refus = d.erreur_key === "The server refused: permission denied"; // not the paired-device refusal (also a 403)
      code = refus ? 403 : r.status === 403 ? 400 : r.status;
      if (!r.ok) throw new Error(code === 404 ? t("This folder does not exist: check the path.") : refus ? t("Permission denied: this account cannot read this folder.") : erreurSftp(r, d));
    }
  } catch (e) {
    if (jeton !== p.jeton) return;
    p.charge = false;
    if (p.saisie) { p.erreurChemin = e.message; return rendrePanneau(cote, "saisie"); }
    if (cible && p.chemin !== null && cible !== p.chemin) { if (mode === "nouveau") { p.avant.push(p.chemin); p.apres = []; } p.chemin = cible; p.entrees = []; p.choisi.clear(); p.actif = -1; }
    p.erreur = e.message; p.code = code || 502;
    return rendrePanneau(cote);
  }
  if (jeton !== p.jeton) return;
  const neuf = d.chemin !== p.chemin;
  if (neuf && mode === "nouveau" && p.chemin !== null) { p.avant.push(p.chemin); p.apres = []; }
  if (d.racines) p.racines = d.racines;
  if (d.separateur) p.sep = d.separateur;
  const parent = cote === "serveur" ? (d.chemin === "/" ? "" : d.chemin.replace(/\/[^/]*$/, "") || "/") : d.parent || (d.chemin !== RACINES_SFTP && p.racines.length > 1 ? RACINES_SFTP : "");
  Object.assign(p, { chemin: d.chemin, parent, entrees: d.entrees || [], tronque: !!d.tronque, charge: false, erreur: "", code: 0, erreurChemin: "", saisie: false });
  if (neuf) { p.choisi.clear(); p.actif = -1; p.filtre = ""; }
  rendrePanneau(cote);
}
const grilleSftp = (cote) => $(`.sftp-panneau[data-cote="${cote}"] .sftp-grille`);
// the panel's frame: title, buttons, path bar, filter, then its list
function rendrePanneau(cote, focus) {
  const el = $(`.sftp-panneau[data-cote="${cote}"]`); if (!el) return;
  const p = sf[cote], pret = p.chemin !== null, bouton = (attr, icone, nom, off) => `<button type="button" class="btn btn-petit sftp-icone" ${attr} aria-label="${h(nom)}" title="${h(nom)}"${off ? " disabled" : ""}>${ic(icone)}</button>`;
  const fil = miettesSftp(cote).map(([nom, vers], i, l) => `<button type="button" class="sftp-miette" data-sftp-aller="${h(vers)}"${i === l.length - 1 ? ' aria-current="location"' : ""}>${h(nom)}</button>`).join(`<span class="sftp-sep" aria-hidden="true">${ic("droite")}</span>`);
  const f = document.activeElement, a = el.contains(f) && [...f.attributes].find((x) => /^data-sftp-(precedent|suivant|parent|actualiser|caches)$/.test(x.name));
  const garde = !el.contains(f) || f.matches(".sftp-chemin-champ, .sftp-filtre") ? "" : a ? `[${a.name}]` : ".sftp-grille"; // the focus stays in the panel
  el.innerHTML = `<div class="sftp-tete">
      <h3 class="sftp-titre" id="sftp-titre-${cote}">${cote === "local" ? t("Local") : h(term.nom || t("Server"))}</h3>
      <div class="sftp-outils">${bouton("data-sftp-precedent", "gauche", t("Back"), !p.avant.length)}${bouton("data-sftp-suivant", "droite", t("Forward"), !p.apres.length)}${bouton("data-sftp-parent", "haut", t("Parent folder"), !p.parent)}
        <div class="sftp-chemin${p.saisie ? " saisie" : ""}" title="${h(t("Click or press Ctrl+L to type a path"))}">${p.saisie
          ? `<input class="sftp-chemin-champ" value="${h(p.chemin === RACINES_SFTP ? "" : p.chemin || "")}" aria-label="${h(t("Path"))}" spellcheck="false" autocomplete="off"${p.erreurChemin ? ` aria-invalid="true" aria-describedby="sftp-erreur-${cote}"` : ""}>`
          : `<nav class="sftp-miettes" aria-label="${h(t("Path"))}">${fil}</nav>`}</div>
        ${bouton("data-sftp-actualiser", "actualiser", t("Refresh"), !pret && cote === "serveur" && !term.session)}</div>
      ${p.erreurChemin ? `<p class="erreur petit m0" id="sftp-erreur-${cote}" role="alert">${h(p.erreurChemin)}</p>` : ""}
      <div class="sftp-outils"><input type="search" class="sftp-filtre" value="${h(p.filtre)}" placeholder="${h(t("Filter"))}" aria-label="${h(t("Filter this folder"))}"${pret ? "" : " disabled"}>
        <button type="button" class="btn btn-petit sftp-caches" data-sftp-caches aria-pressed="${sf.caches}">${t("Hidden files")}</button>
        <button type="button" class="btn btn-petit sftp-actions" data-sftp-menu aria-haspopup="menu" aria-expanded="false"${pret ? "" : " disabled"}>${t("Actions")}${ic("bas")}</button>
        <button type="button" class="btn btn-petit btn-primaire sftp-envoi" data-sftp-envoi title="${h(cote === "local" ? t("Send to the server") : t("Download to this computer"))}"${pret ? "" : " disabled"}>${cote === "local" ? t("Send") : t("Download")}</button></div></div>
    <div class="sftp-liste"><div class="sftp-grille" role="grid" aria-multiselectable="true" tabindex="0" aria-labelledby="sftp-titre-${cote}"><div role="rowgroup" class="sftp-entete"></div><div role="rowgroup" class="sftp-espace"></div></div>
      <div class="sftp-message" hidden></div></div>
    <p class="muet petit m0 sftp-pied" aria-live="polite"></p>`;
  rendreListe(cote);
  if (focus === "saisie") { const c = el.querySelector(".sftp-chemin-champ"); c.focus(); c.select(); }
  else if (garde) { const n = el.querySelector(garde); (n && !n.disabled ? n : el.querySelector(".sftp-grille")).focus(); }
}
// the list: sort header, the rows on screen, the state (loading, empty, refused), the count
function rendreListe(cote) {
  const el = $(`.sftp-panneau[data-cote="${cote}"]`), g = el?.querySelector(".sftp-grille"); if (!g) return;
  const p = sf[cote]; vuesSftp(p);
  const col = (c, nom) => `<div role="columnheader" class="sftp-col-${c}" aria-sort="${p.tri === c ? (p.sens > 0 ? "ascending" : "descending") : "none"}"><button type="button" data-sftp-tri="${c}">${nom}${p.tri === c ? ic(p.sens > 0 ? "haut" : "bas") : ""}</button></div>`;
  g.querySelector(".sftp-entete").innerHTML = `<div role="row" aria-rowindex="1" class="sftp-ligne">${col("nom", t("Name"))}${col("date", t("Date modified"))}${col("taille", t("Size"))}${col("type", t("Type"))}</div>`;
  g.setAttribute("aria-rowcount", p.vues.length + 1); g.setAttribute("aria-busy", p.charge);
  const esp = g.querySelector(".sftp-espace"); esp.style.height = p.vues.length * LIGNE_SFTP + "px"; esp.dataset.de = "";
  const m = el.querySelector(".sftp-message"), etat = p.charge && !p.entrees.length ? [t("Loading…"), ""]
    : p.chemin === null && !p.erreur ? [cote === "serveur" ? t("Connect the terminal to see the server's files.") : t("Loading…"), ""]
    : p.erreur ? [p.code === 403 ? t("Permission denied") : t("This folder cannot be shown"), p.erreur]
    : p.vues.length ? null : !p.entrees.length ? [t("This folder is empty"), cote === "serveur" ? t("New folders and files you send will appear here.") : ""]
    : p.filtre.trim() ? [t("Nothing matches “{0}”", [p.filtre.trim()]), t("Clear the filter to see the whole folder.")] : [t("Only hidden files here"), t("Press Hidden files to show them.")];
  m.hidden = !etat; m.classList.toggle("erreur-etat", !!p.erreur); m.setAttribute("role", p.erreur ? "alert" : "status");
  if (etat) m.innerHTML = `<p class="m0"><b>${h(etat[0])}</b></p>${etat[1] ? `<p class="muet petit m0">${h(etat[1])}</p>` : ""}`;
  piedSftp(cote); rendreLignes(cote);
}
function piedSftp(cote) {
  const p = sf[cote], el = $(`.sftp-panneau[data-cote="${cote}"] .sftp-pied`); if (!el) return;
  el.textContent = p.chemin === null || p.erreur ? "" : [t("Items: {0}", [p.vues.length]), p.choisi.size ? t("Selected: {0}", [p.choisi.size]) : "", p.tronque ? t("Only the first entries of this very large folder are shown.") : ""].filter(Boolean).join(" · ");
}
const dateSftp = (s) => new Intl.DateTimeFormat(document.documentElement.lang || "en", { dateStyle: "medium", timeStyle: "short" }).format(s * 1000);
function ligneSftp(cote, x, i) {
  const p = sf[cote], r = document.createElement("div"), cel = (c, txt) => { const d = document.createElement("div"); d.className = "sftp-col-" + c; d.setAttribute("role", "gridcell"); if (txt != null) d.textContent = txt; r.append(d); return d; };
  r.className = "sftp-ligne sftp-entree" + (x.nom.startsWith(".") ? " cache" : "") + (p.choisi.has(x.nom) ? " choisi" : "") + (i === p.actif ? " actif" : "");
  r.id = `sftp-${cote}-${i}`; r.dataset.i = i; r.style.top = i * LIGNE_SFTP + "px";
  r.setAttribute("role", "row"); r.setAttribute("aria-rowindex", i + 2); r.setAttribute("aria-selected", p.choisi.has(x.nom));
  const n = cel("nom"), prise = document.createElement("span"), ico = document.createElement("span"), txt = document.createElement("span"), nom = document.createElement("span");
  prise.className = "sftp-prise"; prise.draggable = true; // dragged by its name; the other cells start a selection zone
  ico.className = "ic ic-" + (x.lien ? "lien" : x.dossier ? "dossier" : "fichier"); ico.setAttribute("aria-hidden", "true");
  txt.className = "sftp-texte"; nom.className = "sftp-nom"; nom.textContent = nom.title = x.nom; txt.append(nom);
  const sous = [cote === "serveur" ? x.mode : "", x.lien ? "→ " + (x.cible || t("Link")) : ""].filter(Boolean).join("  ");
  if (sous) { const s = document.createElement("span"); s.className = "sftp-sous"; s.textContent = sous; txt.append(s); }
  prise.append(ico, txt); n.append(prise);
  cel("date", x.modifie ? dateSftp(x.modifie) : ""); cel("taille", x.dossier ? "" : tailleSftp(x.taille)); cel("type", typeSftp(x));
  return r;
}
// only the rows on screen (and a few around): the list's height comes from .sftp-espace
function rendreLignes(cote, force) {
  const g = grilleSftp(cote), esp = g?.querySelector(".sftp-espace"); if (!esp) return;
  const p = sf[cote], haut = g.querySelector(".sftp-entete").offsetHeight;
  const de = Math.max(0, Math.floor((g.scrollTop - haut) / LIGNE_SFTP) - 8), a = Math.min(p.vues.length, Math.ceil((g.scrollTop + g.clientHeight) / LIGNE_SFTP) + 8);
  if (!force && esp.dataset.de === de + "-" + a) return;
  esp.dataset.de = de + "-" + a;
  const f = document.createDocumentFragment();
  for (let i = de; i < a; i++) f.append(ligneSftp(cote, p.vues[i], i));
  esp.replaceChildren(f);
  if (p.actif >= 0 && $(`#sftp-${cote}-${p.actif}`)) g.setAttribute("aria-activedescendant", `sftp-${cote}-${p.actif}`); else g.removeAttribute("aria-activedescendant");
}
// a row becomes the active one, scrolled into view: the selection (etendre: from the anchor to it, as Shift does)
function activerSftp(cote, i, etendre) {
  const p = sf[cote], g = grilleSftp(cote); if (!g || !p.vues.length) return;
  i = Math.max(0, Math.min(p.vues.length - 1, i)); p.actif = i;
  if (etendre && p.ancre >= 0) p.choisi = new Set(p.vues.slice(Math.min(p.ancre, i), Math.max(p.ancre, i) + 1).map((x) => x.nom));
  else { p.choisi = new Set([p.vues[i].nom]); p.ancre = i; }
  const haut = g.querySelector(".sftp-entete").offsetHeight, y = haut + i * LIGNE_SFTP;
  if (y < g.scrollTop + haut) g.scrollTop = y - haut; else if (y + LIGNE_SFTP > g.scrollTop + g.clientHeight) g.scrollTop = y + LIGNE_SFTP - g.clientHeight;
  rendreLignes(cote); // the rows stay the same nodes (a double click needs both clicks on one): only their state changes
  majChoixSftp(cote);
}
function majChoixSftp(cote) {
  const p = sf[cote], g = grilleSftp(cote); if (!g) return;
  g.querySelectorAll(".sftp-entree").forEach((r) => { const x = p.vues[+r.dataset.i], oui = p.choisi.has(x.nom); r.classList.toggle("choisi", oui); r.classList.toggle("actif", +r.dataset.i === p.actif); r.setAttribute("aria-selected", oui); });
  if (p.actif >= 0 && $(`#sftp-${cote}-${p.actif}`)) g.setAttribute("aria-activedescendant", `sftp-${cote}-${p.actif}`);
  piedSftp(cote);
}
// a click on a row: alone, Ctrl (Cmd) adds or removes it, Shift takes the rows from the anchor
function cliquerSftp(cote, i, ev) {
  const p = sf[cote], x = p.vues[i]; if (!x) return;
  if (ev.shiftKey) return activerSftp(cote, i, true);
  if (!(ev.ctrlKey || ev.metaKey)) return activerSftp(cote, i);
  if (p.choisi.has(x.nom)) p.choisi.delete(x.nom); else p.choisi.add(x.nom);
  p.actif = p.ancre = i; majChoixSftp(cote);
}
const choisisSftp = (cote) => sf[cote].vues.filter((x) => sf[cote].choisi.has(x.nom));
const LOCAL_FERME = () => t("Athanor never opens nor runs this computer's files: send it to the server to view it there.");
function ouvrirSftp(cote, i) { const x = sf[cote].vues[i]; if (x) ouvrirEntreeSftp(cote, x); }
function ouvrirEntreeSftp(cote, x) {
  if (x.dossier) return chargerPanneau(cote, cheminDe(cote, x.nom));
  if (cote === "local") return toast(LOCAL_FERME());
  editerSftp(x);
}
function historiqueSftp(cote, sens) {
  const p = sf[cote], de = sens < 0 ? p.avant : p.apres, vers = sens < 0 ? p.apres : p.avant;
  if (!de.length) return;
  vers.push(p.chemin); chargerPanneau(cote, de.pop(), "historique");
}
function saisieSftp(cote, oui) {
  const p = sf[cote]; if (oui && p.chemin === null) return;
  p.saisie = oui; p.erreurChemin = ""; rendrePanneau(cote, oui ? "saisie" : "");
  if (!oui) grilleSftp(cote)?.focus();
}
// the SFTP tab: both panels, the Local one read the first time the tab shows
function rendreSftp() {
  const el = $("#sftp"); if (!el) return;
  if (!el.childElementCount) el.innerHTML = `<div class="sftp-haut">${tutoSftp()}<div class="sftp-vues" role="group" aria-label="${h(t("Panel shown"))}">${["local", "serveur"].map((c) => `<button type="button" class="btn btn-petit" data-sftp-vue="${c}"></button>`).join("")}</div></div>
    <div class="sftp-panneau" data-cote="local" role="region" aria-labelledby="sftp-titre-local"></div><div class="sftp-panneau" data-cote="serveur" role="region" aria-labelledby="sftp-titre-serveur"></div>
    <section class="sftp-transferts" id="sftp-transferts" aria-labelledby="sftp-transferts-titre" hidden></section><p class="cache-visuel" id="sftp-annonce" aria-live="polite"></p>`;
  rendrePanneau("local"); rendrePanneau("serveur"); rendreTransferts(); vueSftp(sf.vue);
  if (sf.onglet === "sftp") lireTransferts();
  if (sf.onglet === "sftp" && sf.local.chemin === null && !sf.local.charge && !sf.local.erreur) chargerPanneau("local", "");
}
const TELEPHONE_SFTP = () => matchMedia("(max-width: 700px)").matches; // the CSS breakpoint of the terminal page
// a phone shows one panel at a time: the selector Local / the server above them (hidden on a larger screen)
function vueSftp(cote) {
  sf.vue = cote; const el = $("#sftp"); if (!el) return;
  el.dataset.vue = cote;
  el.querySelectorAll("[data-sftp-vue]").forEach((b) => { b.textContent = b.dataset.sftpVue === "local" ? t("Local") : term.nom || t("Server"); b.setAttribute("aria-pressed", b.dataset.sftpVue === cote); });
  rendreLignes(cote, true);
}
// the first visit of the tab: three lines, until "Got it" (per browser)
function tutoSftp() {
  if (localStorage.getItem("athanor.sftp.tuto")) return "";
  const nom = h(term.nom || t("Server")), l = TELEPHONE_SFTP()
    ? [t("Local and {0}, at the top, switch between this computer's files and the server's.", [nom]), t("Select files, then Send or Download: they go to the folder open on the other side."), t("Actions holds the rest: rename, delete, permissions, new folder.")]
    : [t("Left, this computer's files; right, those of {0}.", [nom]), t("Drag files from one side to the other to send or download them, or use Actions (a right click too)."), t("Double-click a folder to open it, a text file to edit it. Ctrl+L types a path.")];
  return `<aside class="sftp-tuto" aria-labelledby="sftp-tuto-titre"><div><h3 class="m0" id="sftp-tuto-titre">${t("Your files and the server's, side by side")}</h3>
    <ul class="m0">${l.map((x) => `<li>${x}</li>`).join("")}</ul></div><button type="button" class="btn btn-petit" data-sftp-tuto>${t("Got it")}</button></aside>`;
}
function majIA() {
  $("#term-zones")?.classList.toggle("avec-ia", ia.visible); $("[data-term-ia]")?.setAttribute("aria-pressed", ia.visible); hauteurTerminal(); // opening it can fold the header (701-900 px)
}
function ongletTerminal(o) {
  sf.onglet = o; const pg = $(".terminal-page"); if (pg) pg.dataset.onglet = o;
  document.querySelectorAll(".term-onglets [data-term-onglet]").forEach((b) => { b.classList.toggle("actif", b.dataset.termOnglet === o); b.setAttribute("aria-selected", b.dataset.termOnglet === o); b.tabIndex = b.dataset.termOnglet === o ? 0 : -1; });
  if (o === "terminal" && term.x) requestAnimationFrame(() => { term.fit.fit(); focusTerminal(); }); // a field just opened (a tab being renamed) keeps the keyboard
  if (o === "sftp") rendreSftp();
}
function basculerCachesSftp() {
  sf.caches = !sf.caches; localStorage.setItem("athanor.sftp.caches", sf.caches ? "1" : "0");
  document.querySelectorAll("[data-sftp-caches]").forEach((x) => x.setAttribute("aria-pressed", sf.caches));
  rendreListe("local"); rendreListe("serveur");
}
$("#page").addEventListener("click", (ev) => {
  if (etat.page !== "terminal") return;
  const b = ev.target.closest("[data-term-onglet], [data-term-ia], [data-sftp-precedent], [data-sftp-suivant], [data-sftp-parent], [data-sftp-aller], [data-sftp-actualiser], [data-sftp-caches], [data-sftp-tri], [data-sftp-menu], [data-sftp-tr], [data-sftp-vue], [data-sftp-tuto], [data-sftp-envoi], .sftp-chemin, .sftp-entree");
  if (!b) return;
  if (b.dataset.sftpTr) return agirTransfert(b.dataset.sftpTr, b.dataset.action);
  const d = b.dataset, cote = b.closest("[data-cote]")?.dataset.cote, p = sf[cote];
  if (d.termOnglet) return ongletTerminal(d.termOnglet);
  if (d.termIa !== undefined) {
    ia.visible = !ia.visible; localStorage.setItem("athanor.terminal.ia", ia.visible ? "1" : "0"); majIA();
    if (ia.visible) { rendreIA(); $("#ia-texte")?.focus(); }
    return;
  }
  if (d.sftpCaches !== undefined) return basculerCachesSftp();
  if (d.sftpVue) return vueSftp(d.sftpVue);
  if (d.sftpTuto !== undefined) { localStorage.setItem("athanor.sftp.tuto", "1"); b.closest(".sftp-tuto").remove(); return grilleSftp(sf.vue)?.focus(); }
  if (!p) return;
  sf.dernier = cote;
  if (d.sftpPrecedent !== undefined) return historiqueSftp(cote, -1);
  if (d.sftpSuivant !== undefined) return historiqueSftp(cote, 1);
  if (d.sftpParent !== undefined) return p.parent && chargerPanneau(cote, p.parent);
  if (d.sftpActualiser !== undefined) return chargerPanneau(cote, p.chemin === null ? "" : p.chemin, "actualiser");
  if (d.sftpAller) return chargerPanneau(cote, d.sftpAller);
  if (d.sftpTri) {
    if (p.tri === d.sftpTri) p.sens = -p.sens; else { p.tri = d.sftpTri; p.sens = 1; }
    p.actif = -1; rendreListe(cote); return $(`.sftp-panneau[data-cote="${cote}"] [data-sftp-tri="${d.sftpTri}"]`)?.focus();
  }
  if (b.classList.contains("sftp-chemin")) return p.saisie || saisieSftp(cote, true);
  if (d.sftpEnvoi !== undefined) { const a = actionsSftp(cote).find((x) => x[0] === "copier"); return a[2] ? toast(a[2]) : actionSftp(cote, "copier"); }
  if (d.sftpMenu !== undefined) return $("#sftp-menu")?.dataset.cote === cote ? fermerMenuSftp(true) : menuSftp(cote);
  if (d.i !== undefined && !sf.zoneFaite) { cliquerSftp(cote, +d.i, ev); grilleSftp(cote).focus(); }
  sf.zoneFaite = false;
});
$("#page").addEventListener("dblclick", (ev) => {
  const r = etat.page === "terminal" && ev.target.closest(".sftp-entree"), cote = r && r.closest("[data-cote]").dataset.cote;
  if (cote) ouvrirSftp(cote, +r.dataset.i);
});
$("#page").addEventListener("keydown", (ev) => {
  if (etat.page !== "terminal") return;
  const tab = ev.target.closest("[data-term-onglet]");
  if (tab && (ev.key === "ArrowRight" || ev.key === "ArrowLeft")) { // tabs: arrows move between them
    const l = [...document.querySelectorAll(".term-onglets [data-term-onglet]")].filter((x) => x.offsetWidth), i = l.indexOf(tab) + (ev.key === "ArrowRight" ? 1 : -1);
    const s = l[(i + l.length) % l.length]; ongletTerminal(s.dataset.termOnglet); s.focus(); return ev.preventDefault();
  }
  const pan = ev.target.closest(".sftp-panneau"); if (!pan) return;
  const cote = pan.dataset.cote, p = sf[cote], k = ev.key;
  if ((ev.ctrlKey || ev.metaKey) && k.toLowerCase() === "l") { ev.preventDefault(); return saisieSftp(cote, true); }
  if (ev.target.matches(".sftp-chemin-champ")) {
    if (k === "Enter" && ev.target.value.trim()) { ev.preventDefault(); p.erreurChemin = ""; chargerPanneau(cote, ev.target.value.trim()); }
    if (k === "Escape") { ev.preventDefault(); saisieSftp(cote, false); }
    return;
  }
  if (ev.target.matches(".sftp-filtre")) { if (k === "ArrowDown") { ev.preventDefault(); grilleSftp(cote).focus(); activerSftp(cote, 0); } return; }
  if (!ev.target.matches(".sftp-grille")) return;
  const page = Math.max(1, Math.floor(ev.target.clientHeight / LIGNE_SFTP) - 1);
  const vers = { ArrowDown: p.actif + 1, ArrowUp: p.actif < 0 ? 0 : p.actif - 1, Home: 0, End: p.vues.length - 1, PageDown: p.actif + page, PageUp: p.actif - page }[k];
  if (vers !== undefined) { ev.preventDefault(); return activerSftp(cote, vers, ev.shiftKey); }
  if (k === "Enter" && p.actif >= 0) { ev.preventDefault(); return ouvrirSftp(cote, p.actif); }
  if (k === "Backspace" && p.parent) { ev.preventDefault(); return chargerPanneau(cote, p.parent); }
  if ((ev.ctrlKey || ev.metaKey) && k.toLowerCase() === "a") { ev.preventDefault(); return actionSftp(cote, "tout"); }
  const raccourci = { F2: "renommer", Delete: "supprimer", ContextMenu: "" }[k];
  if (raccourci === "") { ev.preventDefault(); return menuSftp(cote); }
  if (raccourci) { ev.preventDefault(); const a = actionsSftp(cote).find((x) => x[0] === raccourci); if (a[2]) toast(a[2]); else actionSftp(cote, raccourci); }
});
$("#page").addEventListener("input", (ev) => {
  if (etat.page !== "terminal" || !ev.target.matches(".sftp-filtre")) return;
  const cote = ev.target.closest("[data-cote]").dataset.cote;
  sf[cote].filtre = ev.target.value; sf[cote].actif = -1; grilleSftp(cote).scrollTop = 0; rendreListe(cote);
});
$("#page").addEventListener("focusout", (ev) => { // the path field closes when the focus leaves it (not while its folder loads)
  if (etat.page !== "terminal" || !ev.target.matches?.(".sftp-chemin-champ")) return;
  const cote = ev.target.closest("[data-cote]").dataset.cote;
  setTimeout(() => { const p = sf[cote]; if (p.saisie && !p.charge && !document.activeElement?.matches(".sftp-chemin-champ")) saisieSftp(cote, false); }, 150);
});
$("#page").addEventListener("focusin", (ev) => { const c = etat.page === "terminal" && ev.target.closest?.("[data-cote]"); if (c) sf.dernier = c.dataset.cote; });
$("#page").addEventListener("scroll", (ev) => { // capture: a list's own scroll does not bubble
  if (ev.target.classList?.contains("sftp-grille")) requestAnimationFrame(() => rendreLignes(ev.target.closest("[data-cote]").dataset.cote));
}, true);
// --- SFTP actions (note 12h34): the Actions menu of each panel (also a right click, F2, Delete, Ctrl+A), the
// dialogs (a name, the permissions, a text file), drag and drop between the panels or from the system's explorer,
// and the transfers at the bottom (the queue lives in Go: serveurs_sftp_transferts.go; the page polls it).
async function agirSftp(cote, corps) {
  const r = await fetch(cote === "local" ? "api/serveurs/local/sftp" : urlSftp(), { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: JSON.stringify(corps) }).catch(() => null);
  const d = r ? await r.json().catch(() => ({})) : {};
  if (!r || !r.ok) { toast(erreurSftp(r, d), "erreur"); return null; }
  return d;
}
// [id, label, reason it is greyed out (or ""), shortcut]
function actionsSftp(cote) {
  const p = sf[cote], l = choisisSftp(cote), o = sf[cote === "local" ? "serveur" : "local"], n = l.length;
  const racines = p.chemin === RACINES_SFTP, ouvert = p.chemin !== null && !p.erreur && !p.charge;
  const aucun = !n ? t("Select a file or folder first.") : "", un = n > 1 ? t("Select only one item.") : "";
  const disque = racines && n ? t("A disk cannot be changed from here: open it first.") : "";
  const protege = l.some((x) => x.protege) ? t("Athanor's data folder (vault, keys, settings) is never changed nor sent from here.") : "";
  const session = !term.session ? t("Connect the terminal first.") : "";
  const cible = o.chemin === null || o.chemin === RACINES_SFTP || o.erreur ? t("Open a folder in the other panel first.") : "";
  return [
    ["ouvrir", t("Open"), aucun || un || (cote === "local" && !l[0].dossier ? LOCAL_FERME() : ""), "Enter"],
    ["copier", cote === "local" ? t("Send to the server") : t("Download to this computer"), aucun || session || disque || protege || cible, ""],
    ["renommer", t("Rename"), aucun || un || disque || protege, "F2"],
    ["supprimer", t("Delete"), aucun || disque || protege, t("Del")],
    ["permissions", t("Permissions"), cote === "local" ? t("Permissions are changed on the server's files only.") : aucun, ""],
    ["dossier", t("New folder"), !ouvert || racines ? t("Open a folder first.") : "", ""],
    ["actualiser", t("Refresh"), cote === "serveur" && session, ""],
    ["caches", sf.caches ? t("Hide hidden files") : t("Show hidden files"), "", ""],
    ["tout", t("Select all"), !p.vues.length ? t("Nothing to select in this folder.") : "", MAC ? "Cmd+A" : "Ctrl+A"],
  ];
}
// the menu: under its button, or at the pointer (a right click); the greyed items say why, and stay readable
function menuSftp(cote, x, y) {
  fermerMenuSftp();
  const pan = $(`.sftp-panneau[data-cote="${cote}"]`), b = pan?.querySelector("[data-sftp-menu]"); if (!b || b.disabled) return;
  const m = document.createElement("div");
  m.className = "sftp-menu"; m.id = "sftp-menu"; m.dataset.cote = cote; m.setAttribute("role", "menu"); m.setAttribute("aria-label", t("Actions"));
  m.innerHTML = actionsSftp(cote).map(([id, nom, raison, touche]) => `<button type="button" role="menuitem" tabindex="-1" class="sftp-menu-item" data-sftp-act="${id}"${raison ? ` aria-disabled="true" aria-describedby="sftp-raison-${id}"` : ""}>
    <span class="sftp-menu-nom">${h(nom)}${touche ? `<kbd>${h(touche)}</kbd>` : ""}</span>${raison ? `<span class="sftp-raison" id="sftp-raison-${id}">${h(raison)}</span>` : ""}</button>`).join("");
  if (TELEPHONE_SFTP()) { m.classList.add("feuille"); m.insertAdjacentHTML("afterbegin", `<p class="sftp-feuille-titre m0">${h(cote === "local" ? t("Local") : term.nom || t("Server"))}</p>`); }
  document.body.append(m);
  b.setAttribute("aria-expanded", "true");
  if (m.classList.contains("feuille")) return (m.querySelector(".sftp-menu-item:not([aria-disabled])") || m.querySelector(".sftp-menu-item")).focus();
  const r = b.getBoundingClientRect(), l = m.offsetWidth, hm = m.offsetHeight;
  const gauche = x ?? r.right - l, haut = y ?? (r.bottom + hm + 8 < innerHeight ? r.bottom + 4 : r.top - hm - 4);
  m.style.left = Math.max(8, Math.min(innerWidth - l - 8, gauche)) + "px"; m.style.top = Math.max(8, Math.min(innerHeight - hm - 8, haut)) + "px";
  (m.querySelector(".sftp-menu-item:not([aria-disabled])") || m.querySelector(".sftp-menu-item")).focus();
}
function fermerMenuSftp(rendre) {
  const m = $("#sftp-menu"); if (!m) return;
  const b = $(`.sftp-panneau[data-cote="${m.dataset.cote}"] [data-sftp-menu]`);
  m.remove(); b?.setAttribute("aria-expanded", "false");
  if (rendre) b?.focus();
}
document.addEventListener("click", (ev) => {
  const m = $("#sftp-menu"); if (!m) return;
  const it = ev.target.closest("#sftp-menu [data-sftp-act]");
  if (it) { if (it.getAttribute("aria-disabled") !== "true") { fermerMenuSftp(); actionSftp(m.dataset.cote, it.dataset.sftpAct); } return; }
  if (!ev.target.closest("[data-sftp-menu]")) fermerMenuSftp();
}, true);
document.addEventListener("keydown", (ev) => {
  const m = $("#sftp-menu"); if (!m || !m.contains(document.activeElement)) return;
  const l = [...m.querySelectorAll(".sftp-menu-item")], i = l.indexOf(document.activeElement);
  const vers = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: l.length - 1 }[ev.key];
  if (vers !== undefined) { ev.preventDefault(); l[(vers + l.length) % l.length].focus(); }
  else if (ev.key === "Escape" || ev.key === "Tab") { ev.preventDefault(); fermerMenuSftp(true); }
});
// the chat's model: a list of the app's own, in the theme's colours (a native <select> draws its list with the
// system's, white on white in a dark theme); the SFTP menu's look and keys
function menuModele() {
  const b = $("#chat-modele"); if (!b) return;
  const m = document.createElement("div");
  m.className = "sftp-menu"; m.id = "modele-menu"; m.setAttribute("role", "listbox"); m.setAttribute("aria-label", t("Model"));
  m.innerHTML = (chat.choixModeles || []).map((x) => `<button type="button" role="option" tabindex="-1" class="sftp-menu-item" data-modele="${h(x)}" aria-selected="${chat.modele === x}">${h(x || t("account default"))}</button>`).join("");
  document.body.append(m); b.setAttribute("aria-expanded", "true");
  const r = b.getBoundingClientRect(), l = m.offsetWidth, hm = m.offsetHeight;
  m.style.left = Math.max(8, Math.min(innerWidth - l - 8, r.left)) + "px";
  m.style.top = (r.top - hm - 4 >= 8 ? r.top - hm - 4 : Math.min(innerHeight - hm - 8, r.bottom + 4)) + "px"; // above the field, as the native list
  (m.querySelector('[aria-selected="true"]') || m.firstElementChild)?.focus();
}
function fermerMenuModele(rendre) {
  const m = $("#modele-menu"), b = $("#chat-modele"); if (!m) return;
  m.remove(); b?.setAttribute("aria-expanded", "false");
  if (rendre) b?.focus();
}
document.addEventListener("click", (ev) => {
  if (!$("#modele-menu")) return;
  const it = ev.target.closest("#modele-menu [data-modele]");
  if (it) {
    chat.modele = it.dataset.modele; try { localStorage.setItem("chatModele", chat.modele); } catch (e) { /* this device only */ }
    const s = $("#chat-modele span"); if (s) s.textContent = chat.modele || t("account default");
    return fermerMenuModele(true);
  }
  if (!ev.target.closest("#chat-modele")) fermerMenuModele();
}, true);
document.addEventListener("keydown", (ev) => {
  const m = $("#modele-menu"); if (!m || !m.contains(document.activeElement)) return;
  const l = [...m.children], i = l.indexOf(document.activeElement);
  const vers = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: l.length - 1 }[ev.key];
  if (vers !== undefined) { ev.preventDefault(); l[(vers + l.length) % l.length].focus(); }
  else if (ev.key === "Escape" || ev.key === "Tab") { ev.preventDefault(); fermerMenuModele(true); }
});
document.addEventListener("focusin", (ev) => { const m = $("#modele-menu"); if (m && !m.contains(ev.target) && ev.target.id !== "chat-modele") fermerMenuModele(); });
document.addEventListener("focusin", (ev) => { const m = $("#sftp-menu"); if (m && !m.contains(ev.target) && !ev.target.closest?.("[data-sftp-menu]")) fermerMenuSftp(); });
$("#page").addEventListener("contextmenu", (ev) => { // a right click on a row: that row (kept if already selected), then the menu at the pointer
  const r = etat.page === "terminal" && ev.target.closest(".sftp-entree"); if (!r) return;
  const cote = r.closest("[data-cote]").dataset.cote, x = sf[cote].vues[+r.dataset.i];
  ev.preventDefault();
  if (x && !sf[cote].choisi.has(x.nom)) activerSftp(cote, +r.dataset.i);
  menuSftp(cote, ev.clientX, ev.clientY);
});
function actionSftp(cote, id) {
  const p = sf[cote], l = choisisSftp(cote);
  sf.dernier = cote;
  if (id === "ouvrir") return ouvrirEntreeSftp(cote, l[0]);
  if (id === "copier") return copierSftp(cote, l.map((x) => x.nom));
  if (id === "renommer") return renommerSftp(cote, l[0]);
  if (id === "supprimer") return supprimerSftp(cote, l);
  if (id === "permissions") return permissionsSftp(l);
  if (id === "dossier") return nouveauDossierSftp(cote);
  if (id === "actualiser") return chargerPanneau(cote, p.chemin === null ? "" : p.chemin, "actualiser");
  if (id === "caches") return basculerCachesSftp();
  if (id === "tout") { p.choisi = new Set(p.vues.map((x) => x.nom)); p.ancre = 0; majChoixSftp(cote); grilleSftp(cote)?.focus(); }
}
// modaleSftp(titre, corps html, [{ id, texte, primaire, danger }], { large, init(el), valider(id, el) → true to close })
// → Promise<id | null>. Escape or a click outside: null. Above the page, below the app's confirmation dialog.
function modaleSftp(titre, corps, boutons, o = {}) {
  const fond = document.createElement("div"), avant = document.activeElement, garde = gardePopup();
  fond.className = "dialogue sftp-modale" + (o.large ? " dialogue-large" : ""); fond.setAttribute("role", "dialog"); fond.setAttribute("aria-modal", "true"); fond.setAttribute("aria-labelledby", "sftp-modale-titre");
  fond.innerHTML = `<div class="dialogue-carte"><h3 id="sftp-modale-titre">${h(titre)}</h3>${corps}<p class="erreur petit m0" role="alert" hidden></p>
    <div class="dialogue-boutons">${boutons.map((b) => `<button type="button" class="btn ${b.primaire ? "btn-primaire" : b.danger ? "btn-danger" : ""}" data-m="${h(b.id)}">${h(b.texte)}</button>`).join("")}</div></div>`;
  document.body.append(fond);
  o.init?.(fond);
  (fond.querySelector("input:not([type=checkbox]), textarea") || fond.querySelector("[data-m]")).focus();
  return new Promise((resoudre) => {
    let occupe = false;
    const fin = (v) => { if (!fond.isConnected) return; fond.remove(); document.removeEventListener("keydown", clavier, true); if (avant?.isConnected) avant.focus(); resoudre(v); };
    // while the action works, its button says so; Cancel and Escape still close the window (the work goes on, its
    // caller says how it ended): a window never traps the owner
    const choisir = async (id) => {
      if (occupe) { if (!id) fin(null); return; }
      if (o.valider) {
        const b = id && fond.querySelector(`[data-m="${CSS.escape(id)}"]`), texte = b && b.textContent;
        occupe = true; if (b) { b.disabled = true; b.textContent = o.enCours || t("Working…"); }
        const ok = await o.valider(id, fond).catch(() => false);
        occupe = false; if (b) { b.disabled = false; b.textContent = texte; }
        if (!ok) return;
      }
      fin(id);
    };
    const clavier = (e) => {
      if (!$("#dialogue").hidden || !$("#choix").hidden) return; // the confirmation on top has the keys
      if (garde.touche(e)) { e.preventDefault(); e.stopPropagation(); return; }
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); choisir(null); }
      else if (e.key === "Enter" && e.target.matches("input:not([type=checkbox])")) { e.preventDefault(); e.stopPropagation(); const b = fond.querySelector(".btn-primaire, .btn-danger"); if (b && !b.disabled) choisir(b.dataset.m); }
      else if (e.key === "Tab") {
        const l = [...fond.querySelectorAll("input:not([disabled]), textarea, button:not([disabled]), a[href]")].filter((x) => x.offsetWidth), i = l.indexOf(document.activeElement);
        e.preventDefault(); l[(i + (e.shiftKey ? l.length - 1 : 1)) % l.length]?.focus();
      }
    };
    fond.addEventListener("click", (e) => { const b = e.target.closest("[data-m]"); if (b) { if (!garde.clic(e)) choisir(b.dataset.m); } else if (e.target === fond) choisir(null); });
    document.addEventListener("keydown", clavier, true);
  });
}
const erreurModale = (el, m) => { const p = el.querySelector("[role=alert]"); p.textContent = m || ""; p.hidden = !m; return false; };
// a name typed in a dialog ("" when cancelled): the part before the extension is selected, as in a file explorer
async function nomSftp(titre, texte, valeur, ok) {
  let nom = "";
  const r = await modaleSftp(titre, `<label class="champ-bloc"><span>${h(texte)}</span><input type="text" class="sftp-nom-champ" spellcheck="false" autocomplete="off"></label>`,
    [{ id: "", texte: t("Cancel") }, { id: "ok", texte: ok, primaire: true }], {
      init: (el) => { const c = el.querySelector("input"); c.value = valeur; requestAnimationFrame(() => c.setSelectionRange(0, valeur.lastIndexOf(".") > 0 ? valeur.lastIndexOf(".") : valeur.length)); },
      valider: async (id, el) => {
        if (id !== "ok") return true;
        nom = el.querySelector("input").value.trim();
        return nom && !/[/\\]/.test(nom) && nom !== "." && nom !== ".." ? true : erreurModale(el, t("Give a name without / nor \\."));
      } });
  return r === "ok" ? nom : "";
}
async function renommerSftp(cote, x) {
  const nom = await nomSftp(t("Rename"), t("New name for “{0}”", [x.nom]), x.nom, t("Rename"));
  if (!nom || nom === x.nom) return;
  if (await agirSftp(cote, { renommer: cheminDe(cote, x.nom), nom })) { sf[cote].choisi = new Set([nom]); chargerPanneau(cote, sf[cote].chemin, "actualiser"); annoncerSftp(t("Renamed: {0}", [nom])); }
}
async function nouveauDossierSftp(cote) {
  const nom = await nomSftp(t("New folder"), t("Name of the new folder"), "", t("Create"));
  if (nom && await agirSftp(cote, { dossier: sf[cote].chemin, nom })) { sf[cote].choisi = new Set([nom]); chargerPanneau(cote, sf[cote].chemin, "actualiser"); annoncerSftp(t("Folder created: {0}", [nom])); }
}
// a deletion says what goes first: one file by its name, otherwise how many files and folders, their size and paths
async function supprimerSftp(cote, l) {
  let fichiers = 0, dossiers = 0, taille = 0, tronque = false; const chemins = [];
  for (const x of l) {
    if (!x.dossier || x.lien) { fichiers++; taille += x.taille; chemins.push(cheminDe(cote, x.nom)); continue; }
    const d = await agirSftp(cote, { inventaire: cheminDe(cote, x.nom) }); if (!d) return;
    fichiers += d.fichiers; dossiers += d.dossiers; taille += d.taille; tronque ||= d.tronque; chemins.push(...d.chemins);
  }
  const seul = l.length === 1 && (!l[0].dossier || l[0].lien);
  const message = seul ? t("Delete “{0}”? This cannot be undone.", [l[0].nom])
    : t("Delete {0} files and {1} folders ({2})? This cannot be undone.", [fichiers + (tronque ? "+" : ""), dossiers, tailleSftp(taille)]) + "\n\n" + chemins.slice(0, 8).join("\n")
      + (chemins.length > 8 || tronque ? "\n" + t("…and more.") : "");
  if (!(await confirmer(message, { titre: t("Delete"), ok: t("Delete"), danger: true }))) return;
  for (const x of l) if (!(await agirSftp(cote, { supprimer: cheminDe(cote, x.nom) }))) break;
  sf[cote].choisi.clear(); chargerPanneau(cote, sf[cote].chemin, "actualiser");
  annoncerSftp(t("Deleted: {0}", [l.length === 1 ? l[0].nom : t("{0} items", [l.length])]));
}
// permissions: a box per right (owner, group, others × read, write, run) and the octal value, kept in step
const modeDe = (m) => (m || "").slice(-9).split("").reduce((v, c, i) => v | (c !== "-" ? 1 << (8 - i) : 0), 0);
async function permissionsSftp(l) {
  const qui = [t("Owner"), t("Group"), t("Others")], quoi = [t("Read"), t("Write"), t("Run")];
  const grille = `<p class="muet petit">${h(l.length > 1 ? t("Applies to the {0} selected items.", [l.length]) : l[0].nom)}</p>
    <table class="sftp-droits"><thead><tr><th></th>${quoi.map((x) => `<th scope="col">${h(x)}</th>`).join("")}</tr></thead><tbody>
    ${qui.map((q, i) => `<tr><th scope="row">${h(q)}</th>${quoi.map((x, j) => `<td><input type="checkbox" data-bit="${8 - i * 3 - j}" aria-label="${h(q + " : " + x)}"></td>`).join("")}</tr>`).join("")}</tbody></table>
    <label class="champ-bloc"><span>${h(t("Octal value"))}</span><input type="text" class="sftp-octal" inputmode="numeric" maxlength="4" spellcheck="false" autocomplete="off"></label>`;
  let mode = "";
  const r = await modaleSftp(t("Permissions"), grille, [{ id: "", texte: t("Cancel") }, { id: "ok", texte: t("Apply"), primaire: true }], {
    init: (el) => {
      const champ = el.querySelector(".sftp-octal"), cases = [...el.querySelectorAll("[data-bit]")];
      const vers = (v) => cases.forEach((c) => (c.checked = !!(v & (1 << +c.dataset.bit))));
      champ.value = modeDe(l[0].mode).toString(8).padStart(3, "0"); vers(modeDe(l[0].mode));
      el.addEventListener("change", (e) => { if (e.target.dataset.bit) champ.value = cases.reduce((v, c) => v | (c.checked ? 1 << +c.dataset.bit : 0), 0).toString(8).padStart(3, "0"); });
      champ.addEventListener("input", () => { if (/^[0-7]{3,4}$/.test(champ.value)) vers(parseInt(champ.value.slice(-3), 8)); });
    },
    valider: async (id, el) => {
      if (id !== "ok") return true;
      mode = el.querySelector(".sftp-octal").value.trim();
      if (!/^[0-7]{3,4}$/.test(mode)) return erreurModale(el, t("Give an octal value such as 755 or 644."));
      return !!(await agirSftp("serveur", { permissions: l.map((x) => cheminDe("serveur", x.nom)), mode }));
    } });
  if (r === "ok") { chargerPanneau("serveur", sf.serveur.chemin, "actualiser"); annoncerSftp(t("Permissions set to {0}", [mode])); }
}
// a text file of 1 MB or less opens in a dialog to read and edit; saved on the server after a confirmation.
// Anything else is downloaded, never run.
async function editerSftp(x) {
  const chemin = cheminDe("serveur", x.nom);
  if (x.taille > 1 << 20) { toast(t("This file is larger than 1 MB: it is downloaded instead.")); return telechargerSftp(chemin, x.nom); }
  const r = await fetch(urlSftp("/texte?chemin=" + encodeURIComponent(chemin)), { headers: { "X-Athanor": CSRF } }).catch(() => null);
  const d = r ? await r.json().catch(() => ({})) : {};
  if (r?.status === 422) { toast(t("This is not a text file: it is downloaded instead.")); return telechargerSftp(chemin, x.nom); }
  if (!r || !r.ok) return toast(erreurSftp(r, d), "erreur");
  let modifie = d.modifie, initial = d.contenu;
  const r2 = await modaleSftp(x.nom, `<p class="muet petit m0 sftp-editeur-chemin">${h(chemin)}</p><textarea class="sftp-editeur" spellcheck="false" aria-label="${h(t("Content of {0}", [x.nom]))}"></textarea>`,
    [{ id: "fermer", texte: t("Close") }, { id: "telecharger", texte: t("Download") }, { id: "enregistrer", texte: t("Save"), primaire: true }], {
      large: true,
      init: (el) => {
        const z = el.querySelector("textarea"), b = el.querySelector('[data-m="enregistrer"]');
        z.value = initial; b.disabled = true; z.addEventListener("input", () => (b.disabled = z.value === initial));
      },
      valider: async (id, el) => {
        const z = el.querySelector("textarea"), change = z.value !== initial;
        if (id === "telecharger") { telechargerSftp(chemin, x.nom); return false; }
        if (id !== "enregistrer") return !change || confirmer(t("Close without saving your changes?"), { ok: t("Close"), danger: true });
        if (!change || !(await confirmer(t("Save “{0}” on the server? Its content there is replaced.", [x.nom]), { ok: t("Save") }))) return false;
        const e = await fetch(urlSftp("/texte"), { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: JSON.stringify({ chemin, contenu: z.value, modifie }) }).catch(() => null);
        const de = e ? await e.json().catch(() => ({})) : {};
        if (!e || !e.ok) return erreurModale(el, erreurSftp(e, de));
        initial = z.value; modifie = de.modifie; el.querySelector('[data-m="enregistrer"]').disabled = true;
        erreurModale(el, ""); toast(t("{0} saved on the server.", [x.nom]), "ok"); annoncerSftp(t("Saved: {0}", [x.nom]));
        chargerPanneau("serveur", sf.serveur.chemin, "actualiser");
        return false; // the file stays open
      } });
  return r2;
}
// C1-14: a single-use ticket, then the browser's own download streams the file (never held whole in the page)
async function telechargerSftp(chemin, nom) {
  const r = await fetch(urlSftp("/ticket"), { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: JSON.stringify({ chemin }) }).catch(() => null);
  const d = r ? await r.json().catch(() => ({})) : {};
  if (!r || !r.ok || !d.ticket) return toast(erreurSftp(r, d), "erreur");
  const a = document.createElement("a"); a.href = urlSftp("/ticket/" + encodeURIComponent(d.ticket)); a.download = nom;
  document.body.append(a); a.click(); a.remove();
}
// copy to the other panel: a transfer of the Go queue (envoi or telechargement) into dossier, by default the other
// panel's folder
async function copierSftp(de, noms, dossier) {
  const vers = de === "local" ? "serveur" : "local";
  if (!term.session) return toast(t("Connect the terminal first."), "erreur");
  if (!noms.length) return;
  const r = await fetch(urlSftp("/transferts"), { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" },
    body: JSON.stringify({ sens: de === "local" ? "envoi" : "telechargement", sources: noms.map((n) => cheminDe(de, n)), dossier: dossier || sf[vers].chemin }) }).catch(() => null);
  const d = r ? await r.json().catch(() => ({})) : {};
  if (!r || !r.ok) return toast(erreurSftp(r, d), "erreur");
  for (const id of d.transferts || []) sf.etats[id] ??= "attente"; // known as ours: a transfer done before the first poll still refreshes the panel
  lireTransferts();
}
// --- drag and drop: a row's name to the other panel (or onto one of its folders); files from the system's explorer
// onto the server panel. A selection zone starts on a row's other cells or on the empty space.
$("#page").addEventListener("dragstart", (ev) => {
  const r = etat.page === "terminal" && ev.target.closest?.(".sftp-entree"); if (!r) return;
  const cote = r.closest("[data-cote]").dataset.cote, p = sf[cote], x = p.vues[+r.dataset.i];
  if (!p.choisi.has(x.nom)) activerSftp(cote, +r.dataset.i);
  sf.glisse = cote;
  ev.dataTransfer.effectAllowed = "copy";
  ev.dataTransfer.setData("application/x-athanor-sftp", cote);
});
$("#page").addEventListener("dragend", () => { sf.glisse = ""; document.querySelectorAll(".sftp-panneau.depot").forEach((x) => x.classList.remove("depot")); });
// where a drop lands: the folder row under it, else the panel's folder ("" when nothing can be dropped there)
function depotSftp(ev) {
  const pan = etat.page === "terminal" && ev.target.closest?.(".sftp-panneau"); if (!pan) return null;
  const cote = pan.dataset.cote, p = sf[cote], fichiers = ev.dataTransfer?.types.includes("Files");
  if (!(sf.glisse && sf.glisse !== cote) && !(fichiers && cote === "serveur")) return null;
  if (p.chemin === null || p.chemin === RACINES_SFTP || p.erreur) return null;
  const r = ev.target.closest(".sftp-entree"), x = r && p.vues[+r.dataset.i];
  return { cote, pan, dossier: x && x.dossier && !x.protege ? cheminDe(cote, x.nom) : p.chemin };
}
$("#page").addEventListener("dragover", (ev) => {
  const d = depotSftp(ev);
  if (!d) { if (ev.target.closest?.(".sftp-panneau") && ev.dataTransfer.types.includes("Files")) { ev.preventDefault(); ev.dataTransfer.dropEffect = "none"; } return; } // never the browser opening the file
  ev.preventDefault(); ev.dataTransfer.dropEffect = "copy";
  document.querySelectorAll(".sftp-panneau.depot").forEach((x) => x !== d.pan && x.classList.remove("depot")); d.pan.classList.add("depot");
});
$("#page").addEventListener("dragleave", (ev) => { const pan = ev.target.closest?.(".sftp-panneau"); if (pan && !pan.contains(ev.relatedTarget)) pan.classList.remove("depot"); });
$("#page").addEventListener("drop", (ev) => {
  const pan = etat.page === "terminal" && ev.target.closest?.(".sftp-panneau"); if (!pan) return;
  ev.preventDefault(); pan.classList.remove("depot");
  const d = depotSftp(ev), de = sf.glisse; sf.glisse = "";
  if (!d) return ev.dataTransfer.types.includes("Files") && toast(t("To send files from your file explorer, drop them on the server's panel."));
  if (de && de !== d.cote) return copierSftp(de, choisisSftp(de).map((x) => x.nom), d.dossier);
  const dossiers = [...ev.dataTransfer.items].some((i) => i.webkitGetAsEntry?.()?.isDirectory);
  // shortcut: a folder from the explorer is refused (the browser gives no path); it goes through the Local panel
  if (dossiers) toast(t("Folders cannot be dropped from your file explorer: open their parent in the Local panel and drag them from there."));
  const f = [...ev.dataTransfer.files].filter((x, i) => !ev.dataTransfer.items[i]?.webkitGetAsEntry?.()?.isDirectory);
  if (f.length) envoyerNavigateur(f, d.dossier);
});
// the selection zone: the rows it crosses (by their index: rows off screen too); Ctrl keeps the earlier selection
$("#page").addEventListener("pointerdown", (ev) => {
  const g = etat.page === "terminal" && ev.button === 0 && ev.pointerType === "mouse" && ev.target.closest?.(".sftp-grille");
  if (!g || ev.target.closest(".sftp-prise, .sftp-entete") || ev.target === g && ev.offsetX > g.clientWidth) return; // not its scrollbar
  const cote = g.closest("[data-cote]").dataset.cote, p = sf[cote], haut = g.querySelector(".sftp-entete").offsetHeight;
  const y = (e) => e.clientY - g.getBoundingClientRect().top + g.scrollTop - haut, y0 = y(ev), base = ev.ctrlKey || ev.metaKey ? new Set(p.choisi) : new Set();
  let zone = null;
  const bouger = (e) => {
    const y1 = y(e);
    if (!zone && Math.abs(y1 - y0) < 6) return;
    if (!zone) { zone = document.createElement("div"); zone.className = "sftp-zone"; g.append(zone); }
    const a = Math.max(0, Math.min(y0, y1)), b = Math.max(y0, y1);
    zone.style.top = haut + a + "px"; zone.style.height = b - a + "px";
    const i0 = Math.floor(a / LIGNE_SFTP), i1 = Math.min(p.vues.length - 1, Math.floor(b / LIGNE_SFTP));
    p.choisi = new Set(base); for (let i = i0; i <= i1; i++) p.choisi.add(p.vues[i].nom);
    p.actif = i1 >= i0 ? (y1 > y0 ? i1 : i0) : -1; majChoixSftp(cote);
  };
  const lacher = () => { document.removeEventListener("pointermove", bouger); document.removeEventListener("pointerup", lacher); if (zone) { zone.remove(); sf.zoneFaite = true; g.focus(); } };
  document.addEventListener("pointermove", bouger); document.addEventListener("pointerup", lacher);
});
// files from the explorer, sent by the page one after the other (a name taken: the same question as the queue's)
async function envoyerNavigateur(fichiers, dossier) {
  const d = await fetch(urlSftp("?chemin=" + encodeURIComponent(dossier)), { headers: { "X-Athanor": CSRF } }).then((r) => r.json()).catch(() => ({}));
  const pris = new Set((d.entrees || []).map((x) => x.nom));
  let tous = "";
  for (const f of fichiers) {
    if (!term.session) break;
    let nom = f.name, remplacer = false;
    if (pris.has(nom)) {
      const c = tous ? { choix: tous } : await questionConflit(nom, dossier, fichiers.length > 1);
      if (c?.tous) tous = c.choix;
      if (!c || c.choix === "passer") continue;
      if (c.choix === "garder") nom = nomLibreSftp(nom, pris); else remplacer = true;
    }
    pris.add(nom);
    const e = { id: "n" + Math.random().toString(36).slice(2), sens: "envoi", par: "vous", nom, total: f.size, fait: 0, vitesse: 0, etat: "en_cours", page: true };
    sf.envois.push(e); annoncerEtat(e); rendreTransferts();
    const r = await new Promise((fin) => {
      const x = new XMLHttpRequest(), t0 = performance.now(); e.xhr = x;
      x.open("POST", urlSftp("/fichier?chemin=" + encodeURIComponent(joindreSftp(dossier, nom)) + (remplacer ? "&remplacer=1" : "")));
      x.setRequestHeader("X-Athanor", CSRF); x.setRequestHeader("Content-Type", "application/octet-stream");
      x.upload.onprogress = (p) => { e.fait = p.loaded; e.vitesse = Math.round(p.loaded / Math.max(0.001, (performance.now() - t0) / 1000)); rendreTransferts(); };
      x.onload = () => { let j = {}; try { j = JSON.parse(x.responseText); } catch { /* not JSON */ } fin({ ok: x.status === 200, status: x.status, j }); };
      x.onerror = () => fin({ ok: false, status: 0, j: {} });
      x.onabort = () => fin({ annule: true });
      x.send(f);
    });
    delete e.xhr;
    Object.assign(e, r.annule ? { etat: "annule" } : r.ok ? { etat: "termine", fait: f.size } : { etat: "erreur", erreur: erreurSftp(r, r.j) });
    annoncerEtat(e); rendreTransferts();
  }
  chargerPanneau("serveur", sf.serveur.chemin, "actualiser");
}
function nomLibreSftp(nom, pris) {
  const i = nom.lastIndexOf("."), base = i > 0 ? nom.slice(0, i) : nom, ext = i > 0 ? nom.slice(i) : "";
  for (let n = 1; ; n++) { const x = `${base} (${n})${ext}`; if (!pris.has(x)) return x; }
}
// the name is taken: replace, keep both or skip, never an overwrite without an answer (Escape: no answer yet)
function questionConflit(nom, dossier, plusieurs) {
  return choisir(t("“{0}” already exists in {1}. What do you want to do?", [nom, dossier]), [
    { id: "passer", texte: t("Skip") }, { id: "garder", texte: t("Keep both") }, { id: "remplacer", texte: t("Replace"), danger: true }],
  { titre: t("Name already taken"), case: plusieurs ? t("Apply to all the next conflicts") : "" }).then((r) => { const c = plusieurs ? r.choix : r; return c ? { choix: c, tous: plusieurs && r.coche } : null; });
}
// --- the transfers: polled while one is under way (or the SFTP tab is open), shown at the bottom, announced politely
const ACTIF_TR = ["attente", "en_cours", "conflit"];
async function lireTransferts() {
  clearTimeout(sf.minuteur);
  if (etat.page !== "terminal" || !term.session) return;
  const r = await fetch(urlSftp("/transferts"), { headers: { "X-Athanor": CSRF } }).catch(() => null);
  const d = r && r.ok ? await r.json().catch(() => null) : null;
  if (d) {
    const fini = { envoi: false, telechargement: false };
    for (const x of d.transferts || []) { if (sf.etats[x.id] && sf.etats[x.id] !== x.etat && x.etat === "termine") fini[x.sens] = true; annoncerEtat(x); }
    sf.transferts = d.transferts || []; rendreTransferts();
    if (fini.envoi && sf.serveur.chemin) chargerPanneau("serveur", sf.serveur.chemin, "actualiser");
    if (fini.telechargement && sf.local.chemin) chargerPanneau("local", sf.local.chemin, "actualiser");
    const c = sf.transferts.find((x) => x.etat === "conflit" && !sf.ecartes.has(x.id));
    if (c && !sf.question) demanderConflit(c);
  }
  const actifs = [...sf.transferts, ...sf.envois].some((x) => ACTIF_TR.includes(x.etat));
  if (actifs || sf.onglet === "sftp") sf.minuteur = setTimeout(lireTransferts, actifs ? 700 : 4000);
}
async function demanderConflit(x) {
  sf.question = x.id;
  const r = await questionConflit(x.conflit || x.nom, x.cible ? x.cible.replace(/[\\/][^\\/]*$/, "") || "/" : x.sens === "envoi" ? t("the server") : t("this computer"), true);
  sf.question = "";
  if (!r) { sf.ecartes.add(x.id); return rendreTransferts(); } // asked again from its row
  agirTransfert(x.id, r.choix, r.tous);
}
async function agirTransfert(id, action, tous) {
  const e = sf.envois.find((x) => x.id === id);
  if (e) { if (action === "annuler") e.xhr?.abort(); if (action === "retirer") sf.envois.splice(sf.envois.indexOf(e), 1); return rendreTransferts(); }
  if (action === "choisir") { sf.ecartes.delete(id); const x = sf.transferts.find((y) => y.id === id); return x && demanderConflit(x); }
  if (action === "vider") {
    sf.envois = sf.envois.filter((x) => ACTIF_TR.includes(x.etat));
    for (const x of sf.transferts.filter((y) => !ACTIF_TR.includes(y.etat))) await agirTransfert(x.id, "retirer");
    return lireTransferts();
  }
  const r = await fetch(urlSftp("/transferts/" + encodeURIComponent(id)), { method: "POST", headers: { "X-Athanor": CSRF, "Content-Type": "application/json" }, body: JSON.stringify({ action, tous: !!tous }) }).catch(() => null);
  if (!r || !r.ok) { const d = r ? await r.json().catch(() => ({})) : {}; if (action !== "retirer") toast(erreurSftp(r, d), "erreur"); }
  if (action !== "vider") lireTransferts();
}
function annoncerSftp(m) { const a = $("#sftp-annonce"); if (a) { a.textContent = ""; requestAnimationFrame(() => (a.textContent = m)); } }
// a polite announcement when a transfer starts, ends, fails or waits for an answer (never at each percent)
function annoncerEtat(x) {
  const id = x.id, e = x.etat, nom = x.nom, avant = sf.etats[id];
  if (avant === e) return;
  sf.etats[id] = e;
  if (avant === undefined && !ACTIF_TR.includes(e)) return; // already over when first seen: not news
  const m = { en_cours: avant ? "" : t("Transfer started: {0}", [nom]), termine: t("Transfer done: {0}", [nom]), erreur: t("Transfer failed: {0}", [nom]), annule: t("Transfer cancelled: {0}", [nom]), conflit: t("Name already taken: {0}", [nom]) }[e];
  if (m) annoncerSftp(m);
}
const etatTr = () => ({ attente: t("Waiting"), en_cours: t("In progress"), conflit: t("Waiting for your answer"), termine: t("Done"), passe: t("Skipped"), annule: t("Cancelled"), erreur: t("Failed") });
function rendreTransferts() {
  const el = $("#sftp-transferts"); if (!el) return;
  // the focus survives the redraw: the same button, else the one at its place, else the last panel used
  const f = el.contains(document.activeElement) ? document.activeElement : null, boutons = () => [...el.querySelectorAll("button")], rang = f ? boutons().indexOf(f) : -1;
  const garder = () => f && (el.querySelector(`[data-sftp-tr="${CSS.escape(f.dataset.sftpTr || "")}"][data-action="${CSS.escape(f.dataset.action || "")}"]`)
    || boutons()[Math.min(rang, boutons().length - 1)] || grilleSftp(sf.dernier || "serveur"))?.focus();
  const l = [...sf.envois, ...sf.transferts];
  el.hidden = !l.length; if (!l.length) { el.replaceChildren(); return garder(); }
  const actifs = l.filter((x) => ACTIF_TR.includes(x.etat)).length, ET = etatTr();
  const bouton = (x, action, texte, primaire) => `<button type="button" class="btn btn-petit${primaire ? " btn-primaire" : ""}" data-sftp-tr="${h(x.id)}" data-action="${action}" aria-label="${h(texte + " : " + x.nom)}">${h(texte)}</button>`;
  el.innerHTML = `<div class="sftp-tr-tete"><h3 id="sftp-transferts-titre" class="m0">${t("Transfers")}</h3><span class="muet petit">${h(actifs ? t("{0} under way", [actifs]) : t("All done"))}</span>
    ${l.some((x) => !ACTIF_TR.includes(x.etat)) ? `<button type="button" class="btn btn-petit" data-sftp-tr="*" data-action="vider">${t("Clear finished")}</button>` : ""}</div>
    <ul class="sftp-tr-liste">${l.map((x) => {
      const pc = x.total ? Math.min(100, Math.round(100 * x.fait / x.total)) : x.etat === "termine" ? 100 : 0;
      const detail = [x.total ? `${tailleSftp(x.fait)} / ${tailleSftp(x.total)}` : "", x.etat === "en_cours" && x.vitesse ? tailleSftp(x.vitesse) + "/s" : "", x.fichiers_total > 1 ? t("{0} of {1} files", [x.fichiers, x.fichiers_total]) : "", ET[x.etat] || x.etat].filter(Boolean).join(" · ");
      return `<li class="sftp-tr sftp-tr-${h(x.etat)}"><span class="sftp-tr-ic" title="${h(x.sens === "envoi" ? t("Sent to the server") : t("Downloaded to this computer"))}">${ic(x.sens === "envoi" ? "haut" : "bas")}</span>
        <div class="sftp-tr-texte"><span class="sftp-tr-nom">${h(x.nom)}${x.par === "assistant" ? ` <span class="badge petit">${t("by the assistant")}</span>` : ""}</span>
          <progress max="100" value="${pc}" aria-label="${h(x.nom)}"></progress><span class="muet petit">${h(detail)}${x.erreur ? ` — <span class="erreur">${h(x.erreur)}</span>` : ""}</span></div>
        <div class="sftp-tr-boutons">${x.etat === "conflit" ? bouton(x, "choisir", t("Choose…"), true) : ""}${ACTIF_TR.includes(x.etat) && !(x.page && x.etat === "attente") ? bouton(x, "annuler", t("Cancel")) : ""}${x.etat === "erreur" && x.par === "vous" && !x.page ? bouton(x, "reprendre", t("Resume")) : ""}${!ACTIF_TR.includes(x.etat) ? bouton(x, "retirer", t("Remove")) : ""}</div></li>`;
    }).join("")}</ul>`;
  garder();
}
// --- The assistant beside the terminal (M231e): a Servers task on this server whose every call shows here live.
// Mode "separate connection": its agent's calls each open their own SSH session (serveurs_ia_terminal.go), with
// the same guards as any task: risk class, a plan before any change, your decision, backups, outputs as data.
// Mode "live in my terminal" (M231f): the same calls, also shown on your terminal's screen, its typing locked meanwhile.
const ia = { visible: localStorage.getItem("athanor.terminal.ia") === "1", mode: localStorage.getItem("athanor.terminal.ia.mode") === "direct" ? "direct" : "apart",
  verrou: "", taches: [], plans: {}, lu: "", minuteur: 0, ouvertes: new Set(), suivi: true, envoi: false, file: [], autorisation: "" };
// M244f: the assistant's permission mode, kept per server and decided in Go (serveurs_autorisation.go)
const AUTORISATIONS_IA = () => [["manuel", t("Manual"), t("Asks you before every command, even to look at the disk space. Stricter than a project's Manual, which reads its servers freely.")],
  ["auto", t("Auto"), t("Runs each command at once, with no plan to read first: installing a package goes through, deleting a folder waits for you. Asks you before a dangerous command (deleting, formatting, stopping, permissions, firewall…) or a command it does not know.")],
  ["modifications", t("Accept changes"), t("Writes its whole plan in the thread first (for example: install nginx, write its configuration, reload it), then applies it without waiting for you. Asks you only when the plan holds a dangerous command or one it does not know.")],
  ["ignorer", t("Ignore permissions"), t("Does everything without asking you, dangerous commands included.")]];
// M272: the same four modes for a project on its servers (Manual keeps the plan rules)
const PERMISSIONS_PROJET = () => [["manuel", t("Manual"), t("Reads the servers freely; asks your accord for each plan of changes, for example before installing nginx.")],
  ["auto", t("Auto"), t("Runs reads and changes on the servers at once, with no plan to read first: installing nginx goes through, deleting a folder waits for you. Asks you before a dangerous command or a command it does not know.")],
  ["modifications", t("Accept changes"), t("Still writes a plan of its changes (for example: install nginx, write its configuration), then applies it without waiting for you. Asks you only when a plan holds a dangerous command or one it does not know.")],
  ["ignorer", t("Ignore permissions"), t("Does everything without asking you, dangerous commands and production deployments included, and never stops for a password.")]];
// M272: the one permission selector (the terminal's assistant, a project, Settings › Permissions);
// defaut: the "" option (Settings' mode); distant: Ignore permissions is chosen in Athanor's window only
function selecteurPermissions(id, mode, { defaut, desactive, distant } = {}) {
  const l = (defaut ? [["", defaut]] : []).concat(AUTORISATIONS_IA());
  return `<select id="${id}" aria-describedby="${id}-aide"${desactive ? " disabled" : ""}>${l.map(([v, titre]) => `<option value="${v}"${mode === v ? " selected" : ""}${distant && v === "ignorer" && mode !== v ? " disabled" : ""}>${h(titre)}</option>`).join("")}</select>`;
}
function aidePermission(mode, phrases) {
  const [, , phrase] = phrases.find(([v]) => v === mode) || phrases[0];
  return mode === "ignorer" ? `${ic("alerte")} ${h(phrase)}` : h(phrase);
}
const titrePermission = (mode) => (AUTORISATIONS_IA().find(([v]) => v === mode) || AUTORISATIONS_IA()[0])[1];
// M272: Ignore permissions is confirmed, with Athanor's password when it has one (choixIgnorer in Go): {} or
// {mot_de_passe} for the request, false when cancelled
async function confirmerIgnorer(texte) {
  return preuveMdp(texte + " " + t("Retype Athanor's password to confirm."), { titre: t("Ignore permissions?"), ok: t("Ignore permissions"), danger: true }, texte);
}
function aideAutorisationIA() {
  if (!ia.autorisation) return h(t("Loading…")); // M244k2: never the previous server's mode
  return aidePermission(ia.autorisation, AUTORISATIONS_IA());
}
function majAutorisationIA() {
  const sel = $("#ia-autorisation"), z = $("#ia-autorisation-zone"); if (!sel || !z) return;
  sel.value = ia.autorisation; sel.disabled = !ia.autorisation || !$("#ia-form"); $("#ia-autorisation-aide").innerHTML = aideAutorisationIA();
}
async function changerAutorisationIA(sel) {
  const mode = sel.value, avant = ia.autorisation;
  if (mode === "ignorer" && !(await confirmer(t("The assistant will run every command on this server without asking you, deleting, formatting, stopping or firewall changes included. Choose it only for a server you can rebuild."),
    { titre: t("Ignore permissions?"), ok: t("Ignore permissions"), danger: true }))) { sel.value = avant; return sel.focus(); }
  const r = await action(api("serveurs/" + encodeURIComponent(term.id) + "/autorisation", "POST", { mode, confirmer: mode === "ignorer" }));
  if (r) ia.autorisation = r.autorisation || mode;
  majAutorisationIA();
}
const ETATS_ACTION_IA = () => ({ en_cours: [t("running…"), "pv-claude"], ok: [t("Done"), "pv-ok"], erreur: [t("Failed"), "pv-vous"], refusee: [t("Refused"), "pv-vous"], plan_requis: [t("Needs a plan"), ""] });
function panneauIA(distant) {
  const MODES = [["apart", "Separate connection", "It opens its own SSH session on the server, so it never gets in your way; you follow each command here."],
    ["direct", "Live in my terminal", "Its commands run in its own connection and are copied onto your terminal's screen as they run; your typing waits meanwhile. Your shell's folder, variables and history stay your own."]];
  // M242c, top to bottom: the compact modes, the thread, the decision card, the status line, the queued line, the input
  return `<aside class="ia" id="ia" aria-label="${h(t("Assistant"))}">
    <fieldset class="ia-modes"><legend class="cache-visuel">${t("How the assistant works")}</legend>
      ${MODES.map(([v, titre]) => `<label class="ia-mode${ia.mode === v ? " actif" : ""}"><input type="radio" name="ia-mode" value="${v}"${ia.mode === v ? " checked" : ""}><b>${t(titre)}</b></label>`).join("")}</fieldset>
    <div class="ia-autorisation" id="ia-autorisation-zone"><label for="ia-autorisation" class="petit">${t("Permissions")}</label>
      ${selecteurPermissions("ia-autorisation", ia.autorisation, { desactive: distant || !ia.autorisation })}
      <span class="petit" id="ia-autorisation-aide">${aideAutorisationIA()}</span>
      <span class="muet petit">${t("Only for your tasks with this assistant: a project's deployment follows that project's permission (Manage).")}</span></div>
    <details class="ia-aide"><summary class="petit">${t("How does it work?")}</summary>
      ${MODES.map(([, titre, phrase]) => `<p class="petit m0"><b>${t(titre)}</b> — ${t(phrase)}</p>`).join("")}
      ${AUTORISATIONS_IA().map(([, titre, phrase]) => `<p class="petit m0"><b>${h(titre)}</b> — ${h(phrase)}</p>`).join("")}</details>
    <div class="ia-fil-zone"><div class="ia-fil" id="ia-fil" aria-live="polite"></div>
      <button type="button" class="btn btn-petit ia-dernier" id="ia-dernier" data-ia-dernier hidden>${t("Go to the latest message")} ${ic("descendre")}</button></div>
    <div class="ia-decision" id="ia-decision" hidden></div>
    <div class="ia-encours" id="ia-encours"></div>
    ${distant ? `<p class="muet petit m0">${t("Tasks are launched from the computer; their plans are decided on their cards, on the For you page.")}</p>`
      : `<div class="ia-file" id="ia-file" role="status" hidden></div>
      <form class="composeur" id="ia-form"><label for="ia-texte" class="cache-visuel">${t("Ask the assistant")}</label>
      <textarea id="ia-texte" rows="2" maxlength="4000" placeholder="${h(t("e.g. Install and configure Caddy for this domain"))}"></textarea>
      <div class="composeur-bas"><button type="submit" class="btn btn-primaire">${t("Send")}</button></div></form>`}
  </aside>`;
}
// the server's tasks read again; again in 1.5 s while one runs and the page is still this terminal
async function chargerIA() {
  clearTimeout(ia.minuteur);
  const id = term.id; if (!$("#ia") || !id) return;
  // its own session's lock only: another tab on this server is never locked by this one's task
  const r = await api("serveurs/" + encodeURIComponent(id) + "/taches?terminal=" + encodeURIComponent(term.session || "")).catch(() => null);
  if (etat.page !== "terminal" || term.id !== id) return;
  if (!r !== !!ia.hs) { ia.hs = !r; ia.lu = ""; if (!r) rendreIA(); }
  if (r && r.autorisation && r.autorisation !== ia.autorisation) { ia.autorisation = r.autorisation; majAutorisationIA(); }
  if (r) { const sig = JSON.stringify(r.taches) + JSON.stringify(r.plans); if (sig !== ia.lu || !$("#ia-fil").childElementCount) { ia.lu = sig; ia.taches = (r.taches || []).filter((x) => !x.env); ia.plans = r.plans || {}; rendreIA(); } }
  if (ia.taches.some((x) => !tacheFinie(x))) ia.minuteur = setTimeout(chargerIA, 1500);
}
function actionIA(a) {
  const [lib, cl] = ETATS_ACTION_IA()[a.etat] || [a.etat, ""], cla = CLASSES_ETAPE()[a.classe];
  const quoi = a.outil === "ssh_commande" ? "$ " + a.quoi : t(a.libelle || a.outil) + (a.quoi ? " · " + a.quoi : "");
  const corps = (a.sortie ? `<pre class="ia-sortie">${h(a.sortie)}${a.coupee ? "\n…" : ""}</pre>` : "") + (a.detail ? `<p class="petit m0 ${a.etat === "refusee" ? "pv-vous" : "muet"}">${h(raisonEtConseil(a.detail))}</p>` : "")
    + (a.etat === "erreur" && !a.detail ? `<p class="petit muet m0">${h(t("Exit code {0}", [a.code]))}</p>` : "");
  const tete = `<code class="ia-quoi">${h(quoi)}</code> ${cla ? `<span class="pv-etat ${cla[1]}">${h(cla[0])}</span>` : ""} <span class="pv-etat ${cl}">${h(lib)}</span>`;
  const cle = a.t + "#" + a.n;
  return corps ? `<li><details class="ia-action" data-ia-action="${h(cle)}"${ia.ouvertes.has(cle) ? " open" : ""}><summary>${tete}</summary>${corps}</details></li>` : `<li class="ia-action">${tete}</li>`;
}
// the assistant's one state (M242b), sent by Go on each task (M242a): the terminal's banner, the chat's status line,
// its cards and the terminal's lock all read it, never the task's own steps
const assIA = (x) => x.assistant || ({ attente_accord: "attente_decision", arretee: "arretee", echec: "erreur", finie: "repos" })[x.etat] || "travail";
const vivanteIA = (x) => ["travail", "attente_decision"].includes(assIA(x));
function etatIA() {
  if (ia.hs) return { etat: "hs" };
  const v = ia.taches.filter(vivanteIA), x = v.find((y) => y.verrou) || v.find((y) => assIA(y) === "attente_decision") || v[0];
  if (x) return { etat: assIA(x), tache: x };
  const d = ia.taches[0];
  return d && ["arretee", "erreur"].includes(assIA(d)) ? { etat: assIA(d), tache: d } : { etat: "repos" };
}
const planIA = (x) => (x.plans || []).slice(-1)[0] || "";
// a task's plan: in the decision card over the input while it waits, struck "not applied" in the thread once stopped
function planCarteIA(x) {
  const plan = planIA(x), p = plan && ia.plans[plan], perime = assIA(x) === "arretee"; if (!p) return "";
  return `<div class="ia-plan${perime ? " perime" : ""}"><p class="m0"><b>${t("Plan to apply")}</b> <span class="muet petit">${h(tn((p.etapes || []).length, "1 step", "{0} steps", [(p.etapes || []).length]))}</span></p>${blocPlan({}, p)}
      ${perime ? `<p class="m0 petit pv-vous">${t("Not applied: the task was stopped before your decision.")}</p>` : (etat.vue || {}).distant ? "" : `<div class="ligne m0"><button type="button" class="btn btn-primaire btn-petit" data-ia-decider="accepter" data-plan="${h(plan)}">${t("Accept")}</button>
      <button type="button" class="btn btn-petit" data-ia-decider="refuser" data-plan="${h(plan)}">${t("Refuse")}</button>
      <button type="button" class="btn btn-petit" data-ia-modifier="${h(x.id)}">${t("Modify")}</button>
      <a href="#approbations" class="petit" data-ia-carte="${h(plan)}">${t("Decide on its card")}</a></div>`}</div>`;
}
function tacheIA(x) {
  const a = assIA(x), fini = !vivanteIA(x), [lib, cl] = ETATS_TACHE_SRV()[{ arretee: "arretee", erreur: "echec" }[a] || x.etat] || [x.etat, ""], fin = (x.historique || []).slice(-1)[0] || {};
  const carte = a === "arretee" ? planCarteIA(x) : ""; // a stopped task with a plan: its card says it, once
  return `<div class="ia-tache" data-tache="${h(x.id)}"><p class="ia-demande">${h(titreTache(x))}${x.direct ? ` <span class="pv-etat pv-claude">${t("Shown in your terminal")}</span>` : ""}</p>
    ${(x.actions || []).length ? `<ol class="ia-actions">${x.actions.map(actionIA).join("")}</ol>` : ""}
    ${carte}
    ${x.resultat ? `<div class="ia-reponse">${mdChat(x.resultat, true)}</div>` : ""}
    ${!fini || carte ? "" : a === "erreur" ? `<p class="m0 petit ia-echec"><span class="echec">${h(fin.detail ? raisonEtConseil(fin.detail) : t("The task failed without giving a reason."))}</span>${(etat.vue || {}).distant ? "" : ` <button type="button" class="btn btn-petit" data-ia-reessayer="${h(x.id)}">${t("Retry")}</button>`}</p>`
      : `<p class="m0 petit"><span class="pv-etat ${cl}">${h(lib)}</span>${x.etat === "arretee" && fin.detail ? ` <span class="muet">${h(t(fin.detail))}</span>` : ""}</p>`}</div>`;
}
function erreurIA(x) { // the status line of a failed task says why, as its thread does
  const fin = ((x || {}).historique || []).slice(-1)[0] || {};
  return t("Failed: {0}", [fin.detail ? t(fin.detail) : t("The task failed without giving a reason.")]);
}
// redrawn at each poll that brings news: a keyboard user's focus stays where it was
function rendreIA() { const p = $("#ia"); if (p) garderFocus(p, dessinerIA); }
function dessinerIA() {
  const fil = $("#ia-fil"), zone = $("#ia-encours"); if (!fil || !zone) return;
  const l = ia.taches.slice(0, 10).reverse(), e = etatIA(), courante = vivanteIA(e.tache || {}) ? e.tache : null, bas = fil.scrollHeight - fil.scrollTop - fil.clientHeight < 40;
  fil.innerHTML = l.length ? l.map(tacheIA).join("") : `<div class="ia-vide"><p class="m0"><b>${t("Ask in plain words what this server needs.")}</b></p>
    <p class="muet petit m0">${t("The assistant reads the server first, then proposes a plan: nothing changes before you accept it, a destructive step backs up first, and what the server answers is never taken as an order.")}</p></div>`;
  const dec = $("#ia-decision"), cartes = ia.taches.filter((x) => assIA(x) === "attente_decision").map(planCarteIA).join("");
  if (dec) { dec.hidden = !cartes; dec.innerHTML = cartes; }
  if (ia.file.length && !courante && !ia.envoi) envoyerIA(ia.file.shift()); // the assistant is free: the first queued message goes now, the next ones wait their turn
  const f = $("#ia-file");
  if (f) { f.hidden = !ia.file.length; f.innerHTML = ia.file.map((a, i) => `<div class="ia-file-ligne"><span class="ia-file-texte petit" title="${h(a)}">${h(t("Queued: {0}", [a.replace(/\s+/g, " ")]))}</span>
    <button type="button" class="btn btn-petit" data-ia-envoyer-file="${i}" title="${h(t("Stops the task typing in your terminal, then sends this message"))}">${t("Send now")}</button><button type="button" class="btn btn-petit" data-ia-retirer-file="${i}">${t("Remove")}</button></div>`).join(""); }
  const enCours = courante && (courante.actions || []).filter((a) => a.etat === "en_cours").slice(-1)[0];
  const texte = { repos: t("The assistant is idle."), attente_decision: t("Waiting for your decision"), arretee: t("Stopped"), erreur: erreurIA(e.tache),
    hs: t("Athanor does not answer: the assistant's state is unknown, your terminal stays free.") }[e.etat]
    || (enCours ? t(courante.verrou ? "Running in your terminal: {0}" : "Running: {0}", [enCours.quoi]) : (ETATS_TACHE_SRV()[courante.etat] || [t("The assistant is working")])[0]);
  zone.dataset.etat = e.etat;
  zone.innerHTML = `<span class="pastille ${{ travail: "travaille", attente_decision: "attend", arretee: "arret", erreur: "arret", hs: "arret" }[e.etat] || ""}"></span><span class="ia-encours-texte petit">${h(texte)}</span>
    <button type="button" class="btn btn-danger btn-petit" data-ia-arreter="${h(courante ? courante.id : "")}"${courante ? (etat.vue || {}).distant ? " disabled" : "" : ' disabled aria-hidden="true" data-vide'}>${t("Stop")}</button>`;
  // after the zones under the thread took their height (decision card, queued line): its bottom stays in view
  if (bas || ia.suivi) { fil.scrollTop = fil.scrollHeight; ia.suivi = false; }
  basFilIA();
  bandeauTerminal(e);
}
// the thread follows new messages while it is read at its bottom; scrolled up, a button brings it back down
function basFilIA() {
  const fil = $("#ia-fil"), b = $("#ia-dernier"); if (fil && b) b.hidden = fil.scrollHeight - fil.scrollTop - fil.clientHeight < 40;
}
$("#page").addEventListener("scroll", (ev) => { if (ev.target.id === "ia-fil") basFilIA(); }, true);
// the banner over the terminal says the assistant's one state: "working" while one of its commands runs in this
// terminal (mode "live in my terminal"), whose typing is locked then only (the Go side refuses it too, 423), with
// Stop and Take over; "waiting for your decision" with Accept, Refuse and Modify, the terminal free; else nothing
function bandeauTerminal(e) {
  const x = e.tache, cle = e.etat === "travail" && x.verrou && term.session && !term.msg ? "v" + x.id : e.etat === "attente_decision" && ia.plans[planIA(x)] ? "d" + planIA(x) : "";
  verrouTerminal(cle[0] === "v" ? x.id : "");
  const hote = $("#term-hote"); if (!hote) return;
  let b = $("#term-verrou");
  if (!cle) { b?.remove(); hote.classList.remove("verrouille", "avec-bandeau"); }
  else if (!b || b.dataset.cle !== cle) {
    if (!b) { b = document.createElement("div"); b.id = "term-verrou"; b.setAttribute("role", "status"); hote.prepend(b); }
    const dis = (etat.vue || {}).distant ? " disabled" : "", p = planIA(x);
    b.dataset.cle = cle; b.className = "term-verrou" + (cle[0] === "d" ? " decision" : "");
    b.innerHTML = cle[0] === "v" ? `<span class="pastille travaille"></span><span class="term-verrou-texte" title="${h(t("Your typing is locked so that you never both type at once."))}"><b>${t("The assistant is working")}</b> <span class="petit">${t("Your typing is locked so that you never both type at once.")}</span></span>
      <button type="button" class="btn btn-danger btn-petit" data-ia-arreter="${h(x.id)}"${dis}>${t("Stop")}</button><button type="button" class="btn btn-petit" data-ia-main="${h(x.id)}"${dis}>${t("Take over")}</button>`
      : `<span class="pastille attend"></span><span class="term-verrou-texte"><b>${t("Waiting for your decision")}</b> <span class="petit">${t("The assistant waits for your decision on its plan; your terminal stays yours.")}</span></span>
      <button type="button" class="btn btn-primaire btn-petit" data-ia-decider="accepter" data-plan="${h(p)}"${dis}>${t("Accept")}</button><button type="button" class="btn btn-petit" data-ia-decider="refuser" data-plan="${h(p)}"${dis}>${t("Refuse")}</button><button type="button" class="btn btn-petit" data-ia-modifier="${h(x.id)}"${dis}>${t("Modify")}</button>`;
    hote.classList.toggle("verrouille", cle[0] === "v"); hote.classList.add("avec-bandeau");
  }
  requestAnimationFrame(() => term.fit && term.el && term.el.offsetWidth && term.fit.fit());
}
function verrouTerminal(id) {
  // nothing is typed when the lock falls: a line begun before it, or less/vim, must never receive an Enter (Go writes its message)
  ia.verrou = id;
  if (term.x && term.session && !term.msg && !term.reco) term.x.options.disableStdin = !!id;
}
$("#page").addEventListener("change", (ev) => {
  if (etat.page === "terminal" && ev.target.id === "ia-autorisation") return changerAutorisationIA(ev.target);
  if (etat.page !== "terminal" || ev.target.name !== "ia-mode") return;
  ia.mode = ev.target.value; localStorage.setItem("athanor.terminal.ia.mode", ia.mode);
  document.querySelectorAll(".ia-mode").forEach((l) => l.classList.toggle("actif", l.querySelector("input").checked));
});
$("#page").addEventListener("toggle", (ev) => {
  const d = ev.target; if (etat.page !== "terminal" || !d.matches || !d.matches(".ia-action")) return;
  if (d.open) ia.ouvertes.add(d.dataset.iaAction); else ia.ouvertes.delete(d.dataset.iaAction);
}, true);
$("#page").addEventListener("submit", async (ev) => {
  if (etat.page !== "terminal" || ev.target.id !== "ia-form") return;
  ev.preventDefault();
  const champ = $("#ia-texte"), texte = champ.value.trim();
  if (!texte) return champ.focus();
  if (ia.envoi) return; // a double Enter sends once
  const m = ia.modifier && ia.taches.find((x) => x.id === ia.modifier && assIA(x) === "attente_decision"); ia.modifier = "";
  if (m) { if (!(await action(api("serveurs/" + encodeURIComponent(term.id) + "/taches/" + encodeURIComponent(m.id) + "/arreter", "POST")))) return; m.assistant = "arretee"; }
  if (ia.mode === "direct" && !term.session) return toast(t("Connect the terminal first, or choose Separate connection."), "erreur");
  // live in the terminal: one task at a time types in it, the next waits its turn (a separate connection runs at once)
  if (ia.mode === "direct" && ia.taches.some((x) => x.direct && vivanteIA(x))) { ia.file.push(texte); champ.value = ""; return rendreIA(); }
  if (await envoyerIA(texte)) champ.value = "";
});
// the button is greyed only while the request is really on its way, and says so; on a failure the text stays
// suite: the task stopped for this message (Send now): the Go side gives the agent its request and last message too
async function envoyerIA(texte, suite) {
  const b = $("#ia-form [type=submit]");
  ia.envoi = true; if (b) { b.disabled = true; b.textContent = t("Sending…"); }
  const r = await lancerTacheSrv(term.id, texte, "", ia.mode === "direct" ? term.session : "", term.session, suite).finally(() => {
    ia.envoi = false; const b2 = $("#ia-form [type=submit]"); if (b2) { b2.disabled = false; b2.textContent = t("Send"); }
  });
  if (!r) { const c = $("#ia-texte"); if (c && !c.value.trim()) c.value = texte; return false; }
  ia.suivi = true; ia.taches.unshift(r.tache); rendreIA(); chargerIA();
  return true;
}
$("#page").addEventListener("keydown", (ev) => { // Enter sends, Shift+Enter makes a new line
  if (etat.page === "terminal" && ev.target.id === "ia-texte") entreeEnvoie(ev, () => $("#ia-form").requestSubmit());
});
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "terminal") return;
  if (ev.target.closest("[data-ia-dernier]")) { const fil = $("#ia-fil"); fil.scrollTop = fil.scrollHeight; return basFilIA(); }
  const fe = ev.target.closest("[data-ia-envoyer-file]");
  if (fe) { // note 19h03 §7: this queued message goes ahead (an answer to the assistant's question); the task typing in the terminal stops first, and goes with it as its context (M244k4)
    const i = +fe.dataset.iaEnvoyerFile, a = ia.file[i]; if (a === undefined || ia.envoi) return;
    ia.file.splice(i, 1); rendreIA();
    let suite = "";
    for (const x of ia.taches.filter((y) => y.direct && vivanteIA(y))) {
      if (!(await action(api("serveurs/" + encodeURIComponent(term.id) + "/taches/" + encodeURIComponent(x.id) + "/arreter", "POST")))) { ia.file.splice(i, 0, a); return rendreIA(); } // not stopped: the message stays queued, in its place
      x.assistant = "arretee"; suite = suite || x.id;
    }
    return envoyerIA(a, suite);
  }
  const fr = ev.target.closest("[data-ia-retirer-file]");
  if (fr) { // this queued message is not sent; back in the field when that one is empty, so typed text is never lost
    const [a] = ia.file.splice(+fr.dataset.iaRetirerFile, 1);
    const c = $("#ia-texte"); if (c && !c.value.trim() && a) c.value = a;
    rendreIA(); return c && c.focus();
  }
  const b = ev.target.closest("[data-ia-arreter], [data-ia-decider], [data-ia-carte], [data-ia-main], [data-ia-modifier], [data-ia-reessayer]"); if (!b) return;
  const d = b.dataset;
  if (d.iaModifier) { // the request back in the field, "Changes:" after it; Send stops the task (its plan refused) and sends it again
    const x = ia.taches.find((y) => y.id === d.iaModifier); if (!x) return;
    if (!ia.visible && $("[data-term-ia]")?.offsetParent) $("[data-term-ia]").click(); // the panel shown beside the terminal
    if ($('[data-term-onglet="ia"]')?.offsetParent) $('[data-term-onglet="ia"]').click(); // phone: the chat's tab
    const c = $("#ia-texte"); if (!c) return;
    ia.modifier = x.id; c.value = x.texte + "\n\n" + t("Changes:") + " "; c.focus(); c.setSelectionRange(c.value.length, c.value.length);
    return toast(t("Write your changes, then Send: the plan is refused and the request goes again with them."), "ok");
  }
  if (d.iaReessayer) { const x = ia.taches.find((y) => y.id === d.iaReessayer); if (x) envoyerIA(x.texte); return; } // the failed request, sent again
  if (d.iaCarte) { etat.apprCible = d.iaCarte; return; } // the link opens For you, where the card is scrolled to
  b.disabled = true;
  if (d.iaMain) {
    if (await action(api("serveurs/" + encodeURIComponent(term.id) + "/taches/" + encodeURIComponent(d.iaMain) + "/main", "POST"))) {
      toast(t("You have the keyboard; the assistant goes on in its own connection."), "ok"); verrouTerminal("");
    }
    await chargerIA(); return term.x && term.x.focus();
  }
  if (d.iaArreter) {
    if (await action(api("serveurs/" + encodeURIComponent(term.id) + "/taches/" + encodeURIComponent(d.iaArreter) + "/arreter", "POST"))) toast(t("Task stopped."), "ok");
    await chargerIA(); return term.x && term.x.focus(); // the keyboard back to the terminal, as after Take over
  }
  // no password yet, or a plan that leaves only Athanor's key: decided on its card; the window the password unlocked
  // decides its own task's plan right here (note 19h03 §3: no code asked again, the terminal stays open)
  const r = await api("hub/approbations").catch(() => ({})), p = ia.plans[d.plan] || {};
  if (r.appareil_requis || (p.seule_cle && d.iaDecider !== "refuser")) { etat.apprCible = d.plan; location.hash = "#approbations"; return; } // the server's plan, outside any project
  if (await deciderApprobation({ id: d.plan, decision: d.iaDecider })) chargerIA(); else b.disabled = false;
});
// the Settings panel: every change shows at once in the terminal; nothing is kept before Save
$("#page").addEventListener("input", (ev) => {
  const c = etat.page === "terminal" && term.essai && ev.target.closest("[data-term-reglage]"); if (!c) return;
  const k = c.dataset.termReglage, v = c.value;
  term.essai[k] = k === "taille" ? parseInt(v, 10) : k === "interligne" ? parseFloat(v) : v;
  const o = c.parentElement.querySelector("output"); if (o) o.textContent = k === "interligne" ? term.essai[k].toFixed(1) : v;
  if (k === "theme") document.querySelectorAll(".term-theme").forEach((l) => l.classList.toggle("actif", l.querySelector("input").checked));
  appliquerReglagesTerminal();
});
$("#page").addEventListener("keydown", (ev) => { if (etat.page === "terminal" && ev.key === "Escape" && ev.target.closest("#term-reglages")) { ev.preventDefault(); reglagesTerminalOuverts(false); } });
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "terminal") return;
  const b = ev.target.closest("[data-term-copier], [data-term-coller], [data-term-deconnecter], [data-term-reconnecter], [data-term-reglages], [data-term-reglages-ok], [data-term-reglages-annuler]"); if (!b) return;
  const d = b.dataset;
  if (d.termReglages !== undefined) return reglagesTerminalOuverts(!term.essai);
  if (d.termReglagesOk !== undefined) { reglagesTerminalOuverts(false, true); return toast(t("Terminal settings saved."), "ok"); }
  if (d.termReglagesAnnuler !== undefined) return reglagesTerminalOuverts(false);
  if (d.termCopier !== undefined) return copierTerminal();
  if (d.termColler !== undefined) {
    return navigator.clipboard.readText().then((s) => { term.x.paste(s); term.x.focus(); }, () => toast(t(MAC ? "The browser refused to paste: use Cmd+V in the terminal." : "The browser refused to paste: use Ctrl+Shift+V in the terminal."), "erreur"));
  }
  if (d.termReconnecter !== undefined) { term.msg = null; term.x.reset(); return connecterTerminal(); }
  const lecteur = term.lecteur; term.lecteur = null; if (lecteur) lecteur.abort();
  await agirTerminal({ fermer: true });
  finTerminal("disconnected");
});

pages.audit = async () => {
  const f = aud.f, qs = new URLSearchParams(Object.entries(f).filter(([, v]) => v)), lignes = [];
  let d, avant = 0;
  for (let i = 0; i < aud.pages; i++) { // the pages already opened with Older stay open across a live refresh
    if (avant) qs.set("avant", avant);
    d = await api("hub/audit?" + qs); if (i === 0) aud.d = d;
    lignes.push(...d.lignes); avant = d.suite; if (!avant) break;
  }
  const lang = document.documentElement.lang || "en", v = aud.verif;
  const choix = (id, val, opts) => `<select id="${id}">${opts.map(([k, lib]) => `<option value="${h(k)}" ${k === val ? "selected" : ""}>${h(lib)}</option>`).join("")}</select>`;
  let jour = "", liste = "";
  for (const l of lignes) {
    const j = new Date(l.t).toLocaleDateString(lang, { weekday: "long", day: "numeric", month: "long", year: "numeric" });
    if (j !== jour) { liste += `${jour ? "</ul>" : ""}<h3 class="aud-jour">${h(j)}</h3><ul class="aud-liste">`; jour = j; }
    liste += ligneAudit(l, lang);
  }
  return `<div class="audit">
    <div class="journal-tools">
      ${choix("aud-mois", f.mois, [["", t("All months")], ...aud.d.mois.map((m) => [m, m])])}
      ${choix("aud-projet", f.projet, [["", t("All projects")], ...aud.d.projets.map((p) => [p, p])])}
      ${choix("aud-type", f.type, [["", t("All types")], ...Object.entries(TYPES_AUDIT).map(([k, lib]) => [k, t(lib)])])}
      <input type="text" id="aud-q" placeholder="${h(t("filter…"))}" value="${h(f.q)}" aria-label="${h(t("filter…"))}">
      <span class="espace"></span>
      <button type="button" class="btn" data-aud-verifier>${t("Check the log")}</button>
    </div>
    <p class="muet petit m0">${t("A technical record, kept as it was written: action codes, and the answers given to the agents in their working language (English). Athanor translates the messages it knows; nothing here is rewritten.")}</p>
    ${v ? v.ok ? `<p class="bloc aud-verif ok">${ic("ok")} ${t("The log is intact: {0} lines checked, none changed, removed or inserted.", [v.lignes])}</p>`
      : `<p class="bloc aud-verif echec">${ic("croix")} ${t("Line {0} of {1} is {2}: the log was touched from that line on.", [v.ligne, v.fichier, t(RAISONS_AUDIT[v.raison] || v.raison)])}</p>` : ""}
    ${liste ? liste + "</ul>" : `<div class="vide">${Object.values(f).some(Boolean) ? t("No line matches these filters.") : t("Nothing in the audit log yet: the modules' requests, the access given or taken and the approvals will be written here.")}</div>`}
    ${avant ? `<p><button type="button" class="btn" data-aud-plus>${t("Older lines")}</button></p>` : ""}
    <p class="muet petit">${t("Each line carries the fingerprint of the one before: a line changed or removed shows at the check. This log is only written by Athanor, never by a page; the pilot's own log is in Log.")}</p>
  </div>`;
};
$("#page").addEventListener("click", async (ev) => {
  if (etat.page !== "audit") return;
  const b = ev.target.closest("[data-aud-verifier], [data-aud-plus]"); if (!b) return;
  if (b.dataset.audPlus !== undefined) { aud.pages++; return rendrePage(); }
  const r = await action(api("hub/audit/verifier", "POST")); if (r) { aud.verif = r; rendrePage(); }
});
$("#page").addEventListener("change", (ev) => {
  const k = etat.page === "audit" && { "aud-mois": "mois", "aud-projet": "projet", "aud-type": "type", "aud-q": "q" }[ev.target.id];
  if (k) { aud.f[k] = ev.target.value.trim(); aud.pages = 1; rendrePage(); }
});

async function rendrePage() {
  // renders overlap (a live refresh of one page, a click to another): only the last one asked is shown
  if (!etat.page || etat.verrouille) return; // locked: no data asked before the password (rendered at unlock)
  const n = ++numeroRendu;
  const p = pages[etat.page] || pages.suivi;
  let html;
  try { html = await p(); } catch (e) { if (e.message === t("Locked")) return; html = `<div class="vide">${h(e.message)}</div>`; }
  if (n !== numeroRendu) return;
  const defils = positionsDefil();
  // the field being typed in keeps its focus and its cursor across a live refresh (e.g. the Team page's search)
  const a = document.activeElement, saisie = a && a.id && $("#page").contains(a) && a.matches("input[type=text], textarea") ? [a.id, a.selectionStart, a.selectionEnd] : null;
  const vueRepli = etat.page + "/" + (etat.page === "reglages" ? etat.ongletReglages : ""); // two tabs of one page: two sets of folds
  const replis = etat.repliRendu === vueRepli ? [...$("#page").querySelectorAll("details.plus-options")].map((x) => x.open) : []; // opened by hand: kept open across a refresh
  garderFocus($("#page"), () => { $("#page").innerHTML = html; }, etat.hashRendu === location.hash); // by rank only when the same view is refreshed
  etat.hashRendu = location.hash;
  $("#page").querySelectorAll("details.plus-options").forEach((x, i) => { if (replis[i]) x.open = true; });
  etat.pageRendue = etat.page; etat.repliRendu = vueRepli;
  if (etat.visite >= 0 && !$("#visite").hidden) { etat.visiteCible = null; placerVoile(); placerBulle(); } // the page rebuilt: the target found again, or the bubble aside
  // text of the Home bar: kept across a live refresh, then handed to the chat or the new project's request
  const barre = $("#accueil-texte"); if (barre) barre.value = etat.accueilTexte || "";
  const pre = etat.preRempli;
  if (pre && pre.page === etat.page) {
    const z = $(pre.page === "chat" ? "#chat-texte" : "#np-demande");
    if (z) { etat.preRempli = null; z.value = pre.texte; z.focus(); }
  } else if (pre && etat.page !== "accueil") etat.preRempli = null; // went elsewhere: the text is not carried to a later visit
  remettreDefil(defils);
  // an approval opened from the bell: its card in view, its first field focused
  const appr = etat.apprCible && (etat.page === "pourvous" || etat.page === "approbations") && document.getElementById("appr-" + etat.apprCible);
  if (appr) { etat.apprCible = null; appr.scrollIntoView({ block: "center" }); appr.querySelector("select, input, button")?.focus({ preventScroll: true }); }
  const champ = saisie && document.getElementById(saisie[0]);
  if (champ) { champ.focus({ preventScroll: true }); champ.setSelectionRange(saisie[1], saisie[2]); }
  suivrePlan();
  proposerTutoriel();
  if (etat.page === "journal") { rendreJournal(); lireJournal(); }
  if (etat.page === "sante") rendreSortie();
  if (etat.page === "terminal") { monterTerminal(); chargerIA(); }
}

// the scroll of each list of the page, kept across a rebuild: same element = same classes, same rank
function cleDefil(el) { return el.tagName + "." + [...el.classList].filter((c) => c !== "ouvert").sort().join("."); }
function positionsDefil() {
  const vus = {}, out = [];
  for (const el of $("#page").querySelectorAll("*")) {
    if (el.scrollHeight <= el.clientHeight && el.scrollWidth <= el.clientWidth) continue;
    const k = cleDefil(el); vus[k] = (vus[k] || 0) + 1;
    if (el.scrollTop || el.scrollLeft) out.push([k, vus[k], el.scrollTop, el.scrollLeft]);
  }
  return out;
}
function remettreDefil(defils) {
  if (!defils.length) return;
  const vus = {}, par = new Map(defils.map((d) => [d[0] + "#" + d[1], d]));
  for (const el of $("#page").querySelectorAll("*")) {
    if (el.scrollHeight <= el.clientHeight && el.scrollWidth <= el.clientWidth) continue;
    const k = cleDefil(el); vus[k] = (vus[k] || 0) + 1;
    const d = par.get(k + "#" + vus[k]); if (d) { el.scrollTop = d[2]; el.scrollLeft = d[3]; }
  }
}
// auto-scroll of the plan: the milestone being built brought into view when it changes (or when switched on);
// its switch shows only when the list scrolls (every milestone in sight: nothing to follow)
function suivrePlan(force) {
  const liste = $("#page .plan:not(.jalons-mini)"); if (!liste) return;
  const b = $('[data-defil="plan"]'); if (b) b.hidden = liste.scrollHeight <= liste.clientHeight + 1;
  const li = liste.querySelector("li.en-cours");
  const cle = li ? li.dataset.jalonCle : "";
  if (!etat.defilAuto.plan || !li || (!force && cle === etat.planSuivi)) { if (!etat.defilAuto.plan) etat.planSuivi = ""; return; }
  etat.planSuivi = cle;
  const z = li.getBoundingClientRect(), c = liste.getBoundingClientRect();
  // at once, never smooth: Overview is rebuilt every 1.5 s, which cut a smooth scroll halfway (the plan stopped short of the milestone)
  liste.scrollTop += (z.top - c.top) - (liste.clientHeight - li.offsetHeight) / 2;
}

addEventListener("resize", () => suivrePlan());
document.addEventListener("click", (ev) => {
  const r = ev.target.closest(".jalon-resume"); if (!r) return;
  const oui = !etat.ouverts.has("jalon-resume"); oui ? etat.ouverts.add("jalon-resume") : etat.ouverts.delete("jalon-resume");
  r.classList.toggle("deplie", oui); r.setAttribute("aria-expanded", String(oui));
});
document.addEventListener("keydown", (ev) => { if ((ev.key === "Enter" || ev.key === " ") && ev.target.closest?.(".jalon-resume")) { ev.preventDefault(); ev.target.click(); } });
async function changerLangue(code) {
  etat.langue = code; appliquerLangue(code);
  await action(api("preferences", "POST", { langue: code }));
  traduireNav(); if (etat.vue) rendreBandeau(etat.vue); if (etat.assistant < 0) rendrePage();
}
async function changerApparence(theme, accent) {
  etat.theme = theme || ""; etat.accent = accent || ""; appliquerTheme(etat.theme, etat.accent);
  await action(api("preferences", "POST", { theme: etat.theme, accent: etat.accent }));
  if (etat.assistant < 0) rendrePage();
}

// Milestones of the plan: a click on the line opens or closes its details; the buttons inside edit the plan.
$("#page").addEventListener("click", async (ev) => {
  const bd = ev.target.closest("[data-defil]");
  if (bd) {
    ev.stopImmediatePropagation();
    const q = bd.dataset.defil; etat.defilAuto[q] = !etat.defilAuto[q]; ecrireDefilAuto(); majBoutonDefil(q);
    if (q === "journal" && etat.defilAuto.journal) { const el = $("#journal"); if (el) el.scrollTop = el.scrollHeight; }
    if (q === "plan") suivrePlan(true);
    return;
  }
  if (ev.target.closest("[data-stats-tous]")) { etat.ouverts.has("stats:tous") ? etat.ouverts.delete("stats:tous") : etat.ouverts.add("stats:tous"); rendrePage(); return; }
  if (ev.target.closest("[data-plan-archives]")) { etat.ouverts.has("plan:archives") ? etat.ouverts.delete("plan:archives") : etat.ouverts.add("plan:archives"); rendrePage(); return; }
  const li = ev.target.closest("li[data-jalon-cle]"), bJ = ev.target.closest("[data-jalon-action]");
  if (bJ) {
    const id = bJ.dataset.jalon, act = bJ.dataset.jalonAction;
    if (act === "retirer" && !(await confirmer(t("Remove milestone {0} from the plan? Its work, if any, stays in the project; the other milestones no longer depend on it.", [id]), { ok: t("Remove"), danger: true }))) return;
    const r = await action(api("plan/jalon", "POST", { id, action: act }));
    if (r) { await rafraichir(); rendrePage(); }
    return;
  }
  if (li && !ev.target.closest("a, button, code")) { const c = li.dataset.jalonCle; etat.ouverts.has(c) ? etat.ouverts.delete(c) : etat.ouverts.add(c); rendrePage(); return; }
  // Team: a sub-agent or a session report opens or closes (text inside stays selectable)
  const ag = ev.target.closest(".appel-ligne, .rapport-tete");
  if (ag && !String(window.getSelection() || "")) { const c = ag.closest("[data-agent-cle]").dataset.agentCle; etat.ouverts.has(c) ? etat.ouverts.delete(c) : etat.ouverts.add(c); rendrePage(); }
});

$("#page").addEventListener("click", async (ev) => {
  const b = ev.target.closest("button, .titre[data-voir], .ev.cliquable, .explorateur div[data-chemin]"); if (!b) return;
  const page = etat.page;
  if (b.dataset.langue) return changerLangue(b.dataset.langue);
  if (b.dataset.theme) return changerApparence(b.dataset.theme, etat.accent);
  if (b.dataset.accent) return changerApparence(etat.theme, b.dataset.accent);
  if (b.id === "app-nom-ok") { // the app's name on the phones (pwa.go), set from the computer too: before the app is added
    const r = await action(api("preferences", "POST", { nom_app: $("#app-nom").value.trim() }));
    if (r) { toast(t("Saved."), "ok"); await rafraichir(); }
    return;
  }
  if (b.dataset.ouvrir) return action(api("ouvrir", "POST", { quoi: b.dataset.ouvrir }));
  if (b.dataset.bureau) return action(api("bureau/" + b.dataset.bureau, "POST")).then(rendrePage);
  if (b.hasAttribute("data-ecran")) return ouvrirEcran();
  if (b.dataset.act === "demarrer") return demarrerPilote(b);
  if (b.dataset.act) { b.disabled = true; await action(api("pilote/" + b.dataset.act, "POST")); return setTimeout(rafraichir, 800); }
  if (b.dataset.installerMode !== undefined) { const r = await action(api("sante/installer", "POST", { mode: b.dataset.installerMode })); if (r) { await rafraichir(); rendrePage(); } return; }
  if (b.hasAttribute("data-installer")) return action(api("sante/installer", "POST"));
  if (b.dataset.modeSysteme) { const r = await action(api("mode-systeme", "POST", { natif: b.dataset.modeSysteme === "natif" })); if (r) { await rafraichir(); rendrePage(); } return; }
  if (b.dataset.gestion) return gererProjet(b.dataset.gestion, b.dataset.nom || etat.projet, b);
  if (b.dataset.gh) return actionGitHub(b.dataset.gh, b);
  if (b.dataset.ag) return actionAgent(b.dataset.ag, b);
  if (b.dataset.pv) return repondreTache(b);
  if (b.dataset.choisirPieces) return $("#" + b.dataset.choisirPieces + "-fichiers").click();
  if (b.dataset.retirerPiece) { const [id, i] = b.dataset.retirerPiece.split("|"); (etat.pieces[id] || []).splice(Number(i), 1); $("#" + id + "-liste").innerHTML = listePieces(id); return; }
  const pageMode = page === "projet" || (page === "nouveau" && etat.npMode) || $("#nm-mode");
  if (b.dataset.max && pageMode) return changerMode({ parallele_max: Number(b.dataset.max) }, b);
  if (b.dataset.typeProjet && pageMode) return changerMode({ automatisation: b.dataset.typeProjet === "auto" }, b);
  if (b.dataset.cadrage !== undefined && pageMode) return changerMode({ cadrage_max: Number(b.dataset.cadrage) }, b);
  if (b.dataset.dureeMax !== undefined && pageMode) return changerMode({ duree_max: Number(b.dataset.dureeMax) }, b);
  if (b.dataset.detailReglage) return detailReglage(b.dataset.detailReglage);
  if (b.dataset.detailMode) return detailMode(b.dataset.detailMode);
  if (page === "nouveau") {
    if (b.dataset.npMode) { etat.npRejoindre = b.dataset.npMode === "rejoindre"; return rendrePage(); }
    if (b.id === "rj-rejoindre") {
      if (b.disabled) return;
      const depot = depotSaisi($("#rj-depot").value);
      if (!depot) { toast(t("Write the repository as OWNER/NAME (e.g. octocat/my-site)."), "erreur"); return; }
      const nom = $("#np-nom").value.trim() || nomDepuisDepot(depot);
      const branche = $("#rj-branche").value.trim() || "main";
      if (!(etat.ghConnexion || {}).connecte) { toast(t("To join a project, connect this computer to GitHub first, once (Settings › Options › GitHub)."), "erreur"); return; }
      b.disabled = true;
      const r = await action(api("projets", "POST", { nom, dossier: $("#np-dossier").value, demande: "", rejoindre: true }));
      b.disabled = false;
      if (r) {
        etat.projet = r.nom; etat.evenements = []; etat.dernierJournal = 0;
        const corps = { action: "lier", mode: "existant", valeur: depot, auto: true, atelier: true, branche, equipe: true };
        b.disabled = true; b.textContent = t("Linking…");
        const rl = await action(api("github", "POST", corps));
        b.disabled = false; b.textContent = t("Join the project");
        if (rl && rl.lie_compte) { if (!(await resultatLierCompte(rl, corps))) return; }
        else toast(t("A window opens: sign in to GitHub there. The project then arrives from the other computers."), "ok");
        etat.npRejoindre = false;
        await rafraichir(); location.hash = "#suivi";
      }
      return;
    }
    if (b.id === "np-creer") {
      if (b.disabled) return;
      const gh = lireChoixGitHub("np", $("#np-nom").value); if (gh === false) return;
      if (gh && !(etat.ghConnexion || {}).connecte) { toast(t("To link a project, connect this computer to GitHub first, once (Settings › Options › GitHub)."), "erreur"); return; }
      b.disabled = true; // one project per click, even on a double-click
      const r = await action(api("projets", "POST", { nom: $("#np-nom").value, dossier: $("#np-dossier").value, demande: $("#np-demande").value }));
      b.disabled = false;
      if (r) {
        etat.projet = r.nom; etat.evenements = []; etat.dernierJournal = 0;
        if ((etat.pieces.np || []).length) await envoyerPieces("np", "demande", r.nom);
        // the settings chosen beside the form, when they differ from the defaults
        const md = etat.npMode; etat.npMode = null;
        const mdModeles = Object.fromEntries(Object.entries((md && md.modeles) || {}).filter(([, v]) => v));
        if (md && (md.parallele || md.eco || md.rapide || md.automatisation || md.cadrage_max || md.duree_max !== -1 || Object.keys(mdModeles).length)) await api("mode", "POST", { parallele: md.parallele, parallele_max: md.parallele_max, eco: md.eco, rapide: md.rapide, automatisation: !!md.automatisation, cadrage_max: md.cadrage_max || 0, duree_max: md.duree_max, modeles: mdModeles }).catch((e) => toast(e.message, "erreur"));
        // the sign-in window opens (the link shows under Manage), or, with this computer connected, linked at once
        if (gh) { const rl = await action(api("github", "POST", gh)); if (rl && rl.lie_compte) await resultatLierCompte(rl, gh); if (rl && rl.cree) toast(t("Private repository created and linked: {0}", [rl.cree]), "ok"); }
        await rafraichir(); location.hash = "#suivi";
      }
      return;
    }
  }
  if (page === "demandes") {
    const carte = b.closest("[data-fichier]");
    // one request / note per click, even on a double-click
    if (b.id === "nd-ajouter" || b.id === "nd-demarrer") { // nd-demarrer (M315): a stopped project takes the request at once
      if (b.disabled) return; b.disabled = true;
      if (etat.ndVite) { // a note along the way: added to the current request, Claude takes it at the next cycle
        const texte = $("#nd-texte").value, avecPieces = (etat.pieces.nd || []).length > 0;
        const r = texte.trim() || !avecPieces ? await action(api("remarque", "POST", { texte })) : true;
        if (r && avecPieces) await envoyerPieces("nd", "demande", etat.projet);
        b.disabled = false; if (r) rendrePage(); return;
      }
      const r = await action(api("demandes", "POST", { titre: $("#nd-titre").value, texte: $("#nd-texte").value }));
      if (r && (etat.pieces.nd || []).length) await envoyerPieces("nd", r.ou === "attente" && r.fichier ? r.fichier : "demande", etat.projet);
      b.disabled = false; if (r) rendrePage();
      if (r && b.id === "nd-demarrer") { await rafraichir(); demarrerPilote(null); }
      return;
    }
    if (b.id === "dm-enregistrer") return action(api("demande", "PUT", { texte: $("#dm-texte").value }));
    if (b.id === "pl-enregistrer") { const r = await action(api("plan", "PUT", { texte: $("#pl-texte").value })); if (r) { await rafraichir(); } return; }
    if (carte && b.hasAttribute("data-monter")) return reordonner(carte.dataset.fichier, -1);
    if (carte && b.hasAttribute("data-descendre")) return reordonner(carte.dataset.fichier, 1);
    if (carte && b.hasAttribute("data-retirer")) { if (await confirmer(t("Remove this request from the queue?"), { ok: t("Remove"), danger: true })) { await action(api("demandes/" + encodeURIComponent(carte.dataset.fichier), "DELETE")); rendrePage(); } return; }
  }
  if (page === "journal" && b.classList.contains("ev")) { const n = Number(b.dataset.n); etat.ouverts.has(n) ? etat.ouverts.delete(n) : etat.ouverts.add(n); if (etat.defilAuto.journal) { etat.defilAuto.journal = false; ecrireDefilAuto(); majBoutonDefil("journal"); } return rendreJournal(); }
  if (page === "sante") {
    if (b.dataset.ongletSante) { etat.ongletSante = b.dataset.ongletSante; return rendrePage(); }
    const ligne = b.closest(".verif"); const id = ligne && ligne.dataset.id;
    if (b.id === "st-tout") { await action(api("sante/verifier", "POST", { id: "tout" })); return rendrePage(); }
    if (b.dataset.supprimerOutil) {
      const n = b.dataset.supprimerOutil;
      if (await choisir(t("Remove {0} from tools/? A project that needs it again downloads it again.", [n]), [{ id: "non", texte: t("Cancel") }, { id: "ok", texte: t("Remove"), danger: true }]) !== "ok") return;
      if (await action(api("sante/outils-inutilises/supprimer", "POST", { nom: n }))) majOutilsInutilises();
      return;
    }
    if (b.id === "st-installer") return action(api("sante/installer", "POST"));
    if (b.id === "st-recompiler") { const r = await action(api("sante/recompiler", "POST")); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; } return rendrePage(); }
    if (b.id === "st-mcp-hub") { const r = await action(api("sante/mcp-hub", "POST")); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; } return rendrePage(); }
    if (b.id === "st-agent-serveurs") { const r = await action(api("sante/agent-serveurs", "POST")); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; } return rendrePage(); }
    if (b.id === "st-coffre") { const r = await action(api("sante/coffre", "POST")); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; } return rendrePage(); }
    if (b.id === "st-barriere") { const r = await action(api("sante/barriere", "POST")); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; } return rendrePage(); }
    if (b.id === "st-libre-btn") { const r = await action(api("sante/libre", "POST", { texte: $("#st-libre").value })); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = null; rendrePage(); } return; }
    if (b.dataset.voir !== undefined) { etat.tacheChoisie = b.dataset.voir; etat.verifChoisie = id; return rendrePage(); }
    if (b.hasAttribute("data-verifier")) { const r = await action(api("sante/verifier", "POST", { id })); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = id; } return rendrePage(); }
    if (b.hasAttribute("data-reparer")) { const r = await action(api("sante/reparer", "POST", { id })); if (r && r.tache) { etat.tacheChoisie = r.tache; etat.verifChoisie = id; } return rendrePage(); }
    if (b.hasAttribute("data-claude")) { const r = await action(api("sante/claude", "POST", { id, complement: $("#st-complement").value })); if (r) { etat.tacheChoisie = r.tache; etat.verifChoisie = id; } return rendrePage(); }
  }
  if (page === "chat") {
    if (b.id === "chat-envoyer") return envoyerChat();
    if (b.id === "chat-info") return aideChat();
    if (b.id === "chat-modele") return $("#modele-menu") ? fermerMenuModele(true) : menuModele();
    if (b.id === "chat-stop") { await action(api("chat/arreter", "POST")); return majChat(true); }
    if (b.id === "chat-nouveau") { if (await confirmer(t("Start a new conversation? Claude forgets this one."), { ok: t("New conversation") })) { await action(api("chat/effacer", "POST")); delete cap.repli.ct; majChat(true); } return; }
    if (b.dataset.chatAgent !== undefined) return ajouterAgentChat(b);
    if (b.dataset.chatMcp !== undefined) return ajouterMCPChat(b);
    if (b.dataset.chatNote !== undefined) { b.disabled = true; await action(api("chat/note", "POST", { index: Number(b.dataset.chatNote) })); return majChat(true); }
    if (b.dataset.chatServeurs !== undefined) { b.disabled = true; await action(api("chat/serveurs", "POST", { index: Number(b.dataset.chatServeurs) })); return majChat(true); }
  }
  if (page === "reglages") {
    if (b.dataset.ongletReglages) { etat.ongletReglages = b.dataset.ongletReglages; return rendrePage(); }
    if (b.dataset.pour) { const i = $("#" + b.dataset.pour); i.value = b.dataset.val; b.parentElement.querySelectorAll("button").forEach((x) => x.classList.toggle("actif", x === b)); if (i.dataset.cle === "CLAUDE_AUTH") majModeConnexion(modeConnexion(i.value)); return; }
    if (b.id === "rg-enregistrer") return action(api("env", "POST", lireEnvFormulaire()));
    if (b.id === "rg-redemarrer") { const r = await action(api("env", "POST", lireEnvFormulaire())); if (r) await action(api("pilote/redemarrer-apres-cycle", "POST")); return; }
  }
  if (page === "reglages") {
    if (b.dataset.gerer) { if (b.dataset.archive) { location.hash = "#archives"; return; } etat.projet = b.dataset.gerer; etat.evenements = []; etat.dernierJournal = 0; await rafraichir(); location.hash = "#projet"; return; }
    if (b.dataset.retirerProjet) { if (await confirmer(t("Remove “{0}” from the list? Its folder stays intact.", [b.dataset.retirerProjet]), { ok: t("Remove from list"), danger: true })) { await action(api("projets/" + encodeURIComponent(b.dataset.retirerProjet), "DELETE")); if (etat.projet === b.dataset.retirerProjet) etat.projet = ""; await rafraichir(); rendrePage(); } return; }
    if (b.id === "op-permissions") return ouvrirPermissions(b);
    if (b.id === "op-guide") { // the wizard, then every tutorial again at the next visit of its part (false: reset, never a reminder)
      const tours = Object.fromEntries((etat.hubModules || []).filter((m) => (m.tutoriel || []).length).map((m) => [m.id, false]));
      await action(api("preferences", "POST", { bienvenue_vue: false, tours })); etat.toursVus = new Set(); if (etat.vue) etat.vue.tours = { ...etat.vue.tours, ...tours };
      etat.assistant = 0; return rendreAssistant();
    }
    if (b.id === "mdp-vider") { // note 01h54: the old password is lost; nothing leaves the vault before this choice
      const nouveau = $("#mdp-nouveau").value;
      if (nouveau.length < 12) { toast(t("At least 12 characters"), "erreur"); $("#mdp-nouveau").focus(); return; }
      const ok = await choisir(t("The keys saved in the vault (API keys, server keys, passwords, variables) will be removed from Athanor: projects and servers that use them will need them again. The old vault file is kept aside, still sealed by the old password. Then the new password protects an empty vault."),
        [{ id: "non", texte: t("Cancel") }, { id: "oui", texte: t("Remove the keys and start from an empty vault"), danger: true }], { titre: t("Start from an empty vault?") });
      if (ok !== "oui") return;
      const r = await action(api("mot-de-passe", "POST", { nouveau, vider_coffre: true }));
      if (r) { toast(t("Lock enabled: the padlock is at the bottom left."), "ok"); rendrePage(); rafraichir(); }
      return;
    }
    if (b.id === "mdp-enregistrer") { const r = await action(api("mot-de-passe", "POST", { ancien: ($("#mdp-ancien") || {}).value || "", nouveau: $("#mdp-nouveau").value })); if (r) { toast(r.defini ? t("Lock enabled: the padlock is at the bottom left.") : t("Lock removed."), "ok"); rendrePage(); rafraichir(); } return; }
  }
});

// an image pasted in the chat's field (a screenshot): attached to the message
$("#page").addEventListener("paste", (ev) => {
  if (!["chat-texte", "accueil-texte"].includes(ev.target.id) || !ev.clipboardData || !ev.clipboardData.files.length) return;
  ev.preventDefault();
  ajouterPieces(ev.target.id === "chat-texte" ? "ct" : "hc", ev.clipboardData.files);
});
$("#page").addEventListener("keydown", (ev) => {
  // on a touch screen, Enter is a new line (the keyboard has no Shift+Enter): the Send button sends
  if (ev.target.id === "chat-texte" && !tactile()) entreeEnvoie(ev, envoyerChat);
});

$("#page").addEventListener("change", (ev) => {
  const i = ev.target;
  if (i.id === "chat-modif") { chat.modif = i.checked; const m = $("#chat-mode"); if (m) m.innerHTML = modeChat(); montrerCapacites("ct"); }
  if (i.id === "chat-internet") { chat.internet = i.checked; try { localStorage.setItem("chatInternet", i.checked ? "1" : "0"); } catch (e) { /* this device only */ } const m = $("#chat-mode"); if (m) m.innerHTML = modeChat(); montrerCapacites("ct"); }
  if (i.dataset.quotaSeuil || i.dataset.quotaAction) {
    const cle = i.dataset.quotaSeuil || i.dataset.quotaAction, bloc = i.closest(".quota-arret");
    const seuil = Number((bloc.querySelector("[data-quota-seuil]") || {}).value || 0);
    const choix = bloc.querySelector("[data-quota-action]");
    const quoi = choix ? choix.value : ((etat.vue && etat.vue.quota_arret || {})[cle] || {}).action || "apres";
    action_quota(cle, seuil, quoi, bloc.dataset.quotaCx);
  }
  if (i.dataset.cxActif) changerConnexion({ action: "modifier", id: i.dataset.cxActif, actif: i.checked }, i);
  if (i.dataset.cxNom) changerConnexion({ action: "modifier", id: i.dataset.cxNom, nom: i.value });
  if (i.dataset.cxSecret && i.value.trim()) changerConnexion({ action: "modifier", id: i.dataset.cxSecret, secret: i.value.trim() }, i);
  if (i.matches("[data-limite-seuil], [data-limite-action]")) return changerLimite(i);
  if (i.dataset.qi || i.dataset.qiCle) return changerIntelligent(i);
  if (i.dataset.cxBudget) {
    const v = i.value.trim() === "" ? 0 : Number(i.value.replace(",", ".").replace(/[$\s]/g, ""));
    if (v >= 0) changerConnexion({ action: "modifier", id: i.dataset.cxBudget, budget: v }, i);
    else { toast(t("An amount in dollars, or empty for none."), "erreur"); i.value = i.defaultValue; }
  }
  if (i.dataset.rpEnv !== undefined) changerEnvProjet(i);
  if (i.dataset.filtre) { etat.filtres[i.dataset.filtre] = i.checked; rendreJournal(); }
  if (i.id === "rg-secrets") { etat.envSecrets = i.checked; rendrePage(); }
  if (i.type === "checkbox" && i.dataset.cle) i.nextElementSibling.textContent = i.checked ? t("enabled") : t("disabled");
  if (etat.page === "reglages" && i.hasAttribute("data-option")) enregistrerOptions();
  if (etat.page === "reglages" && /^perm-(assistant|missions)$/.test(i.id)) changerPermissionsUsage(i);
  if (i.closest("#rp-liste")) changerReglageProjet(i);
  if (i.id === "op-verrou-auto") verrouAuto(i);
  if (i.id === "op-sans-rappels") rappelsNatif(i.checked).then((ok) => { if (!ok) i.checked = !i.checked; });
  if (i.hasAttribute("data-gh-coauteur")) action(api("github", "POST", Object.assign({ action: "identite" }, lireAuteur()))).then((r) => { if (!r) i.checked = !i.checked; });
  if (i.id === "gh-auteur-email") { const a = $("#gh-auteur-autre"); a.hidden = i.value !== ""; if (!a.hidden) a.focus(); }
  if (i.hasAttribute("data-gh-auto")) action(api("github", "POST", { action: "auto", auto: i.checked })).then((r) => { if (!r) i.checked = !i.checked; });
  if (i.hasAttribute("data-gh-atelier")) action(api("github", "POST", { action: "atelier", atelier: i.checked })).then((r) => { if (!r) i.checked = !i.checked; });
  if (i.id === "md-parallele" || i.id === "md-eco" || i.id === "md-rapide") changerMode({}, i); // the switches add up
  if (i.dataset.modeleProjet) changerMode({ modeles: { [i.dataset.modeleProjet]: i.value } }, i); // "": back to Settings
  // the framing time box typed by hand (10 to 240 min) and the work time limit (1 to 87600 h), checked by the
  // server, saved when the field is left
  const entre = (min, max) => i.value !== "" && Number.isFinite(Number(i.value)) && Math.round(Number(i.value)) >= min && Math.round(Number(i.value)) <= max;
  if (i.id === "md-cadrage" && i.value !== "") { if (entre(10, 240)) changerMode({ cadrage_max: Math.round(Number(i.value)) }); else toast(t("The framing time box is between 10 and 240 minutes."), "erreur"); }
  if (i.id === "md-duree-max" && i.value !== "") { if (entre(1, 87600)) changerMode({ duree_max: Math.round(Number(i.value)) }); else toast(t("The work time limit is between 1 and 87600 hours, or unlimited."), "erreur"); }
});
// attached files: chosen with the button or dropped on a form's zone; a file dropped elsewhere is ignored
// (otherwise the window would open it in place of the application)
window.addEventListener("dragover", (ev) => {
  if (!fichiersGlisses(ev)) return;
  const z = ev.target.closest && ev.target.closest("[data-pieces]");
  document.querySelectorAll("[data-pieces].survol").forEach((x) => x !== z && x.classList.remove("survol"));
  if (z) z.classList.add("survol");
  ev.dataTransfer.dropEffect = z ? "copy" : "none";
});
window.addEventListener("dragleave", (ev) => { if (!ev.relatedTarget) document.querySelectorAll("[data-pieces].survol").forEach((x) => x.classList.remove("survol")); });
window.addEventListener("drop", (ev) => {
  if (!fichiersGlisses(ev)) return;
  document.querySelectorAll("[data-pieces].survol").forEach((x) => x.classList.remove("survol"));
  const z = ev.target.closest && ev.target.closest("[data-pieces]");
  if (z && z.dataset.pieces === "hc") { // a folder dropped on the home conversation is pointed, its files never sent
    const entrees = [...ev.dataTransfer.items].map((i) => i.webkitGetAsEntry && i.webkitGetAsEntry());
    const dossier = entrees.find((e) => e && e.isDirectory);
    const fichiers = [...ev.dataTransfer.files].filter((f, i) => !(entrees[i] && entrees[i].isDirectory));
    if (fichiers.length) ajouterPieces("hc", fichiers);
    if (dossier) ajouterDossierHub(dossier.name);
    return;
  }
  if (z && ev.dataTransfer.files.length) ajouterPieces(z.dataset.pieces, ev.dataTransfer.files);
});
$("#page").addEventListener("change", (ev) => {
  const i = ev.target;
  if (i.type === "file" && i.id.endsWith("-fichiers")) { ajouterPieces(i.id.slice(0, -"-fichiers".length), i.files); i.value = ""; }
});
// the sub-agent being written keeps its fields if the page is drawn again
// links in Claude's texts (For you page) open in the default browser
$("#page").addEventListener("click", (ev) => {
  const a = ev.target.closest("a[data-lien]"); if (!a) return;
  ev.preventDefault();
  action(api("lien", "POST", { url: a.dataset.lien }));
});
// answers being written on the For you page survive the page being drawn again
$("#page").addEventListener("input", (ev) => {
  const d = ev.target.dataset;
  if (d.pvTexte) brouillonTache(d.pvTexte).texte = ev.target.value;
  if (d.pvSecret) { const [id, nom] = d.pvSecret.split("|"); brouillonTache(id).secrets[nom] = ev.target.value; }
});
const CHAMPS_AGENT = { "ag-nom": "nom", "ag-description": "description", "ag-consignes": "consignes", "ag-modele": "modele", "ag-lecture": "lecture_seule" };
for (const genre of ["input", "change"]) $("#page").addEventListener(genre, (ev) => {
  const c = CHAMPS_AGENT[ev.target.id];
  if (c && etat.agForm) etat.agForm[c] = ev.target.type === "checkbox" ? ev.target.checked : ev.target.value;
});
$("#page").addEventListener("input", (ev) => {
  if (ev.target.id === "jr-recherche") { etat.recherche = ev.target.value; rendreJournal(); }
  if (ev.target.id === "ag-recherche") { etat.agRecherche = ev.target.value; filtrerAgents(); }
  if (ev.target.id === "np-nom" && $("#np-gh-nom")) $("#np-gh-nom").placeholder = nomDepot(ev.target.value);
  if (ev.target.id === "np-nom" && !etat.npRejoindre && $("#np-dossier").value === (etat.npDossierAuto || "")) $("#np-dossier").value = etat.npDossierAuto = dossierNeuf(ev.target.value);
  // typing a repository picks its option
  const m = /^(np|gh)-gh-(nom|depot)$/.exec(ev.target.id);
  if (m) { const r = document.querySelector(`input[name=${m[1]}-gh][value=${m[2] === "nom" ? "creer" : "existant"}]`); if (r) r.checked = true; }
});

// --- lock
// exigerNouveauMdp: the password that unlocked is shorter than 12 characters (2.x accepted 4): a new one at once,
// typed twice; the only other way out locks Athanor again. ancien: the password just typed ("" after a reload: asked).
let nouveauMdpOuvert = false;
async function exigerNouveauMdp(ancien) {
  if (nouveauMdpOuvert) return;
  nouveauMdpOuvert = true;
  const o = { mdp: true, titre: t("Choose a new password"), ok: t("Continue"), annuler: t("Lock") };
  const verrouiller = async () => { await api("verrouiller", "POST").catch(() => {}); etat.verrouille = true; afficherVerrou(); };
  try {
    for (;;) {
      if (!ancien) {
        ancien = await confirmer(t("Your password is shorter than 12 characters, the minimum since Athanor 3.0. Type it once more, then choose a new one."), o);
        if (ancien === false) return verrouiller();
      }
      const nouveau = await confirmer(t("Your password is shorter than 12 characters, the minimum since Athanor 3.0: it now also protects the keys of the vault. Choose a new one, 12 characters or more."), o);
      if (nouveau === false) return verrouiller();
      if (nouveau.length < 12) { toast(t("At least 12 characters"), "erreur"); continue; }
      const encore = await confirmer(t("Type the new password again."), { ...o, ok: t("Save the new password") });
      if (encore === false) return verrouiller();
      if (encore !== nouveau) { toast(t("The two passwords are different."), "erreur"); continue; }
      try {
        await api("mot-de-passe", "POST", { ancien, nouveau });
        toast(t("Password changed."), "ok"); rafraichir(); return;
      } catch (e) { toast(e.message, "erreur"); if ((e.data || {}).erreur_key === "Wrong current password") ancien = ""; }
    }
  } finally { nouveauMdpOuvert = false; }
}
function afficherVerrou() {
  const v = $("#verrou"); v.hidden = !etat.verrouille; v.classList.remove("ouvre");
  if (etat.verrouille) { const e = (etat.vue && etat.vue.etat) || {}; $("#verrou-etat").classList.toggle("travail", !!(etat.vue && (etat.vue.actif || etat.vue.tache_active))); $("#verrou-etat").textContent = etat.vue && etat.vue.actif ? t("Claude keeps working{0}.", [e.cycle ? " (" + t("cycle {0}", [e.cycle]) + ")" : ""]) : etat.vue && etat.vue.tache_active ? t("A server task keeps working.") : t("The pilot is stopped."); setTimeout(() => $("#verrou-mdp").focus(), 50); }
}
// phone: the on-screen keyboard never hides the password field (without visualViewport the lock screen simply scrolls)
if (window.visualViewport) visualViewport.addEventListener("resize", () => {
  const v = $("#verrou"); if (v.hidden) return;
  v.style.setProperty("--clavier", Math.max(0, Math.round(innerHeight - visualViewport.height - visualViewport.offsetTop)) + "px");
  if (document.activeElement === $("#verrou-mdp")) $("#verrou-mdp").scrollIntoView({ block: "nearest" });
});
$("#verrou-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const v = $("#verrou");
  try {
    const mdp = $("#verrou-mdp").value, r = await api("deverrouiller", "POST", { mot_de_passe: mdp }); etat.verrouille = false; $("#verrou-mdp").value = ""; $("#verrou-erreur").textContent = "";
    // scene on: the padlock opens and the glow spreads while the home page loads underneath, then the lock goes
    if ("scene" in document.documentElement.dataset) { v.classList.add("ouvre"); setTimeout(() => { if (!etat.verrouille) afficherVerrou(); }, 600); } else afficherVerrou();
    rafraichir(); rendrePage(); chargerMenu();
    if (r && r.changer_mdp) exigerNouveauMdp(mdp);
  } catch (e) {
    $("#verrou-erreur").textContent = e.message;
    v.classList.remove("secousse"); void v.offsetWidth; v.classList.add("secousse"); // a short shake, the scene goes on
    $("#verrou-mdp").select();
  }
});
// the time left before the window locks itself, discreet under the padlock (-1: no timer)
function afficherResteVerrou(s) {
  const e = $("#verrou-reste"); e.hidden = !(s >= 0);
  if (s >= 0) e.textContent = t("Locks in {0}", [s >= 5400 ? Math.round(s / 3600) + " h" : Math.max(1, Math.ceil(s / 60)) + " min"]);
}
// only the owner's own actions restart the delay (never the refresh loop), sent at most every 20 seconds
let activiteLe = 0;
for (const n of ["pointerdown", "keydown", "wheel", "touchstart"]) addEventListener(n, () => {
  const v = etat.vue || {};
  if (etat.verrouille || v.distant || !(v.verrou_dans >= 0) || Date.now() - activiteLe < 20000) return;
  activiteLe = Date.now();
  api("activite", "POST").then((r) => afficherResteVerrou(r.verrou_dans)).catch(() => {});
}, { capture: true, passive: true });
$("#btn-verrou").addEventListener("click", async () => { await action(api("verrouiller", "POST")); etat.verrouille = true; afficherVerrou(); });
$("#btn-urgence").addEventListener("click", async () => {
  if (!(await confirmer(t("Emergency stop? Every pilot stops now (the current cycle is cut), every hub session is revoked, the pending approvals are refused, the “never ask again” rules are removed and the vault is locked. To resume: unlock Athanor, then Start each project."), { ok: t("Emergency stop"), danger: true }))) return;
  const r = await action(api("hub/urgence", "POST", {}));
  if (r && r.resultat && r.resultat.verrouille) { etat.verrouille = true; afficherVerrou(); }
  rafraichir();
});

// --- refresh loop
async function rafraichir(sansHub) {
  if (etat.nonAppaire) return; // a device the computer removed: nothing more to ask
  const depart = etat.rafraichiLe = Date.now();
  try {
    const demande = etat.projet;
    const v = await fetch("api/etat" + (demande ? "?p=" + encodeURIComponent(demande) : ""), { headers: { "X-Athanor": CSRF } }).then((r) => r.json()).catch((e) => { throw Object.assign(e, { coupure: true }); });
    if (v.erreur_key === "Request refused (origin)") return rechargerApresRedemarrage(); // the notice of the cut stays until then
    etat.echecs = 0;
    if (etat.coupe) { etat.coupe = false; $("#coupure").hidden = true; rendrePage(); chargerMenu(); } // Athanor answers again: the page resumes by itself
    if (v.erreur_key === "Not paired") return afficherNonAppaire();
    if (etat.projet !== demande) return; // another project chosen meanwhile: this answer is stale, the choice refreshes again
    etat.vue = v;
    majAppairages(v); // a pairing waiting for the owner's Allow (the window only)
    document.body.classList.toggle("distant", !!v.distant);
    for (const n of ["assistant", "missions"]) document.body.classList.toggle("peut-" + n, !!(v.permis_distance || {})[n]);
    if (!v.distant && v.dernier_appareil !== etat.dernierAppareil) {
      if (etat.dernierAppareil !== undefined && v.dernier_appareil) toast(t("New device paired: {0}", [v.dernier_appareil.split("|").slice(1).join("|")]), "ok");
      etat.dernierAppareil = v.dernier_appareil;
    }
    marquerDistance(v);
    // a language changed elsewhere (another window, a device, the TUI): the page too, not only the menu (never at start: B2)
    // a read that left before the page's last change was saved is older than the page: it must not put the old language or theme back, nor reopen the welcome
    const perime = depart <= (etat.ecritLe || 0);
    if (!perime && v.langue && v.langue !== etat.langue) { const avant = etat.langue; etat.langue = v.langue; appliquerLangue(v.langue); traduireNav(); if (avant && etat.page && etat.assistant < 0) rendrePage(); }
    if (!perime && ((v.theme || "") !== etat.theme || (v.accent || "") !== etat.accent)) { etat.theme = v.theme || ""; etat.accent = v.accent || ""; appliquerTheme(etat.theme, etat.accent); }
    if (!perime && !v.verrouille && v.bienvenue && !v.distant && etat.assistant < 0) { etat.assistant = 0; rendreAssistant(); }
    if (v.verrouille !== etat.verrouille) { etat.verrouille = v.verrouille; afficherVerrou(); if (!v.verrouille) { rendrePage(); chargerMenu(); } }
    if (!perime && v.changer_mdp && !v.verrouille) exigerNouveauMdp(""); // a read from before the change must not ask again
    rendreBandeau(v);
    afficherResteVerrou(v.verrou_dans);
    if (etat.visite >= 0 && !$("#visite").hidden) { placerVoile(); placerBulle(); }
    annoncerFins(v);
    if (!v.verrouille) {
      if (etat.page === "journal") lireJournal();
      // the Team page follows live, except while text is selected in it (a brief, a report)
      if (!String(window.getSelection() || "") && ((etat.page === "equipe" && !etat.agForm) || (etat.page === "suivi" && !document.activeElement.matches("input, textarea, select")))) rendrePage();
      if (etat.page === "missions" && !String(window.getSelection() || "")) suivreMissions();
      // /api/hub every other tick (every tick on Projects): the bell's alerts; Projects and Home are rebuilt only
      // when a module's tile or an element changed (the card or the bar under the keyboard keeps its focus)
      if (!sansHub && (etat.page === "global" || ++etat.hubTic % 2 === 0 || !etat.hub)) {
        const d = await api("hub").catch(() => null);
        if (d) {
          const cloche = (x) => JSON.stringify([(x || {}).alertes, (x || {}).ignorees]), change = cloche(d) !== cloche(etat.hub);
          etat.hub = d; etat.hubLu = Date.now(); proposerTutoriel(); // the first /api/hub of a visit: the page's tour may wait for it
          const sig = JSON.stringify([d.modules || [], d.elements || []]);
          if (etat.page === "global" ? sig !== etat.globalSig : etat.page === "accueil" ? sig !== etat.hubSig : etat.page === "telephone" && sig !== etat.telSig) rendrePage();
          if (change) rendreBandeau(v);
        }
      }
      if (etat.page === "chat") majChat(false);
      if (etat.page === "accueil") majHubChat(false);
      // the update's progress, in place (Settings › Options)
      const blocMaj = document.getElementById("bloc-version");
      if (blocMaj && etat.optionsVue) {
        const sig = JSON.stringify(v.maj || {});
        if (sig !== etat.majSig) { etat.majSig = sig; blocMaj.innerHTML = `<h2>${t("Version")}</h2>${rendreBlocMaj(etat.optionsVue)}`; }
      }
      annoncerTaches(v);
    }
    etat.majRedemarre = !!(v.maj && v.maj.en_cours === "redemarrage");
  } catch (e) {
    // server briefly unreachable; after an update, the new version opens its own window
    // two refreshes in a row without an answer (3 s): said once in the page, until Athanor answers again (M313b3)
    if (e.coupure && !etat.majRedemarre && (etat.echecs = (etat.echecs || 0) + 1) === 2) {
      etat.coupe = true; const el = $("#coupure");
      el.textContent = document.body.classList.contains("distant")
        ? t("Athanor no longer answers: its computer is off or asleep, or Athanor is stopped there. This page resumes by itself as soon as it answers.")
        : t("Athanor is stopped on this computer. Start it again from its shortcut: it opens a new window, and you can close this one.");
      el.hidden = false;
    }
    if (etat.majRedemarre && !etat.majAnnonce) { etat.majAnnonce = true; toast(t("Athanor restarts in a new window: you can close this one.")); try { window.close(); } catch (x) { /* not ours to close */ } }
  }
}

// the open page's live follow-up, in a loop of its own: a slow /api/etat, journal or /api/hub (many projects,
// servers) held it back for seconds, and a check, the tunnel or a server task seemed frozen until the page was left
async function suivrePage() {
  if (etat.page === "distance") await majDistance();
  if (etat.page === "athanors" && ++mesa.tic % 2 === 0) await majMesAthanor();
  // after "Connect to GitHub": the window is the user's; the blocks follow until the connection is there
  if (etat.ghConnexionSuivi && Date.now() < etat.ghConnexionSuivi) {
    const c = await majConnexionGH();
    if (c && c.connecte) {
      etat.ghConnexionSuivi = 0; toast(t("Connected to GitHub as {0}.", [c.login]), "ok");
      if (etat.page === "projet") majGitHub();
      // the new project's page keeps what was typed: only its notices change
      document.querySelectorAll("[data-avis-connexion]").forEach((x) => { x.className = "ok petit"; x.innerHTML = ic("ok") + " " + t("Connected as {0}", [h(c.login)]); });
      const rj = $("#rj-rejoindre"); if (rj) rj.disabled = false;
    }
  }
  if (etat.ghAccesSuivi && Date.now() < etat.ghAccesSuivi) {
    const c = await majConnexionGH();
    if (c && c.acces_garde) { etat.ghAccesSuivi = 0; toast(t("This computer now creates your repositories without a window."), "ok"); }
  }
  if ((etat.page === "serveurs" || etat.page === "serveur") && ++etat.srvEtatTic % 3 === 0) await majEtatServeurs();
  if (etat.page === "serveur" && srv.tachesSig && !document.activeElement.matches("input, textarea, select") && ++etat.srvTic % 2 === 0) { // a task's states, live
    const r = await api("serveurs/" + encodeURIComponent(srv.id || "") + "/taches").catch(() => null);
    if (r && JSON.stringify(r) !== srv.tachesSig) rendrePage();
  }
  if ((etat.page === "pourvous" || etat.page === "approbations") && !document.activeElement.matches("input, textarea, select") && ++etat.pvTic % 4 === 0) {
    const [r, ap] = await Promise.all([etat.page === "pourvous" ? api("pourvous").catch(() => null) : null, api("hub/approbations").catch(() => null)]); // M310d: the Approvals page follows its accords too
    if ((r && JSON.stringify(r.taches || []) !== etat.pvSignature) || (ap && signatureAppr(ap) !== etat.apprSignature)) rendrePage();
  }
  // the checks and the output update in place: the page itself is never rebuilt under the user's typing
  if (etat.page === "sante" && (document.querySelector(".verif.v-en_cours") || etat.tacheChoisie)) await majSante();
  // Requests, Deployment, a mission, Manage: rebuilt when their data changed (a request taken, a milestone, a deployment,
  // the pilot stopped), never under the owner's typing nor over a field changed and not saved yet
  const s = etat.suivi;
  if (s && s.page === etat.page && ++etat.suiviTic % 2 === 0 && !document.activeElement.matches("input, textarea, select") && !document.querySelector(".modale") && !String(window.getSelection() || "")
    && ![...$("#page").querySelectorAll("input, textarea")].some((x) => (x.type === "radio" || x.type === "checkbox" ? x.checked !== x.defaultChecked : x.value !== x.defaultValue))) {
    const d = await api(s.chemin).catch(() => null);
    if (d && etat.suivi === s && JSON.stringify(d) !== s.sig) rendrePage();
  }
}
// suivreDonnees: a page's data, kept with the address it came from for suivrePage's live follow-up
function suivreDonnees(chemin, d) { etat.suivi = { page: etat.page, chemin, sig: JSON.stringify(d) }; return d; }

(async () => {
  // a notification's page (3.3.6): its project chosen before anything shows, the address left clean
  const projetLien = new URLSearchParams(location.search).get("projet");
  if (projetLien) { history.replaceState(null, "", location.pathname + location.hash); etat.projet = projetLien; await api("projets/choisir", "POST", { nom: projetLien }).catch(() => {}); }
  await rafraichir();
  const v = etat.vue || {};
  if (!location.hash && v.distant && TEL.matches) history.replaceState(null, "", "#telephone"); // a paired phone opens on My projects
  etat.langue = v.langue || "en"; appliquerLangue(etat.langue); traduireNav();
  await chargerMenu();
  if (location.hash === "#bienvenue") location.hash = "#suivi";
  naviguer();
  // a paired device keeps the page shown when Athanor is out of reach (sw.js), instead of Cloudflare's error
  if (v.distant && !RELAIS && "serviceWorker" in navigator) navigator.serviceWorker.register("sw.js", { scope: "./" }).catch(() => {});
  if (RELAIS) bandeauRelais(v);
  // a hidden page (another tab, a minimized window) asks every 15 s instead of 1.5 s; a tick never overlaps the last
  setInterval(async () => {
    if (etat.rafraichit || (document.hidden && Date.now() - etat.rafraichiLe < 15000)) return;
    etat.rafraichit = true;
    try { await rafraichir(); } finally { etat.rafraichit = false; }
  }, 1500);
  setInterval(async () => {
    if (etat.suitPage || document.hidden || etat.verrouille || etat.coupe || etat.nonAppaire) return;
    etat.suitPage = true;
    try { await suivrePage(); } catch (e) { /* Athanor out of reach: the shared refresh says it */ } finally { etat.suitPage = false; }
  }, 1500);
  document.addEventListener("visibilitychange", () => { if (!document.hidden && !etat.rafraichit) rafraichir(); });
})();
