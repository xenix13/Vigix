<p align="center"><img src="assets/brand/vigix-icon-256.png" width="112" alt="Logo Vigix"></p>

# Vigix

Supervision simple d'installation, gérable depuis smartphone et PC.

> Dépôt privé — tous droits réservés.

## État : V0.2 (agent Linux complet)

| Module | Ce qu'il surveille | Activation |
| --- | --- | --- |
| `resources` | CPU, RAM, disque `/`, charge | Automatique sous Linux |
| `docker` | État et santé de chaque conteneur | Si `/var/run/docker.sock` existe |
| `proxmox` | Nœuds, VM, LXC, stockages | Si la section `proxmox` est configurée (automatique avec `vigix setup`) |
| `smart` | Santé des disques : test SMART, secteurs réalloués, usure NVMe, température (toutes les 30 min, sans réveiller les disques en veille) | Si `smartctl` est installé (fait par `install.sh` sur une machine physique) |
| `mises à jour` | Mises à jour en attente, dont sécurité, et redémarrage nécessaire (apt / dnf, toutes les 6 h, simulation uniquement) | Automatique |
| `cible` | Appareils de `vigix.yaml` : ports, pages web, ping | Si des cibles sont configurées |
| `host` | Identité de la machine (IP, MAC, physique ou virtuelle) pour la carte du réseau ; jamais d'alerte | Automatique |

Dépendances limitées : YAML, `x/sys` (Windows) et Pion (accès distant WebRTC).

## Carte du réseau

Onglet **Carte** de l'appli : un schéma façon UniFi qui se lit de gauche à droite (box → switchs et bornes → appareils), à déplacer au doigt et à zoomer. Liens pleins pour le filaire, pointillés verts pour le Wi-Fi, en rouge vers un élément en panne ; appui long pour replier une branche. Un bouton bascule en liste. Deux vues :

- **Logique** : qui fait quoi. La box, puis les agents Vigix avec leurs VM, LXC et conteneurs, puis les appareils rangés par type (serveurs, postes, téléphones, imprimantes…). Un agent installé dans une VM se range tout seul sous elle (même adresse MAC), et un appareil scanné qui est en fait une VM n'apparaît pas en double.
- **Physique** : qui est branché où. Les switchs grand public ne disent pas qui est branché sur quel port : touche un équipement → **Branché sur…** et choisis le switch ou la borne. Le lien est enregistré sur le hub (`map.uplinks` dans `vigix.yaml`). Sans lien renseigné, l'équipement est rattaché à la box ; s'il n'y a qu'une borne Wi-Fi, les téléphones et tablettes y sont rattachés (lien « supposé », en italique).

## Mises à jour

