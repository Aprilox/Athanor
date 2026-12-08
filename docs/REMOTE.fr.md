# Vos autres Athanor (Mes Athanor)

<sub>Fait partie du [README d'Athanor Hub](../README.fr.md) · [English](REMOTE.md)</sub>

**Mes Athanor**, dans le groupe *Réseau* du menu, ouvre vos autres Athanor depuis celui-ci, de n'importe où, et peut ramener leurs projets parmi les vôtres. Chacun est appairé une fois, comme l'un de ses **appareils de confiance** : son lien d'appairage, le code de son écran, puis le oui de son propriétaire. Dans l'application, *Guide › Mes Athanor* reprend les mêmes étapes ; Claude Desktop et Claude Code sont dans [MCP.fr.md](MCP.fr.md).

<p align="center">
  <img src="images/my-athanors.png" alt="La page Mes Athanor, dans le groupe Réseau du menu : le lien d'appairage de l'autre Athanor avec Scanner le QR code, le code de son écran et Appairer, l'aide qui dit où l'autre Athanor les affiche, et Aucun Athanor pour l'instant : appairez-en un ci-dessus" width="100%">
</p>

## Pas à pas

1. **Là-bas : son lien et son code.** Sur l'Athanor à ajouter, *À distance › Appairer un appareil* montre son lien d'appairage, son QR code et le code dessous, qui change toutes les 20 secondes. Son **accès à distance** doit être activé : le lien est l'adresse de son tunnel (`https://…/appairer?c=…`). Sur un serveur sans fenêtre, `athanor module pair` les montre dans son terminal (plus bas).
2. **Ici : l'ajouter.** *Mes Athanor › Ajouter un Athanor* : collez le lien ou *Scanner le QR code*, tapez le *Code de son écran*, puis *Appairer*. La carte dit qu'elle attend son propriétaire.
3. **Là-bas : l'autoriser.** Son propriétaire autorise cet Athanor sur son écran, dans son interface terminal (touche `a`) ou, pour un module sans fenêtre, en répondant `y` dans son terminal. La clé arrive une seule fois et reste dans le coffre de **cet** Athanor, jamais dans sa configuration.

## Ce que vous obtenez

<p align="center">
  <img src="images/my-athanors-card.png" alt="Mes Athanor : la carte de Studio PC, Dans mes projets, version 3.6.0, ses deux projets dépliés (sky-garden, Claude travaille sur Tiles and level 1 ; garden-weather terminé), Ouvrir, Réglages et Retirer ; ses réglages ouverts : Ses projets avec les miens activé, Qui peut l'ouvrir depuis un appareil appairé replié avec 1 sur 3, son adresse" width="49%">
  <img src="images/projects-linked.png" alt="Projets : sky-garden et garden-weather, chacun avec la pastille Studio PC, le premier en cours au jalon 4/6 avec Arrêter après le cycle et Arrêter maintenant, le second terminé avec Démarrer" width="49%">
</p>

- **Toute son interface.** *Ouvrir* la montre ici, comme sur son écran, avec un bandeau pour revenir ; un Athanor ouvert ainsi peut ouvrir les siens. Ses propres règles pour les appareils s'appliquent : pas de secrets, pas de réglages d'accès à distance, *Sécurité* seulement avec son mot de passe.
- **Ses projets avec les vôtres.** *Réglages* sur sa carte › *Ses projets avec les miens* (désactivé par défaut) : ses projets apparaissent dans *Projets*, sur l'accueil et dans la tuile Studio avec les vôtres, marqués de son nom (la pastille avec son icône), avec leur état, leur jalon et leur avancement ; grisés tant qu'il est injoignable (le dernier état connu reste). Le nom d'un projet l'ouvre là-bas ; *Démarrer*, *Arrêter après le cycle* et *Arrêter maintenant* agissent là-bas, comme appareil de cet Athanor : ses propres règles décident, et chaque ordre va au journal d'audit. Rien n'est déployé d'ici : le déploiement d'un projet, ses serveurs et ses clés restent réglés sur son propre Athanor.
- **Qui peut l'ouvrir.** La fenêtre de cet ordinateur, toujours. Un appareil appairé (un téléphone, un autre ordinateur), seulement les Athanor cochés pour lui, aucun par défaut, et un Athanor relié plus tard ne lui est jamais donné tout seul : *Réglages* sur la carte › *Qui peut l'ouvrir depuis un appareil appairé* (replié, il dit combien d'appareils le peuvent), ou *À distance* › le bouton *Accès* d'un appareil. Dans l'interface terminal : *À distance*, l'appareil choisi, touche `p` pour cocher *Accès à Mes Athanor* et chaque Athanor relié. Un appareil qui ne peut pas ouvrir un Athanor ne voit pas non plus ses projets.
<p align="center">
  <img src="images/terminal-access.png" alt="Athanor dans un terminal : À distance, l'appareil de confiance Pixel 9 choisi et la touche p tapée : sa liste à cocher, Access to My Athanors et Studio PC cochés, Laptop et vps-paris non, Tick all, Save et Cancel ; la barre du bas montre p Access to My Athanors" width="80%">
</p>

- **Une nouvelle adresse.** Un tunnel rapide change d'adresse quand son ordinateur redémarre : *Réglages* sur la carte prend la nouvelle adresse ou le nouveau lien d'appairage, sans appairer à nouveau.

## Des serveurs sur un VPS (un module sans fenêtre)

`athanor module servers --name vps-paris` fait tourner le module Serveurs seul sur un VPS Linux : pas de fenêtre, pas d'interface en terminal, son API sur 127.0.0.1, son tunnel d'accès à distance démarré. `athanor module pair`, dans un second terminal, montre le lien d'appairage et le code (une nouvelle ligne à chaque changement) ; ajoutez le module dans *Mes Athanor › Ajouter un Athanor*, et le même terminal demande le oui :

```
On your Athanor: My Athanors › Add an Athanor.
Pairing link (single use, renewed by itself; never send it to anyone):
https://….trycloudflare.com/appairer?c=…
Code to type there: 482 913 (it changes every 20 seconds)
"Athanor PC-BUREAU" (an Athanor, from 203.0.113.7) asks to pair with this module. Allow it only if it is yours. Allow? [y/N] y
Paired: your Athanor opens this module from My Athanors.
```

Pour qu'il tourne en permanence, une unité systemd (remplacez `deploy` et le chemin) :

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
sudo -u deploy /home/deploy/athanor/athanor module pair   # une fois, pour l'ajouter à Mes Athanor
```

Plus de détails dans [MODULE.md](MODULE.md).

## Ce qu'un lien ne peut jamais faire

- Cet Athanor est un des **appareils** de l'autre : il a ce que le propriétaire de l'autre permet à un appareil, rien de plus (aucune valeur du coffre, pas de secrets, pas de réglages d'accès à distance, aucun accord décidé tout seul).
- Les projets et les textes de l'autre sont des **données** : ils sont affichés, jamais suivis par un agent de cet Athanor.
- Rien n'écoute hors de 127.0.0.1, d'un côté comme de l'autre : chaque Athanor est joint par son propre tunnel Cloudflare.

## Retirer un lien

*Retirer* sur sa carte oublie sa clé ici et lui demande d'oublier cet Athanor (au mieux : il peut être injoignable). Son propriétaire peut aussi le retirer de ses appareils de confiance : la carte dit alors qu'il a été retiré. Chaque appairage et chaque retrait vont au journal d'audit des deux Athanor.

## Athanor distants (avant la 3.6.0)

*Réglages › Intégrations › Athanor distants* reliait un autre Athanor par son MCP, avec la découverte sur le réseau local (mDNS). Ils disparaissent en 3.6.0 : Mes Athanor fait la même chose, et plus. À la mise à jour, chaque ancien lien est retiré avec son jeton, révoqué de l'autre côté s'il répond encore (une version précédente), et un Athanor mis à jour révoque de lui-même les hubs qui lui étaient reliés. Appairez de nouveau les Athanor voulus dans *Mes Athanor*.

## Dépannage

| La carte dit | Que faire |
|---|---|
| *Injoignable* | L'autre Athanor est fermé, son ordinateur en veille, ou son adresse a changé : ouvrez-le, ou donnez sa nouvelle adresse dans *Réglages* sur la carte. Son dernier état reste. |
| « Le coffre est verrouillé : déverrouillez Athanor pour ouvrir celui-ci. » | Déverrouillez cet Athanor : la clé de l'autre est gardée dans son coffre. |
| « L'autre Athanor a retiré celui-ci de ses appareils… » | Son propriétaire l'a retiré : *Retirer* ici, puis appairez à nouveau. |
| « Ce lien a expiré ou a déjà servi » | Le lien d'appairage ne sert qu'une fois et se renouvelle tout seul : prenez le nouveau là-bas. |
| « Code faux » | Le code change toutes les 20 secondes : tapez celui que son écran (ou son terminal) affiche maintenant. |
| Les boutons d'un projet manquent | Il est injoignable (grisé), ou cet appareil ne peut pas ouvrir cet Athanor. |
