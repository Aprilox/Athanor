<p align="center">
  <img src="docs/images/logo.svg" width="112" height="112" alt="Logo Athanor Hub">
</p>

<h1 align="center">Athanor Hub</h1>

<h3 align="center">Un seul hub sur votre PC : Claude Code, sur Claude ou l'IA de votre choix, construit vos projets, les met en ligne, et ne détient jamais les clés.</h3>

<p align="center">
  <i>L'athanor était le four des alchimistes, conçu pour brûler des jours entiers sans s'éteindre et sans que personne ne le surveille.</i>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-PolyForm%20Strict-5fe3c1?style=flat-square" alt="Licence PolyForm Strict"></a>
  <img src="https://img.shields.io/badge/plateforme-Windows%2010%2F11%20%C2%B7%20Linux%20%C2%B7%20macOS-1b2430?style=flat-square" alt="Windows 10/11, Linux et macOS">
  <a href="https://claude.com/claude-code"><img src="https://img.shields.io/badge/moteur-Claude%20Code-d97757?style=flat-square" alt="Fonctionne avec Claude Code"></a>
  <img src="https://img.shields.io/badge/app-Go%20%C2%B7%20un%20seul%20fichier-7fd8ee?style=flat-square" alt="Application Go en un seul fichier">
  <img src="https://img.shields.io/badge/interface-6%20langues-7c8da1?style=flat-square" alt="6 langues">
</p>

<p align="center">
  <a href="#ce-quil-permet-de-faire"><b>Ce qu'il permet</b></a> ·
  <a href="#démarrage-rapide"><b>Démarrage rapide</b></a> ·
  <a href="#guides"><b>Guides</b></a> ·
  <a href="#la-sécurité-en-bref"><b>Sécurité</b></a> ·
  <a href="docs/FAQ.fr.md"><b>FAQ</b></a> ·
  <a href="docs/releases/5.4.0.md"><b>Nouveautés</b></a> ·
  <a href="README.md"><b>English</b></a>
</p>

> [!NOTE]
> **Depuis la 4.0.0, Athanor fonctionne avec d'autres IA, pas seulement Claude.** Claude Code reste le moteur ; l'IA derrière lui peut maintenant venir de n'importe quel fournisseur, avec n'importe quel modèle capable d'appeler des outils, du moment que son API parle l'un de ces deux formats :
> - **Le format de Claude (compatible Anthropic) :** Claude Code parle directement au service. DeepSeek, Kimi, GLM (Z.ai), MiniMax, Qwen, OpenCode, OpenRouter pour les modèles de Claude, et Ollama ou LM Studio sur votre propre ordinateur.
> - **Le format d'OpenAI (compatible OpenAI, Chat Completions) :** par un traducteur intégré à Athanor, qui tourne sur votre ordinateur et envoie votre clé directement au service. OpenAI (GPT), Google Gemini, Groq, xAI, et OpenRouter pour tous ses autres modèles.
> - **Tout autre service** qui parle l'un d'eux : ajoutez-le avec son adresse et ses modèles.
>
> Il faut une clé API (ou Ollama, LM Studio) : un abonnement ChatGPT n'en donne pas.
>
> **Athanor est conçu d'abord pour Claude.** Toute l'application est pensée et testée avec lui, et fonctionne pleinement avec Claude. Les autres IA sont encore en test : un modèle moins à l'aise avec les outils, ou à petit contexte, peut trébucher, et des bugs sont possibles. Tout signalement est le bienvenu en [issue](https://github.com/Aprilox/Athanor/issues). [Nouveautés de la 4.0.0](docs/releases/4.0.0.md). Dans ces pages, *Claude* désigne l'IA au travail : Claude Code, sur Claude ou sur l'IA choisie dans *Réglages → IA → Connexions IA*.

<p align="center">
  <a href="https://github.com/Aprilox/Athanor/releases/latest"><img src="https://img.shields.io/badge/T%C3%A9l%C3%A9charger-Windows%20%C2%B7%20Linux%20%C2%B7%20macOS-5fe3c1?style=for-the-badge" alt="Télécharger pour Windows, Linux et macOS"></a>
</p>

<p align="center">
  <img src="docs/images/hub.png" alt="La page d'accueil d'Athanor Hub : à gauche, le menu en groupes (Travail, Construire, Réseau) avec Chercher… et Ctrl K en haut et Arrêt d'urgence en bas ; au milieu, l'assistant, qui dit où en est chaque projet et ce qui vous attend, puis propose d'arrêter tout le groupe sur une carte avec Lancer, Modifier et Refuser, avec ses options et son modèle sous le champ ; à droite, la mission qui attend votre réponse et les projets en cours, chacun avec ses jalons faits" width="100%">
