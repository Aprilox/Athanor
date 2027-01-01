<p align="center">
  <img src="docs/images/logo.svg" width="112" height="112" alt="Athanor Hub logo">
</p>

<h1 align="center">Athanor Hub</h1>

<h3 align="center">One hub on your PC: Claude Code, on Claude or the AI of your choice, builds your projects, puts them online, and never holds the keys.</h3>

<p align="center">
  <i>The athanor was the alchemist's furnace, built to burn for days without going out and without anyone tending it.</i>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-PolyForm%20Strict-5fe3c1?style=flat-square" alt="PolyForm Strict license"></a>
  <img src="https://img.shields.io/badge/platform-Windows%2010%2F11%20%C2%B7%20Linux%20%C2%B7%20macOS-1b2430?style=flat-square" alt="Windows 10/11, Linux and macOS">
  <a href="https://claude.com/claude-code"><img src="https://img.shields.io/badge/runs-Claude%20Code-d97757?style=flat-square" alt="Runs Claude Code"></a>
  <img src="https://img.shields.io/badge/app-Go%20%C2%B7%20one%20file-7fd8ee?style=flat-square" alt="Go app, one file">
  <img src="https://img.shields.io/badge/UI-6%20languages-7c8da1?style=flat-square" alt="6 languages">
</p>

<p align="center">
  <a href="#what-it-can-do-for-you"><b>What it can do</b></a> ·
  <a href="#quick-start"><b>Quick start</b></a> ·
  <a href="#guides"><b>Guides</b></a> ·
  <a href="#security-in-short"><b>Security</b></a> ·
  <a href="docs/FAQ.md"><b>FAQ</b></a> ·
  <a href="docs/releases/5.4.0.md"><b>What's new</b></a> ·
  <a href="README.fr.md"><b>Français</b></a>
</p>

