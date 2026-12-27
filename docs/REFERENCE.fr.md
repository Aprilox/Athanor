# Référence : réglages, commandes, dossiers

<sub>Fait partie du [README d'Athanor Hub](../README.fr.md) · [English](REFERENCE.md)</sub>

Ici, *Claude* désigne l'IA au travail : Claude Code, sur Claude ou sur l'IA choisie dans *Réglages → IA → Connexions IA* (voir *D'autres IA* dans [Configuration](#configuration)).

## macOS en détail

**Ce que *Tout installer* met sur le Mac**, uniquement par les installeurs officiels : [Homebrew](https://brew.sh) s'il manque (son propre installeur demande votre mot de passe et Entrée) ; sept outils en ligne de commande via Homebrew : `git`, `jq`, `ripgrep`, `node`, `imagemagick`, `ffmpeg`, `gh` ; Claude Code (l'installeur d'Anthropic, dans `~/.local/bin`, avec une ligne dans `~/.zshrc`) ; RTK, qui raccourcit la sortie des commandes pour économiser des tokens, dans le dossier d'Athanor. Rien qui ait une fenêtre, rien qui démarre tout seul. La barrière est celle de macOS (Seatbelt) : seulement vérifiée. Tout est écrit dans `logs/install-mac.log`, dans le dossier d'Athanor.

**Sa fenêtre est la sienne**, avec le moteur web du Mac (WebKit) dans Athanor : aucun navigateur ne s'ouvre. **Pendant qu'il tourne**, Athanor a son icône dans le Dock et une flamme près de l'horloge (la barre des menus) ; les deux montrent les pilotes au travail et rouvrent la fenêtre. Le bouton rouge cache la fenêtre : Athanor continue. **Quitter** (⌘Q, ou le menu de l'icône du Dock) avec des pilotes en cours propose de garder Athanor dans la barre des menus (l'icône du Dock part, les pilotes continuent, la flamme reste) ou de les arrêter et quitter ; *Quitter* depuis la flamme quitte, les pilotes continuant ou non, au choix. Le Mac reste éveillé tant qu'un pilote tourne (`caffeinate` ; un MacBook refermé s'endort quand même, sauf branché sur secteur avec un écran externe).

Claude travaille dans Seatbelt, la barrière intégrée à macOS (celle qu'utilise Claude Code) : il n'écrit que dans le projet. Les serveurs MCP ont leur propre cage Seatbelt. Unreal, Blender, Roblox Studio, Xcode et le SDK Android sont trouvés à leurs places habituelles et Claude les lance directement ; les programmes Windows et Docker via `tool` restent réservés à Windows et Linux. Sur le Mac, les programmes que Claude ouvre s'affichent sur votre écran (pas de bureau à part comme sous Windows).


## Ce qu'une mise à jour garde

Votre jeton, vos réglages, vos projets, `logs/` et `tools/` ne sont jamais touchés par une mise à jour. Une installation faite avant la 2.26 (un dossier avec `Athanor.exe`, `template/` et `athanor-config.json` côte à côte) reste où elle est : mettez-y le nouvel exécutable, ou utilisez le bouton. Une mise à jour fait aussi le ménage dans un tel dossier : les fichiers des anciennes versions qu'aucune version n'utilise plus (`commands/`, les scripts bash et Python de `system/`, `docs/`, le README…) partent s'ils sont exactement tels que livrés ; un fichier que vous avez modifié est déplacé dans `logs/ancien-kit/<date>/`, et `logs/nettoyage-<date>.txt` liste ce qui est parti. Rien d'autre du dossier n'est touché.

## Configuration

Tout se modifie dans l'application (*Réglages*, en six catégories : *Général*, *IA*, *Pilotes*, *Sécurité*, *Cet ordinateur*, *Intégrations*), ou dans `.env` ([`.env.example`](../.env.example) documente chaque clé). Les clés ci-dessous sont dans *Réglages → IA* : *Connexions IA* (les connexions, celles de Claude et des autres IA, le budget de chaque clé API, les limites de quota, le quota intelligent) et *Modèles* (chaque clé `…_MODEL` et `EFFORT`) ; dans *Réglages → Pilotes* : *Fonctionnement du pilote* (`CLOSE_AFTER_MILESTONE`, `RELAY_CONTEXT_K`, `MAX_HOURS`, `CYCLE_MAX_MIN`, `IDLE_MAX_MIN`, `FRAMING_MAX_MIN`, `RTK`, `PONYTAIL`) et *Avancé* (`LANGUAGE`, `TZ`, `QUOTA_WAIT_MIN` et toute autre clé du `.env`, comme les chemins des outils) ; et dans *Réglages → Cet ordinateur → Mise en veille* : `KEEP_AWAKE`. Un « i » à côté d'un réglage explique ce que change une valeur plus basse ou plus haute. La durée du cadrage (`FRAMING_MAX_MIN`) peut aussi se régler projet par projet : *Gérer → Mode de travail → Cadrage le plus long* (25, 45, 60 ou 90 minutes, ou une durée à vous de 10 à 240 minutes dans la case « Autre » ; « Comme les Réglages » reprend la valeur commune).

| Clé | Rôle |
|---|---|
| `CLAUDE_AUTH` | comment Athanor se connecte à Claude : `subscription` (par défaut : le jeton ci-dessous, le quota de votre forfait) ou `api` (une clé API, chaque passage facturé au compte API) |
| `CLAUDE_CODE_OAUTH_TOKEN` | jeton de votre abonnement (`claude setup-token`), jamais partagé |
| `ANTHROPIC_API_KEY` | clé API (mode `api`), créée sur console.anthropic.com › API keys, jamais partagée |
| `API_BUDGET_USD` | une clé réglée seulement dans un terminal (`athanor configure`) : le maximum à dépenser, en dollars ; vide = pas de limite. Dans l'application, chaque clé a son propre budget (*Connexions IA*), et celui-ci est donné aux clés qui n'en ont pas |
| `API_SPENT_USD` | pareil : ce qui est déjà dépensé au moment où vous l'enregistrez (le décompte continue à partir de là) |
| `MODEL` / `FALLBACK_MODEL` / `SUBAGENT_MODEL` | modèle du chef, modèle utilisé tant que le quota du chef est épuisé, modèle des sous-agents (`auto` : choisi par le chef à chaque appel) |
| `CHEAP_MODEL` | *Petites tâches* : modèle du sous-agent `executor` (par défaut `haiku`) |
| `FRAMING_MODEL` / `WORKER_MODEL` | modèle du cycle de cadrage (vide = `MODEL`), modèle des ouvriers en parallèle (par défaut `sonnet`, vide = `MODEL`) |
| `FRAMING_MAX_MIN` | durée maximale du cadrage, en minutes (25 par défaut) |
| `RELAY_CONTEXT_K` | contexte, en milliers de tokens, au-delà duquel une nouvelle session reprend le jalon (200 par défaut, 0 = jamais ; `auto` : choisi pour chaque projet à chaque cycle d'après ses propres jalons terminés, entre 110 et 300, et affiché dans son *Consommation*) ; avec une autre IA, jamais au-delà des trois quarts du contexte max du modèle au travail (*Modèles* de sa connexion), aucune sous environ 54K |
| `EFFORT` | effort de réflexion, de `low` à `max` |
| `LANGUAGE` | langue dans laquelle Claude travaille et documente (réglée par l'application) |
| `MAX_HOURS` | limite de temps de travail, en heures : seul compte le temps où le pilote travaille (ni ses attentes, ni le temps où il est arrêté) ; 0 = illimité, par défaut, le pilote s'arrêtant de lui-même à la livraison ; un projet peut avoir la sienne : *Gérer → Mode de travail* |
| `QUOTA_WAIT_MIN` | attente quand l'heure de réouverture du quota est illisible |
| `IDLE_MAX_MIN`, `CYCLE_MAX_MIN`, `CLOSE_AFTER_MILESTONE` | surveillance des cycles, clôture après ses jalons (`0` : jamais fermés par le pilote, un jalon par cycle) |
| `KEEP_AWAKE` | le PC reste éveillé tant qu'un pilote tourne : `1` (par défaut ; l'écran aussi pour Roblox Studio et Unreal, rallumé s'il est trouvé éteint), `screen` (l'écran toujours), `0` (désactivé) |
| `RTK`, `TZ` | compression des sorties de commandes, fuseau horaire des journaux (vide = celui du système) |
| `PONYTAIL` | les règles de Ponytail pour les cycles qui construisent : `1` (par défaut), `0` (désactivé) |
| `UE_DIR`, `BLENDER_EXE`, `ANDROID_SDK_DIR`, `ANDROID_JDK_DIR` | chemins des outils quand la détection automatique les manque (facultatifs, absents par défaut) |

Si le quota d'un abonnement Claude est épuisé pour tous les modèles, le pilote attend la réouverture et reprend seul ; ces attentes sont les bandes orange de l'*Avancement*, dans *Suivi*.

**Permissions.** *Réglages → Sécurité → Permissions* règle le mode par défaut de deux usages : l'*Assistant SSH et SFTP* (« L'assistant à côté du terminal et des fichiers d'un serveur, sur chaque serveur sans mode propre. ») et les *Projets* (« Chaque projet sans mode propre, sur ses serveurs. ») ; un serveur et un projet peuvent encore choisir leur propre mode (un projet dans *Gérer → Permissions*). Les quatre modes sont ceux du [déploiement d'un projet](SERVERS.fr.md#le-déploiement-dun-projet) ; *Manuel* par défaut, et *Ignorer les permissions* seulement depuis la fenêtre d'Athanor, avec son mot de passe.

**Abonnement ou clé API.** *Réglages → IA → Connexions IA* : chaque connexion est un abonnement Claude (son jeton), une clé API Claude, ou un autre service d'IA (voir *D'autres IA* plus bas). Seule celle en service parvient à Claude Code (avec les deux, Claude Code facturerait la clé). Avec une clé API ou une autre IA, les plugins et connecteurs d'un compte claude.ai (Gmail, Drive… ajoutés dans l'appli Claude) ne fonctionnent pas ; les Skills, les serveurs MCP et toutes les extensions d'Athanor fonctionnent pareil. *Installation & santé* vérifie la clé, et *Suivi* affiche la **dépense API** à la place du quota de l'abonnement : ce que Claude Code a indiqué pour chaque passage (prix catalogue) depuis le début du décompte, sur la clé en service, face au budget de cette clé si elle en a un (*Connexions IA* : dépensé, restant). Un **arrêt automatique** en dollars (*Suivi → Dépense API → Arrêt auto*, par exemple à 80 $) arrête le pilote après le cycle qui l'atteint : le coût d'un cycle est connu à sa fin, il s'arrête donc autour de ce montant, jamais au milieu d'un cycle. Une fois le budget dépensé, ou quand l'API dit que le compte n'a plus de crédit, le pilote attend au lieu d'échouer cycle après cycle. *Recompter à partir de maintenant* (crédit ajouté), un budget plus haut ou une autre clé, et il reprend aussitôt. Un premier budget relance le décompte ; un budget augmenté ensuite le garde. Dans un terminal : `athanor spend [zero]`.

**Une nouvelle connexion, aussitôt.** Le pilote relit la connexion à chaque cycle et toutes les quelques secondes de ses attentes : un jeton ou une clé enregistré dans *Réglages* pendant qu'il attend un quota, un problème de connexion, le budget ou le crédit (un autre compte, une clé qui a encore du crédit) sert aussitôt, l'attente écourtée. Le modèle de secours et la pause des ouvriers de l'ancien compte sont levés.

**Plusieurs connexions.** *Réglages → IA → Connexions IA* les liste dans leur ordre de priorité, chacune avec un nom, son type (abonnement, clé API ou service d'IA) et un interrupteur ; ↑ et ↓ changent l'ordre, *Changer la clé* met en place un jeton renouvelé ou une autre clé. Avec plusieurs abonnements, *Suivi* montre le quota de chacun, d'après les cycles qu'il a fait tourner, et *Réglages → IA → Connexions IA* le montre à côté de chaque connexion, avec le jour et l'heure où sa semaine repart ; *Actualiser les quotas* le lit tout de suite, avec une toute petite session Haiku sur chaque abonnement. La première active sert à tous les projets, sauf si le projet coche les siennes dans *Gérer → Qui travaille ? → Réglages fins* : alors celles-là, dans l'ordre propre au projet (ses flèches), même une connexion désactivée dans les Réglages. La liste est gardée dans le `.env.connexions` du dossier de l'outil (jamais lisible par Claude) ; sa première connexion active est recopiée dans `.env`, si bien que le terminal et `configure` continuent de marcher, et une connexion mise par eux apparaît en tête de liste. Les **limites de quota**, une carte par abonnement actif (*Réglages → IA → Connexions IA*, ou celles d'un projet dans *Gérer → Qui travaille ? → Réglages fins*), se règlent pour les 5 heures, la semaine et la semaine de chaque modèle, de 10 % à 100 %, avec *passer à la connexion suivante* à côté des arrêts et de la pause : à votre seuil, la connexion suivante prend le relais à la fin du cycle ; quand Claude refuse lui-même (quota plein), ou qu'une clé API n'a plus de crédit, tout de suite. *Sans limite (tout le quota)* a aussi son action : *automatique* par défaut (la connexion suivante qui a encore du quota, ou l'attente de la réinitialisation s'il n'y en a qu'une). La connexion à sa limite revient en premier après sa réinitialisation (*La réutiliser maintenant* la libère à la main), ou plus tôt : tant qu'un projet tourne, le pilote redemande toutes les 15 minutes le quota d'un abonnement à sa limite, et le réutilise dès qu'il a de la place. Quand toutes les connexions permises sont à leur limite, le pilote fait une pause jusqu'au retour de la première ; une notification propose alors *Utiliser une clé API*, dont la page dit quelle clé, son budget et jusqu'à quand : le pilote s'en sert jusqu'au retour du premier abonnement (*Ne plus l'utiliser* la retire). Les limites sont gardées dans `logs/quota-arret.json` (pour toutes les connexions) et `logs/quota-arret-connexions.json` (celles de chaque connexion) du dossier de l'outil, les connexions à leur limite dans `logs/connexions-etat.json`. **La limite d'une connexion**, sur sa ligne : un abonnement bascule à son propre pourcentage de n'importe quelle fenêtre, une clé API à son propre budget en dollars (ses seuls passages, comptés depuis que le budget est donné ; *Recompter à partir de maintenant* quand du crédit est ajouté) ; une connexion avec sa propre limite bascule même sans règle de quota. Le budget API des *Réglages* et la dépense du *Suivi* comptent toujours toutes les clés API ensemble.

**Qui travaille sur un projet.** *Gérer → Qui travaille ?* (et *Nouveau projet*) choisit une IA pour chaque rôle, jamais une clé : Claude en est une, quels que soient ses abonnements et ses clés, et chaque service d'IA aussi. *Automatique* suit les Réglages. *Économe* donne les ouvriers du mode parallèle à l'IA connectée la moins chère (le prix de son modèle principal dans sa fiche ; jamais une IA de votre propre serveur, ni une plus chère que celle du chef), le chef restant le même. *Je choisis* règle le *Chef* et les *Ouvriers*, chacun avec son niveau, et l'IA *En relais*. Un niveau porte le nom de Claude (Opus, Sonnet, Haiku), ou *Modèle le plus capable*, *Modèle principal* et *Modèle rapide* pour une autre IA, avec le vrai modèle en dessous ; *Discuter*, *Nouvelle mission* et *Réglages → IA* montrent aussi le vrai modèle. Le menu des modèles de *Discuter* liste chaque IA connectée avec ses niveaux : un clic choisit l'IA et le modèle pour discuter de ce projet, sans changer qui construit ; une autre IA qui reprend une conversation en reçoit les derniers messages, pas la totalité. Seuls les ouvriers du mode parallèle peuvent avoir leur propre IA : les sous-agents tournent dans la session du chef. Le chef planifie, fusionne et vérifie sur la sienne. Quand l'IA des ouvriers s'arrête (quota, plus de crédit, clé refusée, trop de requêtes), leurs jalons continuent dans le même cycle avec les relais, puis avec l'IA du chef. Ce que fait chaque IA compte sur sa propre clé, ses limites et son budget. Les clés, leur ordre, le quota intelligent, les limites de quota et les autres modèles sont dans *Réglages fins*.

**Attendre une date.** Quand rien ne peut avancer avant une heure donnée (une limite d'utilisation, un service qui ouvre plus tard), Claude lance `athanor todo wait --until "AAAA-MM-JJ HH:MM"` (8 jours au plus) : le pilote ne lance aucun cycle jusque-là et n'utilise aucun quota ; une remarque, une réponse ou une autre clé le réveille. Quand le projet est passé sur une autre clé depuis moins d'une semaine, chaque cycle dit à Claude que les limites notées avant étaient celles de l'ancienne clé, car les programmes du projet (`claude -p`) utilisent la clé du pilote.

**Quota intelligent.** *Réglages → IA → Connexions IA → Quota intelligent* : le pilote utilise d'abord l'abonnement dont la semaine repart le plus tôt (ce qui lui reste serait perdu à sa réinitialisation) et garde les autres en réserve ; il ne choisit qu'entre les clés de Claude, un autre service d'IA gardant sa place dans la liste ; l'ordre de la liste départage les égaux, et les cartes de quota de *Suivi* disent *utilisé en premier* ou *en réserve*. *Clés concernées* : les abonnements par défaut, une clé API (payée à l'usage) seulement si elle est cochée. *Prévoir quand c'est plein* écrit sous chaque fenêtre de quota quand elle serait pleine à son rythme. *Modèle plus léger quand le quota est serré* reste désactivé tant que vous ne choisissez pas un seuil (10 à 30 %) : quand toutes les clés concernées ont moins que cela, les cycles tournent avec le *Modèle léger* (le modèle de secours du projet, sinon Sonnet, Sonnet ou Haiku, jamais plus lourd que celui du projet) jusqu'à ce qu'il y en ait plus. *Vérification rapide du quota* (toutes les 30 minutes par défaut, de 15 minutes à 2 heures, ou désactivée) : avant un cycle, une toute petite session lit le quota de chaque clé concernée dont les chiffres sont plus vieux, seulement tant qu'un projet en marche utilise le quota intelligent. Un projet choisit autrement dans *Gérer → Qui travaille ? → Réglages fins* (activé, désactivé ou comme dans les Réglages, ses propres clés et son seuil). Gardé dans `logs/quota-intelligent.json` du dossier de l'outil.

**D'autres IA.** *Réglages → IA → Connexions IA → Autre service d'IA* ajoute une connexion vers une autre IA : DeepSeek, Kimi, GLM, MiniMax, Qwen, OpenCode, OpenRouter, OpenAI, Gemini, Groq, xAI, Ollama ou LM Studio, ou un *Service personnalisé…* à partir de son adresse, de son format (OpenAI ou Claude) et de ses modèles (*Lire les modèles* les liste). Ollama et LM Studio tournent sur cet ordinateur ou un autre des vôtres : leur adresse et leurs modèles se choisissent là (lus sur le serveur), sans clé. Chaque connexion a son propre modèle pour chaque niveau (*Modèles* sur sa carte ; un champ vide prend celui du service), et son contexte max sous chaque modèle (celui de son service par défaut ; Claude Code le connaît) : les modèles des Réglages et de Gérer restent des niveaux (opus le plus capable, sonnet le principal, haiku le rapide), quelle que soit l'IA. La clé d'un service personnalisé est facultative.
- **Comment ça tourne.** Claude Code reste le moteur ; Athanor lui donne l'adresse du service, la clé et le modèle du service pour chaque niveau de Claude (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_DEFAULT_OPUS_MODEL`…). Un service qui ne parle que le format d'OpenAI passe par un traducteur dans le pilote, sur 127.0.0.1 (celui de [CLASP](https://github.com/jedarden/CLASP), MIT, dans `app/third_party/clasp`).
- **Son fichier.** Chaque service est un fichier JSON du dossier `apis/` du dossier de l'outil (livré, réécrit par les mises à jour), ou de `local/apis/` (le vôtre : le même nom remplace, un nouveau nom ajoute, les mises à jour n'y touchent jamais) ; `apis/_example.json` explique chaque champ. La clé n'est jamais dans un fichier : elle reste dans la connexion, comme un jeton.
- **Ses échecs.** *Tester* essaie la clé avec une toute petite requête. Pendant un cycle, une clé refusée ou sans crédit fait passer la connexion en rouge (Réglages dans le menu, IA et Connexions IA dans son sommaire, la ligne) et la connexion suivante prend le relais ; la clé est réessayée à chaque cycle et le rouge disparaît quand elle répond. Trop de requêtes ou un service surchargé attend 2 minutes, ou bascule quand les règles basculent. Gardé dans `logs/connexions-pannes.json`.
- **Le web.** Une IA sans recherche web à elle (`web_search` dans son fichier) reçoit le MCP de recherche web d'Exa, et le WebSearch de Claude Code lui est refusé.
- **Sa dépense.** Comptée aux prix de son fichier, avec son propre budget comme une clé API. Les fenêtres de quota, les limites de quota et le quota intelligent ne concernent que les abonnements.

**Réglages › Pilotes pour un projet.** *Gérer → Qui travaille ? → Réglages fins → Réglages › Pilotes pour ce projet* liste les réglages de *Réglages → Pilotes* avec leur valeur là-bas : une valeur tapée pour l'un d'eux ne vaut que pour ce projet, vide c'est la valeur des *Réglages*. La connexion, les modèles (*Qui travaille ?*) et les secrets n'y sont pas. Les valeurs sont gardées par l'app, jamais dans le dossier du projet ; un pilote en marche redémarre avec un changement à la fin de son cycle.

---

## Les commandes sans l'application

Tout ce que fait l'application est une commande de l'exécutable (`Athanor.exe` sous Windows, le `./Athanor-Linux-x64` téléchargé, `Athanor.app/Contents/MacOS/athanor` sur le Mac, ou `athanor` dans le dossier d'Athanor ; `Athanor.exe wsl COMMANDE …` la lance dans WSL) :

| Commande | Pour |
|---|---|
| `install` | tout installer (Linux, macOS, le côté WSL) ; Windows : `install-wsl` (WSL) ou `install-native` |
| `configure` | connexion (jeton de l'abonnement ou clé API, budget), modèles, options (la langue se règle dans l'application) |
| `spend [zero \| stop DOLLARS \| stop off]` | la connexion, et avec une clé API la dépense face au budget ; `zero` la recompte à partir de maintenant, `stop` règle l'arrêt automatique après le cycle |
| `start [--background] DOSSIER` | lancer le pilote sur un projet |
| `follow DOSSIER` | suivre en direct |
| `stop --after-cycle DOSSIER` | arrêter proprement à la fin du jalon en cours |
| `stop DOSSIER` | arrêter tout de suite |
| `test-sandbox` | prouver la barrière avec une vraie session |
| `allow-admin [--remove]` | autoriser ou retirer les installations administrateur (Windows) |
| `unreal-network` | réseau WSL pour le MCP d'Unreal (Windows, une fois) |
| `emergency-stop` | l'arrêt d'urgence de l'Athanor en marche (pilotes arrêtés, jetons du hub révoqués, approbations refusées, coffre verrouillé) |
| `mcp-client pair NOM [--kind desktop\|code]` | appairer Claude Desktop ou Claude Code au MCP d'Athanor (voir [docs/MCP.md](MCP.fr.md)) |
| `module servers [--name NOM]` / `module pair` | faire tourner Athanor sans fenêtre comme son module Serveurs, sur un VPS, et l'ajouter à *Mes Athanor* depuis son terminal (voir [docs/REMOTE.md](REMOTE.fr.md)) |
| `tui` / `gui` | l'application dans le terminal / dans sa fenêtre (Linux, macOS ; voir [Dans un terminal](HUB.fr.md#dans-un-terminal)) |
| `help [COMMANDE]` | toutes les commandes, ou l'usage de l'une. Une commande mal tapée dit ce qui ne va pas, avec son usage, et ne fait rien |

Sans dossier, les commandes utilisent `projet` dans le dossier d'Athanor. La demande se lit et s'écrit dans `DOSSIER/.athanor/REQUEST.md`, les demandes suivantes dans `DOSSIER/.athanor/queue/` (un fichier par demande, prises dans l'ordre).

## Où regarder

- `.athanor/STATE.json` : phase, cycle, modèle, jalon en cours, reprise prévue ; `stats.tsv` : une ligne par cycle.
- `.athanor/PLAN.md`, `LOG.md` ; `pilot.log` (cycles, quotas, bascules) ; `logs/` (brut de chaque cycle) ; `logs/phases.tsv` (chaque changement de phase du pilote avec sa raison, sur des semaines : l'*Aujourd'hui* de *Suivi*, les attentes du quota de l'*Avancement* et la ligne qui dit pourquoi le pilote attend).
- `.athanor/jalons/` : les preuves de *Jalons et preuves*, un `<id>.json` par jalon fait (ses chiffres, ce qui a changé) et ses écrans avant/après dans `<id>/avant/` et `<id>/apres/`, pris parmi les captures de la vérification (8 au plus par jalon, les images des 30 derniers jalons gardées).
- À la fin : `.athanor/FINAL_REPORT.md`, `TEST_GUIDE.md`, et, pour un programme, l'exécutable ou l'archive dans `.athanor/deliverable/` (jamais dans git ; un projet qui avait déjà un dossier `deliverable/` dans git le garde). Avant de livrer, Claude clone le projet sans l'atelier, puis l'installe, le construit et le teste. Chaque livraison est gardée dans `.athanor/done/livraisons/` (`N.md`, son rapport, et `N.json`, sa date, son commit et ses chiffres), lue par l'onglet *Livraison*.
- Dans le dossier d'Athanor : `logs/` (réparations, test de la barrière, `TODO_FOR_YOU.md` ; les fichiers du quota ci-dessus, et dans `quota-sondes/` les quotas lus par *Actualiser les quotas* et la vérification rapide).

---

## Le dossier d'Athanor

```
Athanor.exe, athanor   l'application (Windows ; athanor seul sous Linux et macOS, et sous Windows celui du mode WSL) ;
                       tout le reste en est une commande : le pilote, ses passerelles (liens de system/bin), installer…
template/              les textes pour Claude, remis en place à chaque mise à jour
.env, .env.example     vos réglages et votre jeton, et le modèle de chaque réglage
athanor-config*.json   les réglages de l'application (projets, options)
logs/, tools/          les journaux et dossiers privés des pilotes ; les outils que Claude installe (tools/INSTALLS.md)
extensions/, system/   la bibliothèque Skills & MCP ; ce qu'a le PC et les commandes de Claude
local/                 réparations faites sur ce PC (un fichier ici remplace le même de template/ ou app/catalogue.json,
                       jamais écrasé par une mise à jour)
modules/, hub/         les données de chaque module (un dossier par module, créé quand il en a besoin) ; celles du hub (jalons du jour)
app/                   les sources Go, écrites seulement quand une réparation en a besoin (Recompiler Athanor, une réparation de Claude)
```

## Organisation du dépôt

```
app/                   les sources Go de l'application, l'interface (HTML, CSS, JS sans dépendance), ressources Windows ;
                       go run . build construit Athanor.exe et athanor, qui portent chacun template/, .env.example,
                       LICENSE et ces sources (app/embarque.go)
template/              CLAUDE.md (consignes de Claude), guides/ (les parties dont seuls certains cycles ont besoin), PC_TOOLS_GUIDE.md, .claude/agents/ (l'équipe)
docs/images/           captures du README et des guides
docs/*.md              les guides : Studio, le hub, serveurs et déploiements, le coffre, la sécurité, Cloudflare, MCP, Mes Athanor,
                       missions, un serveur de test, une machine neuve
docs/releases/         les nouveautés de chaque version (affichées sur la page de la version)
.env.example           tous les réglages, documentés
```

Dans chaque projet, `.athanor/` contient REQUEST.md, PLAN.md, LOG.md, queue/, done/ (avec livraisons/, les livraisons gardées), jalons/ (les preuves des jalons), check.sh, STATE.json, stats.tsv et logs/ (avec phases.tsv). C'est la seule chose qu'Athanor ajoute.

---

## Publier une version

Poussez un tag de version : GitHub lance d'abord toutes les vérifications de la CI sur le commit du tag (tests sous Windows, Linux et macOS, exécutable unique, toutes les cibles), puis compile les applications et publie la version ([`.github/workflows/release.yml`](../.github/workflows/release.yml)). Si une seule vérification échoue (ou la suite), rien n'est publié : le tag est supprimé, ainsi que la version si elle avait déjà été créée, et les mises à jour d'Athanor ne la proposent jamais. Corrigez, commitez, puis poussez à nouveau le même tag (`git tag -f v2.42.0 && git push origin v2.42.0`) :

```bash
git tag v3.5.0 && git push origin v3.5.0
```

Gardez la version de [`app/winres/athanor.rc`](../app/winres/athanor.rc) et `versionAthanor` dans [`app/commandes.go`](../app/commandes.go) alignées sur le tag (un test vérifie qu'elles concordent), et écrivez les nouveautés dans `docs/releases/VERSION.md` (par ex. [`docs/releases/2.31.0.md`](releases/2.31.0.md)) : elles ouvrent la page de la version.

Chaque push est vérifié sous Windows, Linux et macOS ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)), l'exécutable unique compris (rien d'écrit avant l'accord, dossier d'Athanor installé, rien à côté du fichier) ; `cd app && go run . build --all` compile toutes les cibles dans `dist/`. Une version publie `Athanor-Windows-x64.exe`, `Athanor-Windows-ARM64.exe`, `Athanor-macOS.zip` (Athanor.app, signé ad hoc sur une machine Mac de GitHub), `Athanor-Linux-x64`, `Athanor-Linux-ARM64` et `SHA256SUMS.txt`, sous les mêmes noms à chaque version ; les mises à jour d'Athanor téléchargent ces mêmes fichiers. Chaque fichier est accompagné d'une attestation signée que le workflow Release l'a compilé depuis le commit du tag : `gh attestation verify Athanor-Windows-x64.exe -R Aprilox/Athanor` vérifie un téléchargement.

Après une modification de `app/` sur un PC (une réparation par Claude, ou la vôtre : `athanor rebuild --diff` écrit d'abord les sources dans le dossier d'Athanor si elles n'y sont pas), `./athanor rebuild --compile` (`.\Athanor.exe rebuild --compile` sous Windows) y recompile les exécutables du kit : il montre la modification par rapport aux sources de l'exécutable en cours, installe un Go portable hors du kit s'il n'en trouve pas, lance `go vet`, compile, lance l'autotest du nouvel exécutable et seulement ensuite le met en place, en gardant l'ancien (`rebuild --undo` le remet).