- **Agents** : appli → onglet **Pile** → **Mettre à jour la pile**. Le hub met à jour les agents de secours un par un (chacun télécharge, vérifie, redémarre et doit revenir avec la nouvelle version), puis lui-même en dernier. En ligne de commande : `vigix update` (ou `vigix update --check`).
- **Appli Android** : menu du site → **Mises à jour** → **Installer** ; Android demande confirmation.
- Les versions sont publiées dans le dépôt public [xenix13/vigix-releases](https://github.com/xenix13/vigix-releases) (fichiers compilés seulement, le code reste privé). Chaque version publie `SHA256SUMS` signé (Ed25519) : agents et appli refusent tout fichier dont l'empreinte ne figure pas dans une liste correctement signée. L'ancienne version de l'agent est gardée à côté (`vigix.previous`).

## Numérotation des versions

- **0.x.y** : pré-versions de test.
- **1.0.0** : sortie officielle. La publication refuse une version 1.0.0 ou plus tant que la case « sortie_officielle » n'est pas cochée.

## Télécharger

Les versions prêtes à installer (agents Linux et Windows, appli Android) sont dans les **Releases** du dépôt. Pour en publier une : onglet **Actions** → **Release** → **Run workflow** → numéro de version.

## Installation tout-en-un

```bash
git clone git@github.com:xenix13/vigix.git && cd vigix
sudo ./install.sh
```

Le script fait tout, en posant quelques questions (Entrée = choix par défaut) :

1. installe git, make et Go si besoin, compile et installe `vigix` ;
2. lance la configuration guidée `vigix setup` :
   - nom du site (préfixe des alertes) ;
   - **Proxmox détecté** → crée tout seul l'utilisateur `vigix@pve` (lecture seule) et son jeton ;
   - **scan du réseau** et ajout des appareils trouvés comme cibles ;
   - **alertes ntfy** : génère un sujet secret, affiche comment s'y abonner et envoie une notification de test ;
3. crée et démarre le service systemd.

| Option | Effet |
| --- | --- |
| `--yes` | Aucune question, choix par défaut |
| `--no-service` | Pas de service systemd |
| `--test-docker` | Test avec 4 conteneurs de démonstration |
| `--uninstall` | Supprime binaire et service (la config reste) |

Relancer la configuration plus tard : `sudo vigix setup` (l'ancienne est gardée en `.bak`).

## Installation sous Windows (serveurs et postes)

Depuis Linux, préparer le paquet : `make windows` → `dist/vigix-windows-amd64.zip`.

Sur la machine Windows, décompresser le dossier, puis dans **PowerShell en administrateur** :

```powershell
Set-ExecutionPolicy -Scope Process Bypass
.\install.ps1            # -Yes : sans question · -Uninstall : désinstaller
```

Le script installe `vigix.exe` dans `C:\Program Files\Vigix`, protège `C:\ProgramData\Vigix` (configuration et journal, accès réservé à SYSTEM et aux administrateurs), lance la configuration guidée, puis crée le **service Windows « Vigix »** (démarrage automatique, redémarrage en cas de plantage).

| Module Windows | Ce qu'il surveille |
| --- | --- |
| `resources` | CPU, RAM, tous les disques fixes (C:, D:…) |
| `services` | Chaque service à démarrage automatique arrêté → 🔴 (DNS, AD DS, DHCP, Bureau à distance, SQL Server, IIS…). Les services qui s'arrêtent normalement sont ignorés ; liste complétable avec `windows.ignore_services` |
| `mises à jour` | Windows Update : mises à jour en attente, dont sécurité, et redémarrage nécessaire (toutes les 6 h, en arrière-plan) |
| `smart` | Santé des disques, si smartmontools pour Windows est installé |

Commandes utiles : `vigix service status|restart|stop|start`, `vigix check-config`, `vigix test-alert`. Journal : `C:\ProgramData\Vigix\vigix.log`.

L'exécutable n'est pas encore signé : Windows SmartScreen peut afficher un avertissement au premier lancement.

## Plusieurs machines : le hub

Installe Vigix sur chaque machine. La première devient le **hub** du site ; les suivantes s'y présentent toutes seules. Valide-les sur le hub :

```bash
vigix hub list
vigix hub accept <machine>
```

Le hub rassemble tout, envoie les alertes pour tout le site et signale un agent qui ne répond plus. Détails : [docs/configuration.md](docs/configuration.md#hub-et-fédération-plusieurs-machines).

### La pile : un maître, des agents de secours

Les agents fonctionnent comme un **stack de switchs**. Le hub est le **maître** ; chaque agent validé devient un agent de **secours** :

- Le maître copie en continu sur les secours ce qu'il faut pour le remplacer : appareils surveillés, alertes coupées, liens de la carte, canaux d'alerte, clés de l'appli et historique des graphiques.
- Les agents se surveillent entre eux toutes les 10 s. Si le maître ne répond plus pendant **30 s**, le secours le mieux classé **prend le relais** : il surveille les appareils du réseau, envoie les alertes, répond à l'appli et à l'accès distant. Une notification te prévient (« srv-docker a pris le relais »).
- L'appli connaît les adresses et les certificats des secours : elle **bascule toute seule**, sans rien rescanner.
- Quand le maître revient, il **reprend la main** (préemption) et te le dit. Pour qu'il reste en attente à la place : `stack: { no_preempt: true }` dans le `vigix.yaml` du hub.
- Classement : la **priorité** la plus haute (hub 200, autres 100, réglable dans l'appli, onglet **Pile**), puis le plus ancien dans la pile.
- **Basculer maintenant** (onglet Pile) : le maître cède sa place 10 minutes, pour vérifier que la relève fonctionne.

Limites : pendant la relève, ce que seul le maître voyait de l'intérieur (API Proxmox, disques, conteneurs de sa machine) n'est plus mesuré, mais sa panne est signalée ; les réglages (alertes coupées, liens de la carte) se modifient au retour du maître. Les agents doivent se joindre sur le réseau local (port de l'API, 9100 par défaut).

## Appli mobile et PC

L'appli Vigix ([app/](app/README.md)) se connecte au hub. Sur le hub :

```bash
vigix pair      # affiche un QR code à scanner avec l'appli (ou un code à coller sur PC)
```

L'appli vérifie l'empreinte du certificat du hub : un faux serveur sur le réseau est refusé.

### Notifications dans l'appli (Android)

Pas d'appli tierce ni de serveur à louer : le hub publie chaque alerte **chiffrée de bout en bout** (AES-256-GCM) sur un canal secret de ntfy.sh, qui ne sert que de boîte aux lettres et ne voit que des données illisibles. L'appli Vigix écoute ce canal en arrière-plan et affiche l'alerte, chez toi comme dehors.

1. Sur le hub : `vigix pair` (crée le canal chiffré s'il manque, puis affiche le QR code).
2. Dans l'appli : scanne le QR code, puis active **Notifications** (menu du site). Android affiche une petite notification permanente « Vigix veille ».

Section `app_push` de `vigix.yaml` (créée automatiquement) : `server`, `topic`, `key`. Pour ne dépendre d'aucun service tiers, remplace `server` par ton propre serveur ntfy. Sur iPhone, les notifications passeront par le service d'Apple (publication sur l'App Store).

### Accès depuis l'extérieur

**Rien à installer, aucun port à ouvrir.** Hors de chez toi, l'appli n'atteint plus les adresses locales du hub : elle lui envoie alors une demande de connexion chiffrée par le canal de notifications, le hub répond, et les deux se relient **en direct** (WebRTC, comme un appel vidéo). C'est automatique : ouvre l'appli, c'est tout.

- Le serveur de notifications ne voit que des messages chiffrés (clé du QR code) et ne transporte pas tes données ; la liaison est chiffrée de bout en bout et le jeton reste exigé.
- Limite : si le téléphone **et** la box sont derrière un NAT très strict (certains réseaux 4G/5G, CGNAT symétrique), la liaison directe peut échouer. Dans ce cas, ajoute une adresse VPN (NetBird, Tailscale…) dans appli → nom du site → **Gérer ce site** → **Adresses de connexion** ; `vigix pair` ajoute aussi automatiquement l'adresse VPN du hub au QR code.
- Pour couper l'accès distant : `api.no_remote: true` dans `vigix.yaml`.

## Modifier la configuration

Tout est dans `/etc/vigix/vigix.yaml`, modifiable à la main :

```bash
sudo nano /etc/vigix/vigix.yaml
sudo vigix check-config            # vérifie le fichier et résume ce qu'il active
sudo systemctl restart vigix       # applique
```

📖 **[Guide complet de la configuration](docs/configuration.md)** (toutes les clés, exemples, dépannage) · exemple commenté : [`vigix.example.yaml`](vigix.example.yaml)

## Compiler et lancer à la main

Prérequis : Go 1.24+.

```bash
make build                 # binaire statique dans bin/vigix
./bin/vigix --once         # une collecte puis quitte
./bin/vigix                # collecte toutes les 30 s
./bin/vigix --json --once  # sortie JSON
make release               # binaires linux amd64 + arm64
```

Le module Docker a besoin de lire le socket : lancer l'agent en root, ou avec un utilisateur du groupe `docker`.

## Découverte du réseau

```bash
vigix discover                          # scanne les réseaux de l'hôte
vigix discover --subnet 192.168.1.0/24  # ou un réseau précis
vigix discover --output vigix.yaml      # + génère la config des cibles
```

Pour chaque adresse, Vigix teste des ports courants (SSH, HTTP, SMB, Proxmox 8006, Home Assistant 8123, Plex 32400…), lit la table ARP pour les adresses MAC, cherche le nom DNS et devine le type d'appareil. Aucun privilège root n'est nécessaire. Un réseau plus grand qu'un /22 est ramené au /24 de l'hôte.

Le type est deviné en croisant plusieurs indices, affichés sous chaque appareil :

- passerelle par défaut et ports caractéristiques ;
- page d'accueil web (titre, en-tête `Server`, texte) : « Access Point », WAX214, DiskStation, Freebox… ;
- fabricant d'après l'adresse MAC (base IEEE, à télécharger une fois avec `vigix discover --update-oui`) ;
- MAC aléatoire (téléphones et tablettes).

Types reconnus : contrôleur de domaine AD, serveur RDS, Windows (RDP / WinRM), borne Wi-Fi, routeur / box, switch, NAS, imprimante, caméra, onduleur, Proxmox, Home Assistant, Plex, Jellyfin, téléphone / tablette.

Ne scanne que des réseaux qui t'appartiennent ou que tu es autorisé à analyser.

## Surveillance et alertes sur téléphone

1. Générer la liste des cibles :
   ```bash
   sudo vigix discover --output /etc/vigix/vigix.yaml
   ```
2. Relire le fichier : supprimer ce qu'on ne veut pas surveiller, renommer, ajouter des pages à tester (`urls:`).
3. Donner un nom au site (`site: "Maison"`, préfixe de chaque alerte) et décommenter un ou plusieurs canaux :
   ```yaml
   site: "Maison"
   ntfy:
     url: https://ntfy.sh/vigix-mon-sujet-secret
   email:
     host: smtp.exemple.fr
     port: 587                # 465 pour TLS direct
     username: alertes@exemple.fr
     password: "mot-de-passe-d-application"
     to: [admin@exemple.fr]
   telegram:
     token: "123456:ABC..."   # bot créé avec @BotFather
     chat_id: "123456789"
   webhooks:
     - url: https://discord.com/api/webhooks/...
       format: discord        # discord, slack ou json
   ```
4. Tester tous les canaux : `sudo vigix test-alert` (affiche ✔ ou ✘ par canal)
5. Lancer l'agent (ou `sudo systemctl restart vigix` s'il tourne en service).

Chaque cible est vérifiée sur ses ports TCP et ses pages (une page protégée 401/403 compte comme en service, une erreur 5xx comme en panne) ; sans port ni page, par ping.

| État | Signification |
| --- | --- |
| 🟢 ok | Tout répond |
| 🟠 warning | Une partie des ports ou pages ne répond pas |
| 🔴 critical | Plus rien ne répond |

Règles d'alerte : la première collecte sert de référence (rien n'est envoyé) ; une panne est annoncée après `alert_after` collectes consécutives (3 par défaut, soit 1 min 30 à 30 s d'intervalle) ; le retour à la normale est annoncé immédiatement. Les modules ressources et Docker passent par les mêmes règles (disque plein, conteneur arrêté…).

Le sujet ntfy.sh public est lisible par quiconque en connaît le nom : choisir un nom long et imprévisible, ou héberger son propre serveur ntfy.

## Proxmox VE

Vigix lit l'API Proxmox avec un jeton **en lecture seule** : état des nœuds, de chaque VM et conteneur LXC (CPU, RAM, verrou de sauvegarde, adresses MAC) et remplissage des stockages.

Créer l'utilisateur et le jeton, sur un nœud Proxmox :

```bash
pveum user add vigix@pve --comment "Supervision Vigix"
pveum acl modify / --users vigix@pve --roles PVEAuditor
pveum user token add vigix@pve monitoring --privsep 0   # note le secret affiché
```

Puis dans `vigix.yaml` :

```yaml
proxmox:
  url: https://192.168.1.10:8006
  token_id: "vigix@pve!monitoring"
  token_secret: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
  insecure_tls: true   # certificat auto-signé
```

| Élément | 🟢 | 🟠 | 🔴 |
| --- | --- | --- | --- |
| Nœud | En ligne | RAM ≥ 90 % | Hors ligne ou RAM ≥ 97 % |
| VM / LXC | En marche | Arrêtée, en pause, RAM ≥ 95 % | RAM ≥ 99 % |
| Stockage | < 85 % | ≥ 85 % | ≥ 95 % ou inactif |

Une VM déjà arrêtée au démarrage de l'agent sert de référence et ne déclenche pas d'alerte ; une VM qui s'arrête ensuite, oui.

## Options de l'agent

| Option | Défaut | Rôle |
| --- | --- | --- |
| `--interval` | `30s` | Intervalle entre deux collectes |
| `--once` | `false` | Une seule collecte |
| `--json` | `false` | Sortie JSON |
| `--docker-socket` | `/var/run/docker.sock` | Chemin du socket Docker |
| `--config` | `/etc/vigix/vigix.yaml` | Cibles et alertes (facultatif) |
| `--version` | | Affiche la version |

## Structure

```
cmd/vigix/              point d'entrée de l'agent
internal/check/         interface Check + type Result (contrat commun)
internal/checks/        un dossier par module
  resources/
  docker/
```

## Ajouter un module

Créer `internal/checks/<nom>/`, implémenter l'interface `check.Check` (`Name`, `Detect`, `Run`), puis l'ajouter à la liste `all` dans `cmd/vigix/main.go`.

## Prochaines étapes (V0.1 → V0.2)

- [x] Découverte du réseau (`vigix discover`)
- [x] Surveillance des cibles de `vigix.yaml` (ping / HTTP / TCP)
- [x] Alertes ntfy sur changement d'état
- [x] API locale HTTPS protégée par jeton (`vigix api`)
- [x] API Proxmox (nœuds, VM, LXC, stockages)
- [x] SMART, mises à jour de l'hôte
- [x] Agent Windows (ressources, services, Windows Update, service Windows)
