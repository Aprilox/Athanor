# Athanor as a module without a window — Athanor en module sans fenêtre

[English](#english) · [Français](#français)

## English

On a server, Athanor can run as its **Servers** module only: no window, no terminal interface, its API on
`127.0.0.1` alone, and the remote access tunnel started so that the Athanor on your computer adds it to *My Athanors*.

```sh
athanor module servers --name vps-paris     # runs until stopped (Ctrl+C, or systemd)
athanor module pair                    # in a second terminal: the pairing link and the code
```

On your Athanor: *My Athanors › Add an Athanor*, with the pairing link and the code the module's terminal shows (the
code changes every 20 seconds: it prints the new one). The module's terminal then asks `Allow? [y/N]`: type `y`.
*Open* on its card shows the module's Servers, their tasks and their terminals, as one of its trusted devices; a
production action still waits for an approval the module's own rules require, never decided by a device.

### Example systemd unit

`/etc/systemd/system/athanor-module.service` (replace `deploy` and the path to the executable):

```ini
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

## Français

Sur un serveur, Athanor peut tourner comme son seul module **Serveurs** : pas de fenêtre, pas d'interface en
terminal, son API sur `127.0.0.1` seulement, et le tunnel d'accès à distance démarré pour que l'Athanor de votre
ordinateur l'ajoute à *Mes Athanor*.

```sh
athanor module servers --name vps-paris     # tourne jusqu'à l'arrêt (Ctrl+C, ou systemd)
athanor module pair                    # dans un second terminal : le lien d'appairage et le code
```

Sur votre Athanor : *Mes Athanor › Ajouter un Athanor*, avec le lien d'appairage et le code que montre le terminal du
module (le code change toutes les 20 secondes : il affiche le nouveau). Le terminal du module demande alors
`Allow? [y/N]` : tapez `y`. *Ouvrir* sur sa carte montre les Serveurs du module, leurs tâches et leurs terminaux, comme
l'un de ses appareils de confiance ; une action en production attend toujours l'accord que demandent les règles du
module, jamais décidé par un appareil.

### Exemple d'unité systemd

`/etc/systemd/system/athanor-module.service` (remplacez `deploy` et le chemin de l'exécutable) :

```ini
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
sudo -u deploy /home/deploy/athanor/athanor module pair   # une fois, pour l'ajouter à Mes Athanor
```