</p>

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/code-sky.png" alt="Le Suivi d'un projet en cours de travail : Le code à côté de l'Avancement, en direct : le point du chef sur un fichier de src avec un sous-agent critic relié à lui par un pointillé, le travailleur parallèle M7 sur ses propres fichiers, des étoiles pointillées pour les fichiers écrits mais pas encore commités, le dernier commit sous le ciel avec Rejouer et le son coupé ; l'Avancement avec sa projection et ses attentes du quota ; la Consommation en dessous" width="100%"><br><sub><b>Le code</b>, à côté de l'Avancement : le projet rejoué depuis son premier commit, et son final une fois livré.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/milestones.png" alt="La fenêtre Jalons et preuves : cinq jalons faits avec le nombre d'images de chacun ; M3 ouvert avec ses fichiers, ses tests, son temps de travail et sa part du quota de la semaine, ce qui a changé en trois lignes, puis l'écran d'accueil avant et après, sur l'ordinateur ou le téléphone" width="100%"><br><sub><b>Jalons et preuves</b> : chaque jalon fait avec ses chiffres et ses écrans avant et après.</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/mission-group.png" alt="La page d'une mission multi-projet, sur son onglet Suivi : le nom Neighbourhood library, marqué Bêta et En cours, avec Arrêter le groupe, Modifier, Les essayer ensemble et Supprimer en dessous ; le but, replié ; une question du chef principal avec son champ de réponse ; les trois projets avec leur avancement, ce dont chacun a besoin, Arrêter et Délier ; puis les Serveurs de calcul, marqués Bêta, avec Lier un serveur et à quoi sert ce serveur" width="100%"><br><sub><b>Plusieurs projets, une mission</b> (bêta) : chacun avec son dépôt et son pilote, sous un chef principal.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/mission-chat.png" alt="L'onglet Discuter avec le chef principal : une question sur les projets, la réponse avec deux propositions, puis une carte avec une demande pour chaque projet et le changement du contrat commun, et Envoyer aux projets ; le modèle se choisit sous le champ" width="100%"><br><sub><b>Discuter avec le chef principal</b> : réfléchir à un changement, puis l'envoyer aux projets en un clic.</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/images/compute-server.png" alt="La fiche d'un serveur de calcul : son adresse, comment Athanor s'y connecte, Connecter, Actualiser, Couper la connexion par mot de passe et Durcir ce serveur ; puis la carte Serveur de calcul, marquée Bêta, avec à quoi sert ce serveur, les deux projets qui l'utilisent, son état (Disponible, son système, ses cœurs, sa mémoire, Docker prêt) et les deux contrôles qu'il exécute, chacun avec son projet, sa durée et sa sortie en direct, avec le défilement automatique" width="100%"><br><sub><b>Un serveur de calcul</b> (bêta) : les tests, Docker et les compilations y tournent, en direct, et votre PC reste libre.</sub></td>
    <td width="50%" valign="top"><img src="docs/images/servers.png" alt="Page Serveurs : quatre cartes de serveur, chacune avec son état (Joignable, Injoignable, En attente de sa clé), son utilisateur et son adresse, ses processeurs, sa mémoire, son disque et son réseau en direct, ce qui y tourne et Connecter" width="100%"><br><sub><b>Vos serveurs</b> : chacun avec sa charge en direct, ses projets et son terminal.</sub></td>
  </tr>
</table>

Athanor Hub est un **hub** : un seul programme, une seule fenêtre, d'où vous pilotez des **modules** qui travaillent ensemble, sans jamais accéder aux données ni aux secrets les uns des autres. **Studio** lance [Claude Code](https://claude.com/claude-code) cycle après cycle sur votre propre PC, avec votre propre abonnement Claude ou l'IA de votre choix, jusqu'à la livraison d'un jeu, d'un site, d'une application ou d'un outil. **Serveurs** prépare votre VPS, son DNS et ses certificats, et met en ligne ce que Studio construit. Le **coffre** garde chaque clé chiffrée et ne donne à chaque projet que ce que vous lui accordez. Une seule phrase sur la page d'accueil peut tous les mettre au travail :

> *Fais un site pour la boulangerie Martin et mets-le en ligne sur martin.fr sur mon VPS.*

Athanor répond par une **carte** : le projet que Studio va construire, avec son dossier, et son déploiement (le serveur, l'adresse, les clés d'API dont il a besoin, le plan avec vos mots, quand déployer). Vous appuyez sur **Lancer**. Votre VPS est préparé pendant que le site se construit, le premier déploiement se fait tout seul, puis le projet passe en ligne au moment que vous avez choisi, après chaque jalon ou à la livraison, et est vérifié de l'extérieur. L'IA demande ; Athanor agit avec la clé, qu'il ne remet jamais. Vous pouvez fermer l'application, la verrouiller ou aller dormir : le four continue de brûler.

> [!NOTE]
> **La 3.0 est un tournant.** Athanor était un pilote qui construisait un projet avec Claude ; il devient un hub qui prépare et fait aussi tourner vos serveurs (un pilote serveurs autonome, un déploiement décidé par votre plan), garde chaque clé hors de portée de l'IA, et relie le tout en missions, depuis votre ordinateur ou votre téléphone. Le Studio marche toujours seul, comme avant. [Nouveautés de la 3.0.0](docs/releases/3.0.0.md).

