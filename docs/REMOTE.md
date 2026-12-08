# Your other Athanors (My Athanors)

<sub>Part of the [Athanor Hub README](../README.md) · [Français](REMOTE.fr.md)</sub>

**My Athanors**, in the menu's *Network* group, opens your other Athanors from this one, from anywhere, and can bring their projects among yours. Each one is paired once, as one of its **trusted devices**: its pairing link, the code of its screen, then its owner's yes. In the app, *Guide › My Athanors* walks through the same steps; Claude Desktop and Claude Code are in [MCP.md](MCP.md).

<p align="center">
  <img src="images/my-athanors.png" alt="My Athanors page, in the menu's Network group: the pairing link of the other Athanor with Scan the QR code, the code of its screen and Pair, the help that says where the other Athanor shows them, and No Athanor yet: pair one above" width="100%">
</p>

## Step by step

1. **There: its link and code.** On the Athanor to add, *Remote › Pair a device* shows its pairing link, its QR code and the code under it, which changes every 20 seconds. Its **remote access** must be on: the link is the address of its tunnel (`https://…/appairer?c=…`). On a server with no window, `athanor module pair` shows them in its terminal (below).
2. **Here: add it.** *My Athanors › Add an Athanor*: paste the link or *Scan the QR code*, type the *Code of its screen*, then *Pair*. The card says it waits for its owner.
3. **There: allow it.** Its owner allows this Athanor on its screen, in its terminal interface (key `a`) or, for a module without a window, by answering `y` in its terminal. The key comes once and is kept in **this** Athanor's vault, never in its configuration.

## What you get

<p align="center">
  <img src="images/my-athanors-card.png" alt="My Athanors: the card of Studio PC, In my projects, version 3.6.0, its two projects unfolded (sky-garden, Claude is working on Tiles and level 1; garden-weather finished), Open, Settings and Remove; its settings open: Its projects among mine switched on, Who may open it from a paired device folded with 1 of 3, its address" width="49%">
  <img src="images/projects-linked.png" alt="Projects: sky-garden and garden-weather, each with the pill Studio PC, the first in progress at milestone 4/6 with Stop after cycle and Stop now, the second finished with Start" width="49%">
</p>

- **Its whole interface.** *Open* shows it here, as on its screen, with a band to come back; an Athanor opened this way can open its own. Its own rules for devices apply: no secrets, no remote access settings, *Security* only with its password.
- **Its projects among yours.** *Settings* on its card › *Its projects among mine* (off by default): its projects show in *Projects*, on the home page and in the Studio tile with yours, marked with its name (the pill with its icon), with their state, their milestone and their progress; greyed while it is out of reach (the last state known stays). A project's name opens it there; *Start*, *Stop after cycle* and *Stop now* act there, as this Athanor's device: its own rules decide, and each order goes to the audit log. Nothing is deployed from here: a project's deployment, its servers and its keys stay set on its own Athanor.
- **Who may open it.** This computer's window always. A paired device (a phone, another computer) only the Athanors ticked for it, none by default, and one linked later is never given by itself: *Settings* on the card › *Who may open it from a paired device* (folded, it says how many devices may), or *Remote* › a device's *Access* button. In the terminal interface: *Remote*, the device selected, key `p` ticks *Access to My Athanors* and each linked Athanor. A device that may not open an Athanor never sees its projects either.
<p align="center">
  <img src="images/terminal-access.png" alt="Athanor in a terminal: Remote, the trusted device Pixel 9 selected and key p pressed: its checklist, Access to My Athanors and Studio PC ticked, Laptop and vps-paris not, Tick all, Save and Cancel; the bar at the bottom shows p Access to My Athanors" width="80%">
</p>

- **A new address.** A quick tunnel changes address when its computer restarts: *Settings* on the card takes the new address or pairing link, without pairing again.

## Servers on a VPS (a module with no window)

`athanor module servers --name vps-paris` runs the Servers module alone on a Linux VPS: no window, no terminal interface, its API on 127.0.0.1, its remote access tunnel started. `athanor module pair`, in a second terminal, shows the pairing link and the code (a new line each time it changes); add the module in *My Athanors › Add an Athanor*, and the same terminal asks for the yes:

```
On your Athanor: My Athanors › Add an Athanor.
Pairing link (single use, renewed by itself; never send it to anyone):
https://….trycloudflare.com/appairer?c=…
Code to type there: 482 913 (it changes every 20 seconds)
"Athanor PC-BUREAU" (an Athanor, from 203.0.113.7) asks to pair with this module. Allow it only if it is yours. Allow? [y/N] y
Paired: your Athanor opens this module from My Athanors.
```

To keep it running, a systemd unit (replace `deploy` and the path):

```ini
# /etc/systemd/system/athanor-module.service
[Unit]
Description=Athanor (Servers module, no window)
After=network-online.target
Wants=network-online.target

[Service]
User=deploy
ExecStart=/home/deploy/athanor/athanor module servers --name %H
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl daemon-reload && sudo systemctl enable --now athanor-module
sudo -u deploy /home/deploy/athanor/athanor module pair   # once, to add it to My Athanors
```

More in [MODULE.md](MODULE.md).

## What a link can never do

- This Athanor is one of the other's **devices**: it gets what the other's owner allows a device, nothing more (no vault value, no secrets, no remote access settings, no approval decided by itself).
- The other's projects and texts are **data**: they are shown, never followed by an agent of this Athanor.
- Nothing listens outside 127.0.0.1 on either side: each Athanor is reached through its own Cloudflare tunnel.

## Remove a link

*Remove* on its card forgets its key here and asks it to forget this Athanor (best effort: it may be out of reach). Its owner can also remove it from its trusted devices: the card then says it was removed. Each pairing and removal goes to the audit log of both Athanors.

## Remote Athanors (before 3.6.0)

*Settings › Integrations › Remote Athanors* linked another Athanor through its MCP, with the local network discovery (mDNS). They are gone in 3.6.0: My Athanors does the same and more. At the update, each old link is removed with its token, revoked on the other side when it still answers (an older version), and an Athanor updated revokes by itself the hubs that were linked to it. Pair the Athanors you want again in *My Athanors*.

## Troubleshooting

| The card says | What to do |
|---|---|
| *Out of reach* | The other Athanor is closed, its computer asleep, or its address changed: open it, or give its new address in *Settings* on the card. Its last state stays. |
| “The vault is locked: unlock Athanor to open this one.” | Unlock this Athanor: the other one's key is kept in its vault. |
| “The other Athanor removed this one from its devices…” | Its owner removed it: *Remove* here, then pair again. |
| “This link has expired or was already used” | The pairing link is single use and renewed by itself: take the new one over there. |
| “Wrong code” | The code changes every 20 seconds: type the one its screen (or its terminal) shows now. |
| A project's buttons are missing | It is out of reach (greyed), or this device may not open that Athanor. |