> [!NOTE]
> **Since 4.0.0, Athanor works with other AIs, not only Claude.** Claude Code stays the engine; the AI behind it can now come from any provider, with any model that can call tools, as long as its API speaks one of these two formats:
> - **Claude's format (Anthropic-compatible):** Claude Code talks to the service directly. DeepSeek, Kimi, GLM (Z.ai), MiniMax, Qwen, OpenCode, OpenRouter for Claude's models, and Ollama or LM Studio on your own computer.
> - **OpenAI's format (OpenAI-compatible, Chat Completions):** through a translator built into Athanor, which runs on your computer and sends your key straight to the service. OpenAI (GPT), Google Gemini, Groq, xAI, and OpenRouter for every other model.
> - **Any other service** that speaks one of them: add it with its address and its models.
>
> It takes an API key (or Ollama, LM Studio): a ChatGPT subscription does not give one.
>
> **Athanor is built for Claude first.** Every part of the app is designed and tested with it, and works fully with Claude. The other AIs are still being tested: a model weaker with tools, or with a small context, can stumble, and bugs are possible. Every report is welcome as an [issue](https://github.com/Aprilox/Athanor/issues). [What's new in 4.0.0](docs/releases/4.0.0.md). In these pages, *Claude* means the AI at work: Claude Code, running on Claude or on the AI you chose in *Settings → AI → AI connections*.

<p align="center">
  <a href="https://github.com/Aprilox/Athanor/releases/latest"><img src="https://img.shields.io/badge/Download-Windows%20%C2%B7%20Linux%20%C2%B7%20macOS-5fe3c1?style=for-the-badge" alt="Download for Windows, Linux and macOS"></a>
</p>

<p align="center">
  <img src="docs/images/hub.png" alt="Athanor Hub's home page: on the left, the menu in groups (Work, Build, Network) with Search… and Ctrl K at its top and Emergency stop at its foot; in the middle, the assistant, which says where each project stands and what waits for you, then proposes to stop the whole group on a card with Launch, Edit and Refuse, with its options and its model under the field; on the right, the mission waiting for your answer and the projects in progress, each with its milestones done" width="100%">
</p>

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/code-sky.png" alt="A project being worked on, its Overview: The code beside Progress, live: the lead's point on a file of src with a critic sub-agent tied to it by a dotted line, the parallel worker M7 on its own files, dashed stars for files written but not committed yet, the last commit under the sky with Replay and the sound off; Progress with its projection and quota waits; Usage below" width="100%"><br><sub><b>The code</b>, beside Progress: the project replayed from its first commit, and its finale once delivered.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/milestones.png" alt="The Milestones and proofs window: five milestones done with how many images each has; M3 open with its files, tests, work time and share of the week's quota, what changed in three lines, then the home screen before and after, on the computer or the phone" width="100%"><br><sub><b>Milestones and proofs</b>: each milestone done with its figures and its screens before and after.</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/mission-group.png" alt="A multi-project mission's page, on its Overview tab: the name Neighbourhood library, marked Beta and In progress, with Stop the group, Edit, Try them together and Delete under it; the goal, folded; a question of the principal lead with its answer field; the three projects with their progress, what each one needs, Stop and Unlink; then Compute servers, marked Beta, with Link a server and what this server is for" width="100%"><br><sub><b>Several projects, one mission</b> (beta): each with its own repository and its own pilot, under a principal lead.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/mission-chat.png" alt="The Chat with the principal lead tab: a question about the projects, the answer with two suggestions, then a card with one request for each project and the change of the common contract, and Send to the projects; the model is chosen under the field" width="100%"><br><sub><b>Chat with the principal lead</b>: think a change over, then send it to the projects with one click.</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/compute-server.png" alt="A compute server's sheet: its address, how Athanor connects, Connect, Refresh, Cut password logins and Harden this server; then the Compute server card, marked Beta, with what this server is for, the two projects that use it, its state (Available, its system, its cores, its memory, Docker ready) and the two checks it runs now, each with its project, its time and its output live, with Auto-scroll" width="100%"><br><sub><b>A compute server</b> (beta): the tests, Docker and the builds run there, live, and your computer stays free.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/servers.png" alt="Servers page in the menu's Build group: four server cards, each with its state (Reachable, Unreachable, Waiting for its key), its user and address, its processors, memory, disk and network live, what runs on it and Connect" width="100%"><br><sub><b>Your servers</b>: each one with its load live, its projects and its terminal.</sub></td>
  </tr>
</table>

Athanor Hub is a **hub**: one program, one window, from which you drive **modules** that work together, without ever reaching each other's data or secrets. **Studio** runs [Claude Code](https://claude.com/claude-code) cycle after cycle on your own PC, with your own Claude subscription or the AI of your choice, until a game, a website, an app or a tool is delivered. **Servers** prepares your VPS, its DNS and its certificates, and puts online what Studio builds. The **vault** keeps every key encrypted, and gives each project only what you grant it. One sentence on the home page can set them all to work:

> *Make a site for the Martin bakery and put it online at martin.fr on my VPS.*

Athanor answers with a **card**: the project Studio will build, with its folder, and its deployment (the server, the address, the API keys it needs, the plan in your words, when to deploy). You press **Launch**. Your VPS is prepared while the site is built, the first deployment is made by itself, then the project goes online at the moment you chose, after each milestone or at delivery, and is checked from outside. The AI asks; Athanor acts with the key, which it never hands over. You can close the app, lock it or go to bed: the furnace keeps burning.

> [!NOTE]
> **3.0 is a turning point.** Athanor was a pilot that built one project with Claude; it becomes a hub that also sets up and runs your servers (an autonomous servers pilot, a deployment your plan decides), keeps every key out of the AI's reach, and ties it all in missions, from your computer or your phone. The Studio still works alone, as before. [What's new in 3.0.0](docs/releases/3.0.0.md).

> [!NOTE]
> Athanor is an independent, source-available project. It is not affiliated with or endorsed by Anthropic. It drives the official Claude Code CLI with your own Claude subscription, or with the key of the AI service you chose. The program, its download files and its data folder keep the name *Athanor*, so every older Athanor updates to Athanor Hub by itself.

---

## What it can do for you