> [!NOTE]
> Athanor est un projet indépendant à source disponible. Il n'est ni affilié à Anthropic ni approuvé par Anthropic. Il pilote la commande officielle Claude Code avec votre propre abonnement Claude, ou avec la clé du service d'IA que vous avez choisi. Le programme, ses fichiers de téléchargement et son dossier de données gardent le nom *Athanor* : chaque ancien Athanor se met à jour vers Athanor Hub tout seul.

---

## Ce qu'il permet de faire

- **Construire un projet entier pendant que vous faites autre chose.** Décrivez un jeu, un site, une app ou un outil avec vos mots. Claude Code travaille cycle après cycle, jalon après jalon, teste et committe, des heures ou des jours, jusqu'à la livraison : limites d'usage, erreurs, redémarrages et nuits compris.
- **Voir ce qui a été construit, jalon après jalon.** Chaque jalon fait garde ses preuves : ses chiffres et ses écrans avant et après, pris dans la vérification du projet lui-même, sans dépenser de quota. *Le code* dessine le projet en un ciel de fichiers qui grandit commit après commit, et *Rejouer* le rejoue depuis le premier commit. *Livraison* met en forme le rapport final de chaque livraison, ses alertes d'abord.
- **Aller plus vite, ou dépenser moins.** Le mode parallèle met jusqu'à 10 ouvriers sur des jalons indépendants à la fois, le mode éco ménage le quota, le mode fast garde la vérification complète pour la fin, le mode hybride (bêta) laisse Claude placer les zones de test dans le plan ; plusieurs ordinateurs peuvent même construire un projet ensemble, par son dépôt GitHub.
- **Garder votre PC libre (bêta).** Donnez un serveur à un projet ou à une mission, dites avec vos mots à quoi il sert, et Claude y lance ses tests, ses conteneurs Docker et ses compilations ; s'il s'éteint, le travail continue sur votre PC. Voir [Un serveur de calcul](docs/SERVERS.fr.md#un-serveur-de-calcul).
- **Tirer le meilleur de votre quota.** Plusieurs abonnements et clés API Claude, chacun avec son quota sous les yeux et ses propres limites ; chaque projet coche ceux qu'il peut utiliser, dans son ordre, et son quota intelligent utilise d'abord celui dont la semaine repart le plus tôt.
- **D'autres IA aussi.** À côté de vos abonnements Claude, une connexion IA vers DeepSeek, GPT, Gemini, Kimi, GLM, Qwen, MiniMax, Groq, xAI, OpenRouter, OpenCode, ou Ollama et LM Studio sur votre propre PC, ou tout service qui parle le format d'OpenAI ou celui de Claude : Claude Code reste le moteur, avec les mêmes outils, serveurs MCP et skills, et une recherche web donnée quand l'IA n'en a pas. Chaque service est un fichier JSON dans [`apis/`](apis/README.md), ouvert aux corrections et aux pull requests ; une clé refusée ou sans crédit passe en rouge dans les Réglages, et la connexion suivante du projet prend le relais.
- **Une vraie équipe, de vrais outils.** Un chef de projet avec des éclaireurs, un architecte, des développeurs, un testeur et un critique ; des skills et des serveurs MCP d'un catalogue vérifié ; les logiciels de votre PC (Unreal Engine, Blender, le SDK Android, Docker) par une passerelle contrôlée.
- **Le mettre en ligne sur vos propres serveurs.** Ajoutez un VPS : Athanor le lit, le prépare, règle son DNS et son HTTPS par Cloudflare, déploie après chaque jalon ou à la livraison, vérifie le site toutes les 15 minutes et revient à la version précédente en un clic.
- **Gérer vos serveurs en le demandant.** Une mission sur des serveurs seuls (*installe nginx sur web-1 et PostgreSQL sur db-1, et relie-les*) : un pilote des serveurs la découpe en jalons, propose chaque changement et vous demande avant tout ce qui est risqué, ou travaille seul si vous l'y autorisez.
- **Construire plusieurs projets qui travaillent ensemble (bêta).** Un panel et son daemon, une API et ses applis, chacun dans son dépôt : un chef principal découpe votre but, écrit comment ils se parlent et tranche leurs questions, et chaque projet a son pilote.
- **Garder chaque clé hors de portée de l'IA.** Clés d'API, jetons et clés SSH vivent dans un coffre chiffré ; chaque projet reçoit exactement les clés que vous cochez ; l'IA demande, Athanor agit avec la clé, et chaque action va dans un journal d'audit.
- **Tout suivre, de partout.** Une page d'accueil et une cloche pour tout ; votre téléphone, appairé par un code, s'ouvre sur *Projets* et vous prévient quand Claude a besoin de vous ou qu'un projet est livré (sur Android, les boutons de la notification y répondent) ; *Mes Athanor* ouvre vos autres Athanor, un portable ou un VPS, depuis celui-ci ; Claude Desktop peut piloter Athanor par son MCP.
- **Ce que Claude ne peut pas faire, il vous le demande.** Créer un compte, payer, un code reçu par SMS deviennent des tâches aux étapes précises dans *Pour vous*, pendant que Claude continue le reste.
- **Tout retrouver, à votre goût.** *Chercher…* ou Ctrl K trouve une page, un réglage, une action ou un mot du journal ; les Réglages tiennent en six catégories (Général, IA, Pilotes, Sécurité, Cet ordinateur, Intégrations) ; six langues et dix palettes, dont Verre.

---

## Les modules

| Module | Ce qu'il fait | Où |
|---|---|---|
| **[Le hub](docs/HUB.fr.md#le-hub)** | La page d'accueil : une conversation avec un assistant qui connaît Athanor, une tuile par module avec ses chiffres en direct, ce qui est en cours et ce qui vous attend. Une seule cloche pour toutes les alertes, une page *Projets* pour tout ce qui est en cours, le menu en groupes (Travail, Construire, Réseau), *Chercher…* ou Ctrl K pour aller partout, un Guide et un court tutoriel pour chaque partie. | *Accueil*, *Projets* |
| **[Studio](docs/STUDIO.fr.md#studio--les-projets-que-claude-construit)** | Les projets que Claude construit, jalon après jalon : plan, équipe de sous-agents, modes parallèle, éco, fast et hybride, plusieurs ordinateurs sur un même projet, quota intelligent, skills et serveurs MCP, GitHub, tâches pour vous. Le *Suivi* de chaque projet montre *Le code* à côté de l'*Avancement*, avec *Rejouer*, et ses jalons avec leurs preuves ; *Livraison* garde le rapport de chaque livraison. | *Studio* |
| **[Coffre et accès](docs/VAULT.fr.md#coffre-et-accès)** | Vos clés, jetons et réglages, chiffrés et classés dans vos propres catégories. *Collez* un bloc `.env` et chaque clé est reconnue ; *Tester* la vérifie auprès de son propre service. Cochez une clé pour un projet (ou glissez-la) : le pilote reçoit exactement cela. | *Coffre*, *Studio › Plus › Accès* |
| **[Serveurs](docs/SERVERS.fr.md#serveurs)** | Vos VPS et serveurs maison : une fiche lue en une minute, un agent d'exploitation qui propose des plans que vous acceptez, DNS et HTTPS Cloudflare, des déploiements avec retour arrière en un clic, des bilans de santé toutes les 15 minutes, et des serveurs de calcul (bêta) pour les tests et les compilations de vos projets. | *Serveurs* |
| **[Missions](docs/HUB.fr.md#missions)** | Un seul formulaire relie un projet Studio, ses serveurs et ses clés API, seulement des serveurs, ou plusieurs projets liés sous un chef principal : ce qu'il faut faire, le projet, le serveur avec un choix parmi trois (*A besoin de moi*, *Autonome avec l'IA* ou *Autonomie totale*), la clé ; *Lancer*. Chaque mission a son cadre : le projet et ses jalons, le serveur et son état (terminal, arrêter, relancer), la clé ; pause, arrêt, reprise, modification et suppression dans tout état. | *Missions* |
| **[Déploiement et approbations](docs/SERVERS.fr.md#déploiement-et-approbations)** | Chaque projet a un onglet *Déploiement* : un serveur, une adresse, un plan avec vos mots et quand déployer ; Athanor prépare le serveur et met le projet en ligne. Chaque demande d'un agent vous parvient sous forme d'approbation ; tout est écrit dans un journal d'audit chaîné ; un bouton rouge arrête tout. | *Studio › Déploiement*, *Studio › Plus › Pour vous*, *Journal d'audit* |
| **[Mes Athanor et MCP](docs/REMOTE.fr.md)** | *Mes Athanor* ouvre vos autres Athanor (un portable, un VPS qui fait tourner Serveurs seul) depuis celui-ci et peut ramener leurs projets parmi les vôtres ; Claude Desktop ou Claude Code pilotent Athanor par son MCP. Toujours appairé par un code **et** votre accord à l'écran. | *Mes Athanor*, *Réglages › Intégrations* |

Chaque module garde ses propres données (`modules/<nom>/` dans le dossier d'Athanor) et ne parle aux autres que par le hub, qui vérifie, journalise et vous demande quand c'est important. *Guide › Se repérer* en fait le tour, dans la fenêtre et dans le [terminal](docs/HUB.fr.md#dans-un-terminal).

---

<p align="center">
  <img src="docs/images/modules.svg" alt="Les modules : vous, les clients MCP et vos autres Athanor joignent le hub, toujours après appairage ; le hub tient le coffre et vérifie chaque lien ; Studio et Serveurs gardent chacun leur dossier et ne se parlent jamais directement" width="100%">
</p>

## Démarrage rapide

**Il faut :** Windows 10/11, Linux ou macOS, et une IA : un abonnement Claude (Pro, Max ou Team) ou une clé API Claude, ou la clé d'un autre service d'IA (DeepSeek, GPT, Gemini…), ou Ollama ou LM Studio sur votre propre ordinateur, gratuits et sans clé.

### 1. Récupérer Athanor

Un seul fichier (une image disque sur le Mac). Depuis la [**dernière version**](https://github.com/Aprilox/Athanor/releases/latest) :

| Votre système | Téléchargement |
|---|---|
| **Windows 10 / 11** | [**Athanor-Windows-x64.exe**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Windows-x64.exe) (un PC ARM, Snapdragon… : [Athanor-Windows-ARM64.exe](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Windows-ARM64.exe)) |
| **macOS** 11 ou plus récent | [**Athanor-macOS.dmg**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-macOS.dmg) : **Athanor.app**, pour les Mac Apple Silicon comme Intel ; voir [macOS, pas à pas](#macos-pas-à-pas) |
| **Linux** | [**Athanor-Linux-x64**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Linux-x64) (un PC ARM : [Athanor-Linux-ARM64](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-Linux-ARM64)) |

Gardez le fichier où vous voulez (sur le Bureau, par exemple ; sur le Mac, Athanor.app dans *Applications*) : c'est lui qui ouvre Athanor, et il n'écrit jamais rien à côté de lui.

> [!TIP]
> Windows SmartScreen peut afficher *« Windows a protégé votre ordinateur »* au premier lancement, parce que l'application n'est pas signée. Cliquez sur *Informations complémentaires → Exécuter quand même*.

### 2. Premier lancement

La première fois, Athanor dit où il va ranger ses fichiers et demande avant d'écrire quoi que ce soit (*Non* : il se ferme, rien n'a été écrit) :

| Système | Dossier d'Athanor |
|---|---|
| Windows | `%LOCALAPPDATA%\Athanor` |
| Linux | `~/.local/share/athanor` |
| macOS | `~/Library/Application Support/Athanor` |

Tout ce qui est à lui y va : sa copie de l'exécutable, ses réglages et votre jeton, ses journaux, les outils qu'il installe. Dans vos projets, il n'ajoute qu'un dossier `.athanor/`.

**Windows**

1. Double-cliquez sur **`Athanor-Windows-x64.exe`**, puis *Oui*. Choisissez la langue, l'endroit du raccourci (le Bureau par défaut), la palette et l'accent : le guide du premier démarrage vous accompagne ensuite.
2. **Installer** : une installation neuve démarre en **Windows natif** (rien d'autre à installer : *Tout installer* pose Git pour Windows, Python, Node.js, quelques petits outils et Claude Code pour Windows). Pour Claude dans une barrière, ouvrez l'onglet **WSL** d'*Installation & santé* : *Tout installer* y installe WSL2, Claude Code et la barrière (Linux demande un mot de passe une fois ; la toute première fois, un redémarrage peut être nécessaire, ouvrez ensuite « Ubuntu » une fois pour créer votre utilisateur et relancez l'installation). Une courte visite montre ensuite le mode, *Installation & santé*, un nouveau projet et *Démarrer*.
3. **Se connecter** : *Installation & santé* → *Tout vérifier*. Sur la ligne *Jeton et accès au modèle*, cliquez sur *Réparer* : une fenêtre vous connecte à votre compte Claude. Collez le jeton dans *Réglages → IA → Connexions IA*, puis *Ajouter*. Une autre IA à la place : *Autre service d'IA* au même endroit, sa clé, puis *Ajouter*.
4. **Facultatif, recommandé** : *Installation & santé* → *Droits administrateur pour les installations* → *Réparer*. Windows vous demande votre accord **une seule fois** ; Claude n'aura plus jamais besoin d'un clic UAC.
5. **Ajouter un projet** : un nom, son dossier (existant ou à créer, sur n'importe quel disque) et ce que vous voulez. Les technologies sont libres sauf si vous en imposez. ✨ *Améliorer avec Claude* transforme quelques mots en une demande complète ; vous pouvez revenir à la vôtre.
6. **Démarrer.** Ajoutez d'autres projets de la même façon et faites-les tourner en même temps.
7. **GitHub** (facultatif) : *Réglages → Intégrations → GitHub → Se connecter à GitHub*, une fois ; ensuite *Gérer → GitHub* lie chaque projet à un dépôt (voir [GitHub](docs/STUDIO.fr.md#github) plus bas, et le *Guide* de l'application).

**Linux** (tout tourne nativement, sans WSL)

```bash
chmod +x Athanor-Linux-x64    # une fois : un fichier téléchargé n'est pas encore exécutable
./Athanor-Linux-x64           # l'application, dans une fenêtre d'application de Chrome/Edge/Chromium, sinon votre navigateur
./Athanor-Linux-x64 tui       # un ordinateur sans écran (en SSH : d'elle-même) : son état, et l'appairage du téléphone
```

Puis *Installation & santé* → *Tout installer* (Claude Code, la barrière et les outils ; Linux demande votre mot de passe une fois), le jeton (ou la clé d'une autre IA) dans *Réglages → IA → Connexions IA*, un projet et *Démarrer*, comme sous Windows (étapes 3, 5 et 6).

#### macOS, pas à pas

1. Téléchargez [**Athanor-macOS.dmg**](https://github.com/Aprilox/Athanor/releases/latest/download/Athanor-macOS.dmg). Ouvrez l'image disque, glissez **Athanor.app** dans *Applications*, puis éjectez l'image disque.
2. Ouvrez Athanor.app (double-clic). La première fois, macOS dit qu'il ne peut pas vérifier l'application, parce qu'elle n'est pas signée par Apple : cliquez sur *Terminé*, ouvrez *Réglages Système → Confidentialité et sécurité*, descendez jusqu'à *« Athanor » a été bloqué* et cliquez sur **Ouvrir quand même**, puis votre mot de passe. Une seule fois.
3. *Créer* : le dossier d'Athanor est créé, puis sa fenêtre s'ouvre. Juste après la langue, elle propose un raccourci dans *Applications* : l'Athanor.app téléchargé ne sert alors plus.
4. *Installation & santé* → *Tout installer*, *Tout vérifier*, puis la ligne *Jeton* → *Réparer*, et collez le jeton dans *Réglages → IA → Connexions IA* (ou la clé d'une autre IA, sous *Autre service d'IA*).
5. Ajoutez un projet et *Démarrer*.

Ce que *Tout installer* met sur le Mac, sa fenêtre et sa barrière : [macOS en détail](docs/REFERENCE.fr.md#macos-en-détail).

### 3. Vos dix premières minutes

1. **L'accueil.** Athanor s'ouvre sur son hub. Posez à l'assistant n'importe quelle question sur Athanor, ou dites ce que vous voulez faire : il propose une carte, et rien ne démarre avant que vous appuyiez sur *Lancer*. *Chercher…* en haut du menu (ou Ctrl K) trouve une page, un réglage ou une action. Le **?** à côté de la cloche ouvre le Guide ; chaque module (Accueil, Studio, Coffre, Serveurs) montre une courte visite à votre première venue, à rejouer depuis *Guide › Tutoriels*.
2. **Un mot de passe.** *Réglages → Sécurité → Verrouiller*. Il verrouille l'application, protège les clés de serveurs du coffre et est redemandé à chaque approbation : définissez-le avant d'ajouter un serveur. Pas encore défini ? La première action qui en a besoin (donner une clé à un projet, par exemple) vous demande de le choisir sur place.
3. **Le coffre.** *Coffre → Coller* : un bloc `.env`, un jeton ou une configuration MCP. Athanor reconnaît chaque clé et la garde chiffrée ; *Tester* la vérifie auprès de son propre service. Les clés de vos projets existants y sont déjà (importées au premier démarrage, rien n'a changé pour leurs pilotes).
4. **Un projet.** *Studio → Nouveau projet* : un nom et ce que vous voulez, avec vos mots ; le dossier vous est proposé (✨ *Améliorer avec Claude* transforme quelques mots en une demande complète), puis *Démarrer*. Son *Suivi* montre le travail (*Avancement*, *Le code*, les jalons avec leurs preuves) ; son onglet *Accès*, sous *Plus*, dit quelles clés du coffre le pilote reçoit.
5. **Facultatif : un serveur.** *Serveurs → Ajouter un serveur* : son adresse, puis son empreinte à confirmer, puis une clé. Sa fiche apparaît une minute plus tard. Essayez d'abord sur un serveur sans importance ([docs/SERVEUR_DE_TEST.md](docs/SERVEUR_DE_TEST.md)).
6. **Facultatif : le mettre en ligne.** L'onglet *Déploiement* du projet : choisissez le serveur et l'adresse, dites avec vos mots ce qu'il faut installer, et enregistrez. Ou dites-le sur l'*Accueil*, en une phrase qui nomme le projet et le serveur avec `@` : vérifiez la carte et *Lancer*.

### 4. Mettre à jour

**Depuis l'application** : quand une nouvelle version sort, un bouton *Mettre à jour (X.Y.Z)* apparaît en haut de la fenêtre (Athanor regarde à son ouverture ; *Réglages → Général → Version* → *Chercher une mise à jour* regarde tout de suite, et peut ne plus regarder à l'ouverture ; *Historique des versions* y montre ce qu'a apporté chaque version). *Mettre à jour maintenant* télécharge le fichier de votre système, le vérifie avec les empreintes de la version, puis Athanor se ferme, met la nouvelle version en place et se rouvre. Les pilotes en cours continuent.

**À la main** : fermez Athanor, téléchargez le nouveau fichier et ouvrez-le : il met à jour le dossier d'Athanor de la même façon. Sur le Mac, Athanor.app se télécharge une seule fois : ses mises à jour viennent ensuite de l'application (un Athanor.app plus ancien ouvre l'Athanor plus récent gardé dans son dossier).

Votre jeton, vos réglages, vos projets, `logs/` et `tools/` ne sont jamais touchés par une mise à jour ([ce qu'une mise à jour garde et nettoie](docs/REFERENCE.fr.md#ce-quune-mise-à-jour-garde)).

<details>
<summary><b>Le compiler soi-même</b> (depuis le code source)</summary>

Avec [Go](https://go.dev/dl/) 1.27.4 ou plus (Go 1.21 ou plus télécharge seul la 1.27.4 ; pas de Go ? `winget install GoLang.Go`, `sudo apt install golang-go` ou `brew install go`) :

```bash
git clone https://github.com/Aprilox/Athanor.git
cd Athanor/app
go run . build
```

Pareil sous Windows (PowerShell), Linux et macOS : cela construit `Athanor.exe` et `athanor` dans le dossier `Athanor`, chacun portant tout ce que porte une version publiée. Lancée là, une copie du code source est son propre dossier d'outil (son `template/` est utilisé tel quel) ; mettez-la à jour avec `git pull` puis à nouveau `go run . build`. `go run . build --all` compile tous les systèmes dans `dist/`, les fichiers que publie une version, et `dist/Athanor.app` (les deux exécutables Mac en un). L'application n'utilise que la bibliothèque standard de Go et quatre paquets embarqués (la fenêtre WebView2 sous Windows, l'icône du Dock sur le Mac) : une fois les sources sur votre disque, la compilation ne demande aucun accès réseau.
</details>

---

## Guides

| Guide | Ce que vous y trouvez |
|---|---|
| [Le hub](docs/HUB.fr.md) | L'accueil et *Projets*, s'y retrouver, les missions, l'assistant d'accueil, l'accès à distance depuis un téléphone, les clients MCP et *Mes Athanor*, l'interface terminal |
| [Studio](docs/STUDIO.fr.md) | Comment le pilote construit un projet jalon après jalon : modes parallèle, éco et fast, économiser le quota, plusieurs ordinateurs, l'équipe, les pages (*Le code*, les preuves des jalons, *Livraison*), GitHub, ce que Claude peut faire ou non |
| [Coffre et accès](docs/VAULT.fr.md) | Le coffre chiffré et les clés que reçoit chaque projet |
| [Serveurs et déploiement](docs/SERVERS.fr.md) | Ajouter un serveur, l'agent ops et ses plans, le déploiement d'un projet, les approbations, le journal d'audit et l'arrêt d'urgence |
| [Modèle de sécurité](docs/SECURITY.fr.md) | Contre quoi Athanor protège et contre quoi non, les huit règles et comment chacune est prouvée, la barrière |
| [Référence](docs/REFERENCE.fr.md) | Chaque réglage, les commandes sans l'app, le dossier d'Athanor, le dépôt, la publication |
| [FAQ et dépannage](docs/FAQ.fr.md) | Le coût, le quota, les mises à jour, et les solutions aux problèmes courants |

Pour aller plus loin : [les déploiements](docs/DEPLOY.fr.md), [les missions](docs/MISSIONS.fr.md), [Cloudflare](docs/CLOUDFLARE.md), [les clients MCP](docs/MCP.fr.md), [les Athanor distants](docs/REMOTE.fr.md), [le module Serveurs seul](docs/MODULE.md), [un serveur de test](docs/SERVEUR_DE_TEST.md), [une nouvelle machine](docs/MACHINE_NEUVE.md) ; les nouveautés de chaque version : [docs/releases](docs/releases/). Dans l'app, le *Guide* couvre les mêmes sujets, dans chaque langue.

---

## La sécurité en bref

Chaque garde est dans le code d'Athanor lui-même, jamais dans une consigne donnée à Claude : elle tient même si un agent obéit à un attaquant.

- **Les clés restent hors de portée de l'IA.** L'agent d'un projet ne reçoit que les clés que vous lui avez données ; les clés des serveurs et les jetons d'infrastructure ne quittent jamais Athanor : l'IA demande, Athanor agit avec la clé.
- **Le coffre est chiffré** (AES-256-GCM) et s'ouvre avec votre mot de passe ; tant qu'il est verrouillé, aucune action d'infrastructure ne part.
- **La production et les actions destructrices vous attendent**, avec le mot de passe d'Athanor, et chaque action entre modules va dans un journal d'audit dont la chaîne montre toute modification.
- **Rien n'écoute sur le réseau** hors de `127.0.0.1` : l'accès à distance passe par un tunnel, vers des appareils appairés par un code et votre accord à l'écran.
- **Claude travaille dans une barrière** (bubblewrap et seccomp sous Linux et WSL, Seatbelt sous macOS) et n'écrit que dans le projet ; le mode Windows natif n'en a pas, et le dit.

Les huit règles, comment chacune est testée, et ce contre quoi Athanor ne protège pas : [Modèle de sécurité](docs/SECURITY.fr.md). Une vulnérabilité ? Ouvrez plutôt une [alerte de sécurité privée](https://github.com/Aprilox/Athanor/security/advisories/new) qu'une issue publique.

---

## Contribuer

Les issues et pull requests sont les bienvenues. Avant d'en ouvrir une :

- `cd app && go vet . && GOOS=windows go vet .` doit passer, ainsi que `go test ./...`.
- Les commentaires et les textes de l'interface sont en anglais. Certains identifiants internes sont en français, parce que le projet a commencé en français ; gardez les noms existants quand vous les touchez. Les nouveaux textes d'interface passent par `t()` et reçoivent leurs traductions dans [`app/static/i18n.js`](app/static/i18n.js).

## Remerciements

- [Claude Code](https://claude.com/claude-code), qui fait le vrai travail.
- [Ponytail](https://github.com/dietrichgebert/ponytail) de Dietrich Gebert (MIT), dont Athanor embarque les règles (`app/ponytail.go`), et [RTK](https://github.com/rtk-ai/rtk) (Apache 2.0), téléchargé à l'installation, qui compresse les sorties de commandes.
- [CLASP](https://github.com/jedarden/CLASP) de jedarden (MIT), dont le traducteur, copié dans `app/third_party/clasp` avec sa licence, permet à Claude Code de parler aux services d'IA qui ne connaissent que le format d'OpenAI.
- Le serveur MCP de recherche web d'[Exa](https://exa.ai) ([exa-mcp-server](https://github.com/exa-labs/exa-mcp-server), MIT), à `mcp.exa.ai`, donné à une IA sans recherche web à elle.
- [VirtualDesktop](https://github.com/MScholtes/VirtualDesktop) de Markus Scholtes (MIT), compilé au premier usage : solution de secours quand le bureau « Claude » ne peut pas être créé (fenêtres déplacées sur un bureau virtuel).
- [go-webview2](https://github.com/jchv/go-webview2) (MIT) pour la fenêtre Windows, [purego](https://github.com/ebitengine/purego) (Apache 2.0) pour l'icône du Dock sur le Mac, et [bubblewrap](https://github.com/containers/bubblewrap) pour la barrière.
- [cloudflared](https://github.com/cloudflare/cloudflared) (Apache 2.0), téléchargé au premier usage, pour le tunnel de l'accès à distance, et [rsc.io/qr](https://github.com/rsc/qr) (BSD-3-Clause) pour ses QR codes.
- [xterm.js](https://github.com/xtermjs/xterm.js) et son module d'ajustement (MIT), copiés dans `app/static/xterm` avec leur licence, qui dessinent le terminal des serveurs.
- Les paquets Go [x/crypto](https://pkg.go.dev/golang.org/x/crypto) et [x/sys](https://pkg.go.dev/golang.org/x/sys) (BSD-3-Clause), pour les connexions SSH aux serveurs et les appels système.

## Licence

© 2026 Aprilox. Tous droits réservés. Athanor est à source disponible, pas open source : toutes ses versions sont sous la [licence PolyForm Strict 1.0.0](https://polyformproject.org/licenses/strict/1.0.0) avec des conditions en plus : une autorisation supplémentaire et une mention obligatoire ([LICENSE](LICENSE), dont le texte anglais fait foi ; ce qui suit en est un résumé).

- **Utilisation libre**, pour tout usage non commercial (personnel, loisir, étude, recherche, enseignement, associations…), et pour un usage commercial quand il est gratuit (personne ne paie pour le logiciel, son accès ou son utilisation) et que ce que vous créez avec n'est pas destiné à être vendu (travail pour un client payant compris).
- **Mention obligatoire** : tout projet créé ou modifié avec Athanor porte la ligne *Made with Athanor (https://github.com/Aprilox/Athanor), created by Aprilox.* dans son README et dans un fichier `NOTICE` à la racine de son code, gardée dans toute copie partagée ou publiée. Les fichiers qu'Athanor écrit dans un projet (ses guides dans `.athanor/`) peuvent être publiés avec lui, sans modification.
- **Sur demande** : le modifier, réutiliser une partie de son code dans une autre œuvre, le partager ou le diffuser, tout autre usage commercial. Demandez-le dans une issue ([CONTRIBUTING.md](CONTRIBUTING.md)) ; seule une autorisation écrite d'Aprilox compte.
- **Réservé à Aprilox** : vendre ou diffuser le logiciel, ou toute œuvre qui en dérive, contre paiement, et se servir de son code pour faire un outil tiers payant.
- Les composants tiers gardent leur propre licence (Remerciements ci-dessus). Les versions jusqu'à la 2.51.0 ont d'abord été publiées sous licence MIT ; depuis la 2.51.1, toutes les versions, celles-là comprises, ne sont plus proposées que sous cette licence, et les copies obtenues sous MIT avant cette date la gardent.
