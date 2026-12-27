# Reference: settings, commands, folders

<sub>Part of the [Athanor Hub README](../README.md) · [Français](REFERENCE.fr.md)</sub>

Here, *Claude* means the AI at work: Claude Code, running on Claude or on the AI chosen in *Settings → AI → AI connections* (see *Other AIs* under [Configuration](#configuration)).

## macOS in detail

**What *Install everything* puts on the Mac**, through the official installers only: [Homebrew](https://brew.sh) if it is missing (its own installer asks for your password and Enter); seven command-line tools through Homebrew: `git`, `jq`, `ripgrep`, `node`, `imagemagick`, `ffmpeg`, `gh`; Claude Code (Anthropic's installer, into `~/.local/bin`, with one line in `~/.zshrc`); RTK, which shortens command output to save tokens, into Athanor's folder. Nothing with a window, nothing that starts by itself. The sandbox is macOS's own (Seatbelt): only checked. Everything is written to `logs/install-mac.log` in Athanor's folder.

**Its window is its own**, the Mac's web engine (WebKit) inside Athanor: no browser opens. **While it runs**, Athanor has its icon in the Dock and a flame near the clock (the menu bar); both show the pilots at work and open the window again. The red button hides the window: Athanor goes on. **Quit** (⌘Q, or the Dock icon's menu) with pilots running offers to keep Athanor in the menu bar (the Dock icon goes, the pilots go on, the flame stays) or to stop them and quit; *Quit* from the flame quits, the pilots going on or not, as you choose. The Mac stays awake while a pilot runs (`caffeinate`; a closed MacBook still sleeps, unless it is plugged in with an external screen).

Claude works in Seatbelt, the sandbox built into macOS (the same one Claude Code uses): it only writes in the project. The MCP servers have a Seatbelt cage of their own. Unreal, Blender, Roblox Studio, Xcode and the Android SDK are found in their usual places and Claude runs them directly; Windows programs and Docker through `tool` are Windows and Linux only. On the Mac, the programs Claude opens show on your screen (there is no separate desktop as on Windows).


## What an update keeps

Your token, settings, projects, `logs/` and `tools/` are never touched by an update. An installation made before 2.26 (a folder with `Athanor.exe`, `template/` and `athanor-config.json` side by side) stays where it is: put the new executable in it, or use the button. An update also cleans such a folder up: the files of the older versions that no version uses any more (`commands/`, the bash and Python scripts of `system/`, `docs/`, the README…) go when they are exactly as shipped; one you changed is moved into `logs/ancien-kit/<date>/`, and `logs/nettoyage-<date>.txt` lists what went. Nothing else of the folder is touched.

## Configuration

Everything is editable in the app (*Settings*, in six categories: *General*, *AI*, *Pilots*, *Security*, *This computer*, *Integrations*), or in `.env` ([`.env.example`](../.env.example) documents every key). The keys below are in *Settings → AI*: *AI connections* (the connections, Claude's and other AIs', each API key's budget, the quota limits, the smart quota) and *Models* (every `…_MODEL` key and `EFFORT`); in *Settings → Pilots*: *How the pilot works* (`CLOSE_AFTER_MILESTONE`, `RELAY_CONTEXT_K`, `MAX_HOURS`, `CYCLE_MAX_MIN`, `IDLE_MAX_MIN`, `FRAMING_MAX_MIN`, `RTK`, `PONYTAIL`) and *Advanced* (`LANGUAGE`, `TZ`, `QUOTA_WAIT_MIN` and any other key of `.env`, such as the tool paths); and in *Settings → This computer → Sleep*: `KEEP_AWAKE`. An "i" next to a setting explains what a lower or a higher value changes. The framing time box (`FRAMING_MAX_MIN`) can also be set project by project: *Manage → Working mode → Longest framing* (25, 45, 60 or 90 minutes, or a time of your own from 10 to 240 minutes in the "Other" box; "Like Settings" takes the shared value).

| Key | Role |
|---|---|
| `CLAUDE_AUTH` | how Athanor connects to Claude: `subscription` (default: the token below, your plan's quota) or `api` (an API key, each run billed to the API account) |
| `CLAUDE_CODE_OAUTH_TOKEN` | token of your subscription (`claude setup-token`), never shared |
| `ANTHROPIC_API_KEY` | API key (`api` mode), created on console.anthropic.com › API keys, never shared |
| `API_BUDGET_USD` | a key set in a terminal only (`athanor configure`): the most to spend, in dollars; empty = no limit. In the app, each key has its own budget (*AI connections*), and this one is handed to the keys that have none |
| `API_SPENT_USD` | the same: what is spent already when you save it (the count goes on from it) |
| `MODEL` / `FALLBACK_MODEL` / `SUBAGENT_MODEL` | lead model, model used while the lead's quota is exhausted, sub-agents model (`auto`: chosen by the lead for each call) |
| `CHEAP_MODEL` | *Small tasks*: model of the `executor` sub-agent (default `haiku`) |
| `FRAMING_MODEL` / `WORKER_MODEL` | model of the framing cycle (empty = `MODEL`), model of the parallel workers (default `sonnet`, empty = `MODEL`) |
| `FRAMING_MAX_MIN` | time box of the framing, in minutes (default 25) |
| `RELAY_CONTEXT_K` | context, in thousands of tokens, past which a fresh session takes over the milestone (default 200, 0 = never; `auto`: chosen for each project at each cycle from its own finished milestones, between 110 and 300, and shown in its *Usage*); with another AI, never past three quarters of the max context of the model at work (*Models* of its connection), none under about 54K |
| `EFFORT` | reasoning effort, `low` to `max` |
| `LANGUAGE` | language Claude works and documents in (set by the app) |
| `MAX_HOURS` | work time limit, in hours: only the time the pilot works counts (not its waits, nor the time it is stopped); 0 = unlimited, the default, the pilot stopping by itself at the delivery; a project can have its own: *Manage → Working mode* |
| `QUOTA_WAIT_MIN` | wait when the quota reset time cannot be read |
| `IDLE_MAX_MIN`, `CYCLE_MAX_MIN`, `CLOSE_AFTER_MILESTONE` | cycle watchdog, closing after its milestones (`0`: never closed by the pilot, one milestone per cycle) |
| `KEEP_AWAKE` | the PC stays awake while a pilot runs: `1` (default; the screen too for Roblox Studio and Unreal, switched back on if it is found off), `screen` (the screen always), `0` (off) |
| `RTK`, `TZ` | command output compression, time zone of the logs (empty = the system's) |
| `PONYTAIL` | Ponytail's rules for the cycles that build: `1` (default), `0` (off) |
| `UE_DIR`, `BLENDER_EXE`, `ANDROID_SDK_DIR`, `ANDROID_JDK_DIR` | tool paths when auto-detection misses them (optional, absent by default) |

When a Claude subscription's quota is exhausted for every model, the pilot waits for it to reopen and resumes on its own; those waits are the orange bands of the Overview's *Progress*.

**Permissions.** *Settings → Security → Permissions* sets the default mode of two uses: the *SSH and SFTP assistant* (“The assistant beside a server's terminal and files, on every server without a mode of its own.”) and *Projects* (“Every project without a mode of its own, on its servers.”); a server and a project can still choose their own (a project in *Manage → Permissions*). The four modes are those of [a project's deployment](SERVERS.md#a-projects-deployment); *Manual* by default, and *Ignore permissions* only from Athanor's window, with its password.

**Subscription or API key.** *Settings → AI → AI connections*: each connection is a Claude subscription (its token), a Claude API key, or another AI service (see *Other AIs* below). Only the one in use reaches Claude Code (with both, Claude Code would bill the key). With an API key or another AI, the plugins and connectors of a claude.ai account (Gmail, Drive… added in the Claude app) do not work; the Skills, the MCP servers and every extension of Athanor work the same. *Setup & health* checks the key, and *Overview* shows the **API spend** in place of the subscription quota: what Claude Code reported for each run (list price) since the count started, on the key in use, against that key's own budget when it has one (*AI connections*: spent, left). An **automatic stop** in dollars (*Overview → API spend → Auto stop*, say at 80 $) stops the pilot after the cycle that reaches it: the cost of a cycle is known at its end, so it stops around that amount, never in the middle of a cycle. Once the budget is spent, or when the API says the account has no credit left, the pilot waits instead of failing cycle after cycle. *Count again from now* (credit added), a higher budget or another key, and it resumes at once. A first budget starts the count again; a budget raised later keeps it. In a terminal: `athanor spend [zero]`.

**A new connection, at once.** The pilot reads the connection again at each cycle and every few seconds of its waits: a token or a key saved in *Settings* while it waits for a quota, a connection problem, the budget or the credit (another account, a key with credit left) is used at once, the wait cut short. The fallback model and the workers' pause of the old account are let go.

**Several connections.** *Settings → AI → AI connections* lists them in their order of priority, each with a name, its kind (subscription, API key or AI service) and a switch; ↑ and ↓ change the order, *Change the key* puts a renewed token or another key in place. With several subscriptions, *Overview* shows each one's own quota, from the cycles it ran, and *Settings → AI → AI connections* shows it beside each connection, with the day and hour its week starts again; *Refresh the quotas* reads it now, with a tiny Haiku session on each subscription. The first one on is used by every project, unless the project ticks its own in *Manage → Who works? → Fine settings*: then those, in the project's own order (its arrows), even one that is off in Settings. The list is kept in the tool folder's `.env.connexions` (never readable by Claude); its first connection on is copied into `.env`, so the terminal and `configure` keep working, and a connection put there by them shows on top of the list. **Quota limits**, one card per subscription on (*Settings → AI → AI connections*, or a project's own in *Manage → Who works? → Fine settings*), are set for the 5 hours, the week and each model's week, from 10 % to 100 %, with *switch to the next connection* beside the stops and the pause: at your threshold the next connection takes over at the end of the cycle; when Claude itself refuses (quota full), or an API key has no credit left, at once. *No limit (the whole quota)* has its action too: *automatic* by default (the next connection that has quota left, or the wait for the reset with a single one). The connection at its limit comes back first after its reset (*Use it again now* frees it by hand), or earlier: while a project runs, the pilot asks the quota of a subscription at its limit again every 15 minutes, and uses it as soon as it has room. When every connection allowed is at its limit, the pilot pauses until the first one is back; a notification then offers *Use an API key*, whose page names the key, its budget and until when: the pilot uses it until the first subscription is back (*Stop using it* takes it back). The limits are kept in the tool folder's `logs/quota-arret.json` (for every connection) and `logs/quota-arret-connexions.json` (each connection's own), the connections at their limit in `logs/connexions-etat.json`. **A connection's own limit**, on its line: a subscription switches at its own percent of any window, an API key at its own budget in dollars (its own runs only, counted from when the budget is given; *Count again from now* when credit is added); a connection with its own limit switches even without a quota rule. The API budget of *Settings* and the spend of *Overview* still count every API key together.

**Who works on a project.** *Manage → Who works?* (and *New project*) chooses an AI for each role, never a key: Claude is one, whatever its subscriptions and keys, and each AI service is one. *Automatic* follows Settings. *Economical* gives the parallel workers to the cheapest AI connected (the price of its main model in its file; never one on your own server, nor one dearer than the lead's), the lead staying as it is. *I choose* sets the *Lead* and the *Workers*, each with its level, and what *Takes over*. A level has Claude's own name (Opus, Sonnet, Haiku), or *Most capable model*, *Main model* and *Fast model* for another AI, with the real model under it; *Chat*, *New mission* and *Settings → AI* show the real model too. *Chat*'s model menu lists every AI connected with its levels: one click chooses the AI and the model for this project's chat, without changing who builds; another AI taking over a conversation gets its last messages, not the whole of it. Only the workers of the parallel mode can have an AI of their own: sub-agents run inside the lead's session. The lead plans, merges and verifies on its AI. When the workers' AI stops (quota, no credit, key refused, too many requests), their milestones go on in the same cycle with the relays, then with the lead's AI. Each AI's runs count on its own key, its limits and its budget. The keys, their order, the smart quota, the quota limits and the other models are under *Fine settings*.

**Waiting for a date.** When nothing can go on before a given time (a usage limit, a service that opens later), Claude runs `athanor todo wait --until "YYYY-MM-DD HH:MM"` (8 days at most): the pilot starts no cycle until then and uses no quota; a note, an answer or another key wakes it. When the project moved to another key less than a week ago, each cycle tells Claude that the limits it noted before were the former key's, since the project's own programs (`claude -p`) use the pilot's key.

**Smart quota.** *Settings → AI → AI connections → Smart quota*: the pilot uses first the subscription whose week starts again the earliest (what it has left would be lost at its reset) and keeps the others in reserve; it only chooses among Claude's keys, so an AI service keeps its place in the list; the list's order decides between equals, and the Overview's quota cards say *used first* or *in reserve*. *Keys concerned*: the subscriptions by default, an API key (paid per use) only when ticked. *Forecast when it is full* writes under each quota window when it would be full at its pace. *Lighter model when the quota is tight* is off until you choose a threshold (10 to 30 %): when every key concerned has less than that left, the cycles run with the *Lighter model* (the project's fallback else Sonnet, Sonnet or Haiku, never heavier than the project's own) until there is more. *Quick check of the quota* (every 30 minutes by default, 15 minutes to 2 hours, or off): before a cycle, a tiny session reads the quota of each key concerned whose figures are older, only while a running project uses the smart quota. A project chooses otherwise in *Manage → Who works? → Fine settings* (on, off or as in Settings, its own keys and threshold). Kept in the tool folder's `logs/quota-intelligent.json`.

**Other AIs.** *Settings → AI → AI connections → Other AI service* adds a connection to another AI: DeepSeek, Kimi, GLM, MiniMax, Qwen, OpenCode, OpenRouter, OpenAI, Gemini, Groq, xAI, Ollama or LM Studio, or a *Custom service…* from its address, its format (OpenAI or Claude) and its models (*Read the models* lists them). Ollama and LM Studio run on this computer or another of yours: their address and models are chosen there (read from the server), with no key. Each connection has its own model for each level (*Models* on its card; an empty field takes the service's), and its max context under each model (its service's by default; Claude Code is told it), so the models of Settings and of Manage stay levels (opus the most capable, sonnet the main one, haiku the fast one) whatever the AI. A custom service's key is optional.
- **How it runs.** Claude Code stays the engine; Athanor gives it the service's address, the key and the service's model for each of Claude's levels (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_DEFAULT_OPUS_MODEL`…). A service that only speaks OpenAI's format goes through a translator inside the pilot, on 127.0.0.1 ([CLASP](https://github.com/jedarden/CLASP)'s, MIT, in `app/third_party/clasp`).
- **Its file.** Each service is a JSON file of the tool folder's `apis/` (shipped, rewritten by updates), or of `local/apis/` (yours: the same name replaces, a new name adds, updates never touch it); `apis/_example.json` explains every field. The key is never in a file: it stays in the connection, like a token.
- **Its failures.** *Test* tries the key with a tiny request. In a cycle, a refused key or one without credit turns the connection red (Settings in the menu, AI and AI connections in its summary, the line) and the next connection takes over; the key is tried again at each cycle and the red goes away when it answers. Too many requests or an overloaded service waits 2 minutes, or switches when the rules switch. Kept in `logs/connexions-pannes.json`.
- **The web.** An AI without a web search of its own (`web_search` in its file) gets the Exa web search MCP, and Claude Code's WebSearch is denied.
- **Its spend.** Counted at the prices of its file, with its own budget like an API key. The quota windows, the quota limits and the smart quota are the subscriptions' only.

**Settings › Pilots for one project.** *Manage → Who works? → Fine settings → Settings › Pilots for this project* lists the settings of *Settings → Pilots* with their value there: a value typed for one of them applies to this project only, empty is the value of *Settings*. The connection, the models (*Who works?*) and the secrets are not in it. The values are kept by the app, never in the project's folder; a running pilot restarts with a change at the end of its cycle.

---

## Commands without the app

Everything the app does is a command of the executable (`Athanor.exe` on Windows, the downloaded `./Athanor-Linux-x64`, `Athanor.app/Contents/MacOS/athanor` on the Mac, or `athanor` in Athanor's folder; `Athanor.exe wsl COMMAND …` runs it in WSL):

| Command | |
|---|---|
| `install` | install everything (Linux, macOS, the WSL side); Windows: `install-wsl` (WSL) or `install-native` |
| `configure` | connection (subscription token or API key, budget), models, options (the language is set in the app) |
| `spend [zero \| stop DOLLARS \| stop off]` | the connection, and with an API key the spend against the budget; `zero` counts it again from now, `stop` sets the automatic stop after the cycle |
| `start [--background] DIR` | start the pilot on a project |
| `follow DIR` | follow it live |
| `stop --after-cycle DIR` | stop cleanly after the current milestone |
| `stop DIR` | stop now |
| `test-sandbox` | prove the sandbox with a real session |
| `allow-admin [--remove]` | allow or remove administrator installations (Windows) |
| `unreal-network` | WSL network for the Unreal MCP (Windows, once) |
| `emergency-stop` | the emergency stop of the running Athanor (pilots stopped, hub tokens revoked, approvals refused, vault locked) |
| `mcp-client pair NAME [--kind desktop\|code]` | pair Claude Desktop or Claude Code with Athanor's MCP (see [docs/MCP.md](MCP.md)) |
| `module servers [--name NAME]` / `module pair` | run Athanor without a window as its Servers module, on a VPS, and add it to *My Athanors* from its terminal (see [docs/REMOTE.md](REMOTE.md)) |
| `tui` / `gui` | the app in the terminal / in its window (Linux, macOS; see [In a terminal](HUB.md#in-a-terminal)) |
| `help [COMMAND]` | every command, or the usage of one. A command typed wrong says what is wrong, with its usage, and does nothing |

Without a folder, the commands use `projet` in Athanor's folder. The request is read and written in `DIR/.athanor/REQUEST.md`, the next ones in `DIR/.athanor/queue/` (one file per request, taken in order).

## Where to look

- `.athanor/STATE.json`: phase, cycle, model, current milestone, planned resume; `stats.tsv`: one line per cycle.
- `.athanor/PLAN.md`, `LOG.md`; `pilot.log` (cycles, quotas, fallbacks); `logs/` (raw log of each cycle); `logs/phases.tsv` (each change of the pilot's phase with its reason, weeks of them: the Overview's *Today*, the quota waits of *Progress* and the line that says why the pilot waits).
- `.athanor/jalons/`: the proofs of *Milestones and proofs*, one `<id>.json` per milestone done (its figures, what changed) and its before/after screens in `<id>/avant/` and `<id>/apres/`, taken from the check's screenshots (8 at most per milestone, the images of the last 30 milestones kept).
- At the end: `.athanor/FINAL_REPORT.md`, `TEST_GUIDE.md`, and, for a program, the executable or the archive in `.athanor/deliverable/` (never in git; a project that already had a `deliverable/` folder in git keeps it). Before delivering, Claude clones the project without the workshop, then installs, builds and tests it there. Each delivery is kept in `.athanor/done/livraisons/` (`N.md`, its report, and `N.json`, its date, commit and figures), read by the *Delivery* tab.
- In Athanor's folder: `logs/` (repairs, sandbox test, `TODO_FOR_YOU.md`; the quota files above, and in `quota-sondes/` the quotas read by *Refresh the quotas* and the quick check).

---

## Athanor's folder

```
Athanor.exe, athanor   the app (Windows; athanor alone on Linux and macOS, and on Windows the Linux one of the WSL mode);
                       everything else is a command of it: the pilot, its gateways (system/bin links), installer…
template/              the texts for Claude, put back by every update
.env, .env.example     your settings and token, and the model of every setting
athanor-config*.json   the app's settings (projects, options)
logs/, tools/          the pilots' logs and private folders; the tools Claude installs (tools/INSTALLS.md)
extensions/, system/   the Skills & MCP library; what the PC has and Claude's commands
local/                 repairs made on this PC (a file here replaces the same one of template/ or app/catalogue.json,
                       never overwritten by an update)
modules/, hub/         each module's data (one folder per module, made when it needs one); the hub's (milestones done today)
app/                   the Go sources, written only when a repair needs them (Rebuild Athanor, a repair by Claude)
```

## Repository layout

```
app/                   the app's Go sources, static UI (HTML, CSS, JS without dependencies), Windows resources;
                       go run . build builds Athanor.exe and athanor, each carrying template/, .env.example,
                       LICENSE and these sources (app/embarque.go)
template/              CLAUDE.md (Claude's instructions), guides/ (the parts only some cycles need), PC_TOOLS_GUIDE.md, .claude/agents/ (the team)
docs/images/           screenshots of the README and the guides
docs/*.md              the guides: Studio, the hub, servers and deployments, the vault, security, Cloudflare, MCP, My Athanors,
                       missions, a test server, a new machine
docs/releases/         what is new in each version (shown on the release page)
.env.example           every setting, documented
```

Inside each project, `.athanor/` holds REQUEST.md, PLAN.md, LOG.md, queue/, done/ (with livraisons/, the deliveries kept), jalons/ (the milestones' proofs), check.sh, STATE.json, stats.tsv and logs/ (with phases.tsv). It is the only thing Athanor adds.

---

## Releasing

Push a version tag: GitHub first runs every CI check on the tagged commit (tests on Windows, Linux and macOS, the single executable, every build target), then builds the apps and publishes the release ([`.github/workflows/release.yml`](../.github/workflows/release.yml)). If a single check fails (or anything after it), nothing is published: the tag is removed, and the release too if it was already created, so Athanor's updates never offer it. Fix, commit, then push the same tag again (`git tag -f v2.42.0 && git push origin v2.42.0`):

```bash
git tag v3.5.0 && git push origin v3.5.0
```

Keep the version in [`app/winres/athanor.rc`](../app/winres/athanor.rc) and `versionAthanor` in [`app/commandes.go`](../app/commandes.go) in step with the tag (a test checks they match), and write what is new in `docs/releases/VERSION.md` (e.g. [`docs/releases/2.31.0.md`](releases/2.31.0.md)): it opens the release page.

Every push is checked on Windows, Linux and macOS ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)), the single executable included (nothing written before the consent, Athanor's folder installed, nothing next to the file); `cd app && go run . build --all` builds every target into `dist/`. A release publishes `Athanor-Windows-x64.exe`, `Athanor-Windows-ARM64.exe`, `Athanor-macOS.zip` (Athanor.app, signed ad hoc on a Mac runner), `Athanor-Linux-x64`, `Athanor-Linux-ARM64` and `SHA256SUMS.txt`, under the same names at every version; Athanor's own updates download the same files. Each file comes with a signed attestation that the Release workflow built it from the tag's commit: `gh attestation verify Athanor-Windows-x64.exe -R Aprilox/Athanor` checks a download.

After a change of `app/` on a PC (a repair by Claude, or yours: `athanor rebuild --diff` first writes the sources into Athanor's folder when they are not there), `./athanor rebuild --compile` (`.\Athanor.exe rebuild --compile` on Windows) rebuilds the kit's executables there: it shows the change against the running executable's own sources, installs a portable Go outside the kit when none is found, runs `go vet`, builds, runs the new executable's autotest and only then puts it in place, keeping the previous one (`rebuild --undo` puts it back).