- **Build a whole project while you do something else.** Describe a game, a website, an app or a tool in your own words. Claude Code works cycle after cycle, milestone by milestone, tests and commits, for hours or days, until it is delivered: usage limits, errors, restarts and nights included.
- **See what was built, milestone by milestone.** Each milestone done keeps its proofs: its figures and its screens before and after, taken from the project's own check, no quota spent. *The code* draws the project as a sky of files that grows commit after commit, and *Replay* plays it again from the first commit. *Delivery* arranges each delivery's final report, its alerts first.
- **Go faster, or spend less.** Parallel mode puts up to 10 workers on independent milestones at once, eco mode spares the quota, fast mode keeps the full check for the end, hybrid mode (beta) lets Claude place the test zones in the plan; several computers can even build one project together through its GitHub repository.
- **Keep your computer free (beta).** Give a server to a project or a mission, say in your words what it is for, and Claude runs its tests, its Docker containers and its builds there; if it goes off, the work goes on on your computer. See [A compute server](docs/SERVERS.md#a-compute-server).
- **Make the most of your quota.** Several Claude subscriptions and API keys, each with its quota in sight and its own limits; every project ticks the ones it may use, in its order, and its smart quota uses first the one whose week starts again the earliest.
- **Other AIs too.** Beside your Claude subscriptions, an AI connection to DeepSeek, GPT, Gemini, Kimi, GLM, Qwen, MiniMax, Groq, xAI, OpenRouter, OpenCode, or Ollama and LM Studio on your own PC, or any service that speaks OpenAI's or Claude's format: Claude Code stays the engine, with the same tools, MCP servers and skills, and a web search given when the AI has none. Each service is a JSON file in [`apis/`](apis/README.md), open to fixes and pull requests; a key refused or out of credit turns red in Settings, and the project's next connection takes over.
- **A real team, real tools.** A project lead with scouts, an architect, developers, a tester and a critic; skills and MCP servers from a verified catalog; your PC's software (Unreal Engine, Blender, the Android SDK, Docker) through a controlled bridge.
- **Put it online on your own servers.** Add a VPS: Athanor reads it, prepares it, sets its DNS and HTTPS through Cloudflare, deploys after each milestone or at delivery, checks the site every 15 minutes and goes back to the previous version in one click.
- **Run your servers by asking.** A mission on servers alone (*install nginx on web-1 and PostgreSQL on db-1, and link them*): a servers pilot cuts it into milestones, proposes each change and asks you before anything risky, or works on its own if you allow it.
- **Build several projects that work together (beta).** A panel and its daemon, an API and its apps, each in its own repository: a principal lead cuts your goal, writes how they talk to each other and settles their questions, and each project has its own pilot.
- **Keep every key out of the AI's reach.** API keys, tokens and SSH keys live in an encrypted vault; each project gets exactly the keys you tick; the AI asks, Athanor acts with the key, and every action goes into an audit log.
- **Follow everything from anywhere.** One home page and one bell for all of it; your phone, paired by a code, opens on *Projects* and tells you when Claude needs you or a project is delivered (on Android, the notification's buttons answer it); *My Athanors* opens your other Athanors, a laptop or a VPS, from this one; Claude Desktop can drive Athanor through its MCP.
- **What Claude cannot do, it asks you.** Creating an account, paying, a code received by SMS become tasks with exact steps on *For you*, while Claude carries on with the rest.
- **Find anything, make it yours.** *Search…* or Ctrl K finds a page, a setting, an action or a word of the log; Settings hold six categories (General, AI, Pilots, Security, This computer, Integrations); six languages and ten palettes, Glass among them.

---

## The modules

| Module | What it does | Where |
|---|---|---|
| **[The hub](docs/HUB.md#the-hub)** | The home page: a conversation with an assistant that knows Athanor, one tile per module with its live figures, what is in progress and what needs you. One bell for every alert, one *Projects* page for everything under way, the menu in groups (Work, Build, Network), *Search…* or Ctrl K to reach anything, a Guide and a short tutorial for each part. | *Home*, *Projects* |
| **[Studio](docs/STUDIO.md#studio-projects-claude-builds)** | The projects Claude builds, milestone by milestone: plan, team of sub-agents, parallel, eco, fast and hybrid modes, several computers on one project, smart quota, skills and MCP servers, GitHub, tasks for you. Each project's *Overview* shows *The code* beside *Progress*, with *Replay*, and its milestones with their proofs; *Delivery* keeps every delivery's report. | *Studio* |
| **[Vault and access](docs/VAULT.md#vault-and-access)** | Your keys, tokens and settings, encrypted and sorted into your own categories. *Paste* a `.env` block and each key is recognised; *Test* checks it with its own service. Tick a key for a project (or drag it there): the pilot gets exactly that. | *Vault*, *Studio › More › Access* |
| **[Servers](docs/SERVERS.md#servers)** | Your VPS and home servers: a sheet read in a minute, an ops agent that proposes plans you accept, Cloudflare DNS and HTTPS, deployments with a one-click rollback, health checks every 15 minutes, and compute servers (beta) for your projects' tests and builds. | *Servers* |
| **[Missions](docs/HUB.md#missions)** | One form links a Studio project, its servers and API keys, servers only, or several linked projects under a principal lead: what to do, the project, the server with one of three choices (*Needs me*, *Autonomous with the AI* or *Full autonomy*), the key; *Launch*. Each mission has its frame: the project and its milestones, the server and its state (terminal, stop, launch again), the key; pause, stop, resume, edit and delete in any state. | *Missions* |
| **[Deployment and approvals](docs/SERVERS.md#deployment-and-approvals)** | Each project has one *Deployment* tab: a server, an address, a plan in your words and when to deploy; Athanor prepares the server and puts the project online. Every agent request comes to you as an approval; everything is written to a chained audit log; one red button stops it all. | *Studio › Deployment*, *Studio › More › For you*, *Audit log* |
| **[My Athanors and MCP](docs/REMOTE.md)** | *My Athanors* opens your other Athanors (a laptop, a VPS running Servers alone) from this one and can bring their projects among yours; Claude Desktop or Claude Code drive Athanor through its MCP. Always paired by a code **and** your yes on screen. | *My Athanors*, *Settings › Integrations* |

Each module keeps its own data (`modules/<name>/` in Athanor's folder) and talks to the others only through the hub, which checks, logs, and asks you when it matters. *Guide › Finding your way* walks through it, in the window and in the [terminal](docs/HUB.md#in-a-terminal).

---

<p align="center">
  <img src="docs/images/modules.svg" alt="The modules: you, MCP clients and your other Athanors reach the hub, always paired; the hub holds the vault and checks every link; Studio and Servers each keep their own folder and never talk to each other directly" width="100%">
</p>

## Quick start

**You need:** Windows 10/11, Linux or macOS, and an AI: a Claude subscription (Pro, Max or Team) or API key, or another AI service's key (DeepSeek, GPT, Gemini…), or Ollama or LM Studio on your own computer, free and with no key.

### 1. Get Athanor

One file (a disk image on the Mac). From the [**latest release**](https://github.com/Aprilox/Athanor/releases/latest):

| Your system | Download |
|---|---|
| **Windows 10 / 11** | [**Athanor-Windows-x64.exe**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Windows-x64.exe) (an ARM PC, Snapdragon…: [Athanor-Windows-ARM64.exe](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Windows-ARM64.exe)) |
| **macOS** 11 or later | [**Athanor-macOS.dmg**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-macOS.dmg): **Athanor.app**, for Apple Silicon and Intel Macs alike; see [macOS, step by step](#macos-step-by-step) |
| **Linux** | [**Athanor-Linux-x64**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Linux-x64) (an ARM PC: [Athanor-Linux-ARM64](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Linux-ARM64)) |

Keep the file wherever you like (the Desktop, for example; on the Mac, Athanor.app in *Applications*): it is how you open Athanor, and it never writes anything next to itself.

> [!TIP]
> Windows SmartScreen may show *"Windows protected your PC"* the first time, because the app is not code-signed. Click *More info → Run anyway*.

### 2. First launch

The first time, Athanor says where it will keep its files and asks before writing anything (*No*: it closes, nothing was written):

| System | Athanor's folder |
|---|---|
| Windows | `%LOCALAPPDATA%\Athanor` |
| Linux | `~/.local/share/athanor` |
| macOS | `~/Library/Application Support/Athanor` |

Everything of its own goes there: its copy of the executable, its settings and your token, its logs, the tools it installs. In your projects it only adds a `.athanor/` folder.

**Windows**

1. Double-click **`Athanor-Windows-x64.exe`**, then *Yes*. Pick a language, a place for the shortcut (the Desktop by default), a palette and an accent: the first-launch guide takes you through the rest.
2. **Install**: a fresh install starts in **native Windows** (nothing else to install: *Install everything* puts Git for Windows, Python, Node.js, a few small tools and Claude Code for Windows). For Claude in a sandbox, open the **WSL** tab of *Setup & health*: *Install everything* there installs WSL2, Claude Code and the sandbox (Linux asks for a password once; the very first time may need a restart, then open "Ubuntu" once to create your user and run the installation again). A short tour then shows the mode, *Setup & health*, a new project and *Start*.
3. **Connect**: *Setup & health* → *Check everything*. On the *Token and model access* line, click *Repair*: a window signs you in to your Claude account. Paste the token in *Settings → AI → AI connections*, then *Add*. Another AI instead: *Other AI service* there, its key, then *Add*.
4. **Optional, recommended**: *Setup & health* → *Administrator rights for installations* → *Repair*. Windows asks for your consent **once**; Claude never needs a UAC click again.
5. **Add a project**: a name, its folder (existing or new, on any drive) and what you want. Technologies are free unless you impose some. ✨ *Improve with Claude* turns a few words into a complete request; you can go back to yours.
6. **Start.** Add more projects the same way and run them side by side.
7. **GitHub** (optional): *Settings → Integrations → GitHub → Connect to GitHub*, once; then *Manage → GitHub* links each project to a repository (see [GitHub](docs/STUDIO.md#github) below, and the in-app *Guide*).

**Linux** (everything runs natively, without WSL)

```bash
chmod +x Athanor-Linux-x64    # once: a downloaded file is not executable yet
./Athanor-Linux-x64           # the app, in an application window of Chrome/Edge/Chromium, else your browser
./Athanor-Linux-x64 tui       # a computer without a screen (through SSH: by itself): its state, and pairing your phone
```

Then *Setup & health* → *Install everything* (Claude Code, the sandbox and the tools; Linux asks for your password once), the token (or another AI's key) in *Settings → AI → AI connections*, a project and *Start*, as on Windows (steps 3, 5 and 6).

#### macOS, step by step

1. Download [**Athanor-macOS.dmg**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-macOS.dmg). Open the disk image, drag **Athanor.app** into *Applications*, then eject the disk image.
2. Open Athanor.app (a double-click). The first time, macOS says it cannot check the app, because it is not signed by Apple: click *Done*, open *System Settings → Privacy & Security*, scroll down to *"Athanor" was blocked* and click **Open Anyway**, then your password. Once only.
3. *Create*: Athanor's folder is made, then its window opens. Right after the language, it offers a shortcut in *Applications*: the downloaded Athanor.app is then no longer needed.
4. *Setup & health* → *Install everything*, *Check everything*, then the *Token* line → *Repair*, and paste the token in *Settings → AI → AI connections* (or another AI's key, under *Other AI service*).
5. Add a project and *Start*.

What *Install everything* puts on the Mac, its window and its sandbox: [macOS in detail](docs/REFERENCE.md#macos-in-detail).

### 3. Your first ten minutes

1. **Home.** Athanor opens on its hub. Ask the assistant anything about Athanor, or say what you want done: it proposes a card, and nothing starts before you press *Launch*. *Search…* at the top of the menu (or Ctrl K) finds a page, a setting or an action. The **?** beside the bell opens the Guide; each module (Home, Studio, the Vault, Servers) shows a short tour on your first visit, replayed from *Guide › Tutorials*.
2. **A password.** *Settings → Security → Lock*. It locks the app, protects the vault's server keys and is asked again for every approval: set it before adding a server. Not set yet? The first action that needs it (giving a key to a project, for instance) asks you to choose it on the spot.
3. **The vault.** *Vault → Paste*: a `.env` block, a token or an MCP configuration. Athanor recognises each key and keeps it encrypted; *Test* checks it with its own service. The keys of your existing projects are already there (imported at the first start, nothing changed for their pilots).
4. **A project.** *Studio → New project*: a name and what you want, in your words; the folder is proposed for you (✨ *Improve with Claude* turns a few words into a complete request), then *Start*. Its *Overview* follows the work (*Progress*, *The code*, the milestones with their proofs); its *Access* tab, under *More*, says which vault keys the pilot gets.
5. **Optional: a server.** *Servers → Add a server*: its address, then its fingerprint to confirm, then a key. Its sheet appears a minute later. Try it first on a server of no importance ([docs/SERVEUR_DE_TEST.md](docs/SERVEUR_DE_TEST.md)).
6. **Optional: put it online.** The project's *Deployment* tab: choose the server and the address, say in your words what to set up, and save. Or say it on *Home*, in one sentence that names the project and the server with `@`: check the card and *Launch*.

### 4. Updating

**From the app**: when a new version is out, an *Update to X.Y.Z* button shows at the top of the window (Athanor looks when it opens; *Settings → General → Version* → *Check for updates* looks now, and can stop looking at opening; *Changelog* there shows what every version brought). *Update now* downloads the file of your system, checks it against the release's checksums, then Athanor closes, puts the new version in place and opens again. Running pilots go on.

**By hand**: close Athanor, download the new file and open it: it updates Athanor's folder the same way. On the Mac, Athanor.app is downloaded once: its updates then come from the app (an older Athanor.app opens the newer Athanor kept in Athanor's folder).

Your token, settings, projects, `logs/` and `tools/` are never touched by an update ([what an update keeps and cleans](docs/REFERENCE.md#what-an-update-keeps)).

<details>
<summary><b>Build it yourself</b> (from the source code)</summary>

With [Go](https://go.dev/dl/) 1.27.4 or later (Go 1.21 or later downloads 1.27.4 by itself; no Go? `winget install GoLang.Go`, `sudo apt install golang-go` or `brew install go`):

```bash
git clone https://github.com/Aprilox/Athanor.git
cd Athanor/app
go run . build
```

The same on Windows (PowerShell), Linux and macOS: it builds `Athanor.exe` and `athanor` into the `Athanor` folder, each carrying everything a release carries. Run there, a copy of the source code is its own tool folder (its `template/` is used as it is); update it with `git pull` and `go run . build` again. `go run . build --all` builds every system into `dist/`, the files a release publishes, and `dist/Athanor.app` (both Mac executables in one). The app only uses Go's standard library plus four vendored packages (the WebView2 window on Windows, the Dock icon on the Mac), so building needs no network access once the source is on your disk.
</details>

---

## Guides

| Guide | What you find there |
|---|---|
| [The hub](docs/HUB.md) | Home and *Projects*, finding your way, missions, the home assistant, remote access from a phone, MCP clients and *My Athanors*, the terminal interface |
| [Studio](docs/STUDIO.md) | How the pilot builds a project milestone by milestone: parallel, eco and fast modes, saving the quota, several computers, the team, the pages (*The code*, the milestones' proofs, *Delivery*), GitHub, what Claude can and cannot do |
| [Vault and access](docs/VAULT.md) | The encrypted vault and the keys each project receives |
| [Servers and deployment](docs/SERVERS.md) | Adding a server, the ops agent and its plans, a project's deployment, approvals, the audit log and the emergency stop |
| [Security model](docs/SECURITY.md) | What Athanor guards against and what it does not, the eight rules and how each one is proved, the sandbox |
| [Reference](docs/REFERENCE.md) | Every setting, the commands without the app, Athanor's folder, the repository, releasing |
| [FAQ and troubleshooting](docs/FAQ.md) | Cost, quota, updates, and the fixes for the usual problems |

In depth: [deployments](docs/DEPLOY.md), [missions](docs/MISSIONS.md), [Cloudflare](docs/CLOUDFLARE.md), [MCP clients](docs/MCP.md), [remote Athanors](docs/REMOTE.md), [the Servers module alone](docs/MODULE.md), [a test server](docs/SERVEUR_DE_TEST.md), [a new machine](docs/MACHINE_NEUVE.md); what is new in each version: [docs/releases](docs/releases/). In the app, the *Guide* covers the same ground in every language.

---

## Security in short

Every guard is in Athanor's own code, never in an instruction to Claude, so it holds even if an agent obeys an attacker.

- **Keys stay out of the AI's reach.** A project's agent receives only the keys you granted it; server keys and infrastructure tokens never leave Athanor: the AI asks, Athanor acts with the key.
- **The vault is encrypted** (AES-256-GCM) and opens with your password; while it is locked, no infrastructure action runs.
- **Production and destructive actions wait for you**, with Athanor's password, and every action between modules goes into an audit log whose chain shows any change.
- **Nothing listens on the network** but `127.0.0.1`: remote access goes through a tunnel, to devices paired with a code and your yes on screen.
- **Claude works in a sandbox** (bubblewrap and seccomp on Linux and WSL, Seatbelt on macOS) and writes only in the project; the native Windows mode has none, and says so.

The eight rules, how each one is tested, and what Athanor does not guard against: [Security model](docs/SECURITY.md). Found a vulnerability? Please open a [private security advisory](https://github.com/Aprilox/Athanor/security/advisories/new) rather than a public issue.

---

## Contributing

Issues and pull requests are welcome. Before opening one:

- `cd app && go vet . && GOOS=windows go vet .` must pass, as well as `go test ./...`.
- Comments and user-facing strings are in English. Some internal identifiers are in French, because the project started in French; keep the existing names when you touch them. New interface strings go through `t()` and get their translations in [`app/static/i18n.js`](app/static/i18n.js).

## Acknowledgements

- [Claude Code](https://claude.com/claude-code), which does the actual work.
- [Ponytail](https://github.com/dietrichgebert/ponytail) by Dietrich Gebert (MIT), whose rules Athanor carries (`app/ponytail.go`), and [RTK](https://github.com/rtk-ai/rtk) (Apache 2.0), downloaded at installation, which compresses the command outputs.
- [CLASP](https://github.com/jedarden/CLASP) by jedarden (MIT), whose translator, copied into `app/third_party/clasp` with its licence, lets Claude Code talk to the AI services that only speak OpenAI's format.
- [Exa](https://exa.ai)'s web search MCP server ([exa-mcp-server](https://github.com/exa-labs/exa-mcp-server), MIT), at `mcp.exa.ai`, given to an AI without a web search of its own.
- [VirtualDesktop](https://github.com/MScholtes/VirtualDesktop) by Markus Scholtes (MIT), compiled on first use: fallback when the "Claude" desktop cannot be created (windows moved to a virtual desktop).
- [go-webview2](https://github.com/jchv/go-webview2) (MIT) for the Windows window, [purego](https://github.com/ebitengine/purego) (Apache 2.0) for the Mac's Dock icon, and [bubblewrap](https://github.com/containers/bubblewrap) for the sandbox.
- [cloudflared](https://github.com/cloudflare/cloudflared) (Apache 2.0), downloaded on first use, for the remote-access tunnel, and [rsc.io/qr](https://github.com/rsc/qr) (BSD-3-Clause) for its QR codes.
- [xterm.js](https://github.com/xtermjs/xterm.js) and its fit add-on (MIT), copied into `app/static/xterm` with their licence, which draw the servers' terminal.
- The Go [x/crypto](https://pkg.go.dev/golang.org/x/crypto) and [x/sys](https://pkg.go.dev/golang.org/x/sys) packages (BSD-3-Clause), for SSH connections to servers and system calls.

## License

© 2026 Aprilox. All rights reserved. Athanor is source-available, not open source: every version of it is licensed under the [PolyForm Strict License 1.0.0](https://polyformproject.org/licenses/strict/1.0.0) with additional terms: an additional permission and an attribution condition ([LICENSE](LICENSE)).

- **Free to use**, for any noncommercial purpose (personal, hobby, study, research, education, charities…), and for a commercial purpose when it is free of charge (nobody pays for the software, for access to it or for its use) and what you create with it is not intended to be sold (work for a paying client included).
- **Attribution, always**: every project made or changed with Athanor carries the line *Made with Athanor (https://github.com/Aprilox/Athanor), created by Aprilox.* in its README and in a `NOTICE` file at the root of its code, kept in every copy shared or published. The files Athanor writes into a project (its guides in `.athanor/`) may be published with it, unchanged.
- **On request**: changing it, reusing any part of its code in another work, sharing or distributing it, any other commercial use. Ask in an issue ([CONTRIBUTING.md](CONTRIBUTING.md)); only a written permission from Aprilox counts.
- **Reserved to Aprilox**: selling or distributing it, or any work based on it, for a fee, and using its code to build a paid third-party tool.
- Third-party components keep their own licenses (Acknowledgements above). Versions up to 2.51.0 were first published under the MIT License; since 2.51.1, every version, those included, is offered only under this license, and copies obtained under the MIT License before then keep it.
