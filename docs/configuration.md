# Configurer Vigix

Toute la configuration tient dans un seul fichier : **`/etc/vigix/vigix.yaml`**.

L'installation le crée pour toi (`sudo ./install.sh` ou `sudo vigix setup`). Ce guide sert à l'ajuster ensuite : ajouter un appareil, un canal d'alerte, changer un délai. Un exemple complet et commenté se trouve dans [`vigix.example.yaml`](../vigix.example.yaml).

## En 3 étapes

```bash
sudo nano /etc/vigix/vigix.yaml     # 1. modifier
sudo vigix check-config             # 2. vérifier (✔ valide / ✘ + ligne en cause)
sudo systemctl restart vigix        # 3. appliquer
```

Pour tout refaire depuis zéro : `sudo vigix setup` (l'ancien fichier est gardé en `vigix.yaml.bak`).

## Les 4 règles du YAML

1. **Des espaces, jamais de tabulations**, deux par niveau.
2. Une **liste** commence par un tiret : `- name: ...` ; ses lignes suivantes sont alignées sous `name`.
3. `#` commence un **commentaire** : tout ce qui suit est ignoré.
4. **Guillemets** autour d'une valeur qui contient `:`, `#`, `@`, `!` ou commence par un caractère spécial : `token_id: "vigix@pve!monitoring"`.

Ne mets pas de mot de passe dans un fichier lisible par tous : `sudo chmod 600 /etc/vigix/vigix.yaml` (`check-config` te prévient si besoin).

## Référence

### Général

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `site` | — | Nom du site ou du client, affiché au début des alertes : `[Maison] 🔴 NAS…` |
| `interval` | `30s` | Fréquence des vérifications (`30s`, `1m`, `5m`…), minimum `5s` |
| `alert_after` | `3` | Nombre d'échecs consécutifs avant d'alerter |

Délai avant une alerte ≈ `interval × alert_after` (1 min 30 par défaut). Le retour à la normale est annoncé dès la première vérification réussie.

### Canaux d'alerte

Tous facultatifs et cumulables. Sans aucun canal, les pannes sont seulement écrites dans le journal (`journalctl -u vigix`). Tester : `sudo vigix test-alert`.

**ntfy** — appli gratuite Android / iOS

| Clé | Rôle |
| --- | --- |
| `ntfy.url` | `https://ntfy.sh/<sujet>` ou l'adresse de ton serveur ntfy |
| `ntfy.token` | Jeton d'accès, seulement pour un serveur privé protégé |

Sur ntfy.sh, quiconque connaît le nom du sujet peut lire les alertes : choisis un nom long et imprévisible (`vigix setup` en génère un).

**E-mail**

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `email.host` | — | Serveur SMTP |
| `email.port` | `587` | `587` (STARTTLS) ou `465` (TLS direct) |
| `email.username` | — | Identifiant, souvent l'adresse e-mail |
| `email.password` | — | Mot de passe (de préférence un mot de passe d'application) |
| `email.from` | `username` | Expéditeur |
| `email.to` | — | Liste des destinataires |

Gmail : `smtp.gmail.com`, port 587, mot de passe d'application (compte avec validation en deux étapes). Microsoft 365 : `smtp.office365.com`, port 587 ; l'option « SMTP authentifié » doit être autorisée pour la boîte utilisée. Vigix refuse d'envoyer si le serveur ne chiffre pas la connexion.

**Telegram**

| Clé | Rôle |
| --- | --- |
| `telegram.token` | Jeton du bot, donné par @BotFather (`/newbot`) |
| `telegram.chat_id` | Destinataire : envoie un message à ton bot, puis ouvre `https://api.telegram.org/bot<TOKEN>/getUpdates` et relève `chat.id` |

**Webhooks** — une liste, chaque entrée :

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `url` | — | Adresse appelée en POST |
| `format` | `json` | `discord`, `slack` ou `json` |

Le format `json` envoie : `site`, `target`, `title`, `message`, `status` (`ok` / `warning` / `critical`), `recovery`, `time`. Utile pour Home Assistant, n8n, Node-RED…

### Proxmox VE

Créé automatiquement par `vigix setup` quand Vigix est installé sur un nœud Proxmox. Pour un Proxmox distant, crée le jeton à la main sur ce nœud :

```bash
pveum user add vigix@pve --comment "Supervision Vigix"
pveum acl modify / --users vigix@pve --roles PVEAuditor
pveum user token add vigix@pve monitoring --privsep 0   # note le secret affiché
```

| Clé | Rôle |
| --- | --- |
| `proxmox.url` | `https://<ip>:8006` |
| `proxmox.token_id` | `vigix@pve!monitoring` (entre guillemets) |
| `proxmox.token_secret` | Secret affiché à la création du jeton, une seule fois |
| `proxmox.insecure_tls` | `true` si le certificat est auto-signé (cas par défaut) |

Le rôle **PVEAuditor** ne permet que la lecture : Vigix ne peut rien démarrer, arrêter ni modifier.

### API locale (appli Vigix)

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `api.listen` | `0.0.0.0:9100` | Adresse et port d'écoute (HTTPS) |
| `api.token` | — | Jeton d'accès, 24 caractères minimum. **Sans jeton, l'API est désactivée** |
| `api.no_remote` | `false` | `true` coupe l'accès distant pair-à-pair (voir ci-dessous) |

`vigix setup` génère le jeton. `vigix api` affiche ce qu'il faut pour connecter l'appli : adresse, jeton et **empreinte du certificat**. Le certificat est auto-signé, créé au premier lancement à côté de la configuration (`api-cert.pem`, `api-key.pem`) ; l'appli vérifie son empreinte au lieu d'une autorité de certification.

**Accès distant, sans VPN ni port ouvert.** Hors de chez toi, l'appli n'atteint plus les adresses locales : elle envoie alors une demande de connexion chiffrée (clé `app_push.key`) par le canal de notifications, le hub répond, et les deux se connectent **en direct** grâce à WebRTC (comme un appel vidéo). Le serveur de notifications ne voit que des messages chiffrés et ne transporte pas les données ; le jeton reste exigé. Limite : si les deux côtés sont derrière un NAT très strict (certaines box 4G/5G, CGNAT symétrique), la liaison directe peut échouer : passe alors par un VPN ou une adresse joignable dans « Adresses de connexion ». Pour couper l'accès distant : `api.no_remote: true`.

Points d'entrée : `GET /api/health` (sans jeton), `GET /api/info`, `GET /api/status`, `GET /api/history` (24 h de valeurs chiffrées, un point par minute ; filtres `agent`, `check`, `hours`, `points`) (en-tête `Authorization: Bearer <jeton>`).

Pour n'autoriser que la machine elle-même : `listen: "127.0.0.1:9100"` (l'appli ne pourra alors pas s'y connecter).

**L'appli affiche « connection refused » ?** Le service ne tourne pas ou a démarré avant la création du jeton : `sudo systemctl restart vigix` (`vigix pair` le vérifie désormais). Si le **pare-feu Proxmox** est activé, autorise le port TCP 9100 (et UDP 9101 pour les annonces des agents) dans Datacenter → Firewall. L'installation Windows ouvre le port 9100 dans le pare-feu, uniquement pour les réseaux privés et de domaine.

### Hub et fédération (plusieurs machines)

Sur un site, **un agent est le hub** : il rassemble les mesures de tous les agents, construit la vue d'ensemble et **envoie seul les alertes**. Les autres agents s'y rattachent.

- `vigix setup` cherche un hub sur le réseau : s'il n'en trouve pas, cet agent devient le hub ; sinon, il le rejoindra.
- Chaque agent s'annonce toutes les 30 s (UDP 9101, réseau local). Un nouvel agent envoie une **demande d'adhésion** au hub, qui la signale (journal + alerte « Nouvel agent à valider »).
- Sur le hub, **rien n'est accepté sans toi** :
  ```bash
  vigix hub list                 # agents validés et demandes en attente
  vigix hub accept srv-docker    # valider (nom de machine ou identifiant)
  vigix hub remove srv-docker    # refuser ou retirer
  ```
- Le hub interroge chaque agent validé par son API en vérifiant l'empreinte de son certificat. Un agent qui ne répond plus → alerte 🔴 « Agent injoignable ».
- **Résilience** : un agent interrogé par son hub n'envoie pas ses propres alertes (pas de doublon) ; si le hub ne l'interroge plus pendant 3 cycles, il reprend ses alertes lui-même.

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `hub.enabled` | `false` | Cet agent est le hub du site |
| `federation.hub` | — | Adresse du hub (`192.168.20.5:9100`) quand il est dans un autre VLAN : les annonces ne traversent pas les routeurs |
| `federation.silent` | `false` | `true` : aucune annonce sur le réseau (hub joint uniquement par `federation.hub`) |
| `federation.disabled` | `false` | `true` : agent autonome, ni annonce ni adhésion |

Un agent retient le premier hub qui accepte sa demande (`joined-hub.json`) et ignore ensuite tout autre « hub » apparu sur le réseau. Pour le rattacher à un autre hub, supprime ce fichier et redémarre l'agent. La demande d'adhésion transmet au hub le jeton d'API de l'agent (lecture seule).

### Windows

| Clé | Rôle |
| --- | --- |
| `windows.ignore_services` | Services à démarrage automatique qu'il est normal de voir arrêtés (nom court, ex. `gupdate` ; comparaison par début de nom). S'ajoute à la liste intégrée |

```yaml
windows:
  ignore_services: ["MonAppliMaj", "VeeamDeploySvc"]
```

Le nom court d'un service se trouve dans `services.msc` (propriétés → « Nom du service »). Sous Windows, le fichier est `C:\ProgramData\Vigix\vigix.yaml` et on applique avec `vigix service restart`.

### Cibles

`targets` est une liste d'appareils. Seule `address` est obligatoire.

| Clé | Défaut | Rôle |
| --- | --- | --- |
| `name` | l'adresse | Nom affiché dans les alertes |
| `address` | — | Adresse IP ou nom DNS |
| `ports` | — | Ports TCP qui doivent répondre : `[22, 443]` |
| `urls` | — | Pages qui doivent répondre : `["https://192.168.1.10:8006"]` |
| `timeout` | `2s` | Délai d'attente par vérification |
| `alert` | selon le rôle | `true` / `false` : alerte ou non quand l'appareil tombe. Sans cette ligne : oui pour les hôtes et équipements réseau (box, switch, borne, NAS, serveurs, Proxmox, iLO…), non pour le reste (téléphones, PC, imprimantes, objets connectés). Réglable appareil par appareil depuis l'appli |
| `mac`, `role`, `vendor` | — | Remplis par le scan, informatifs |

Sans `ports` ni `urls`, la cible est vérifiée par **ping**.

| État | Quand |
| --- | --- |
| 🟢 | Tous les ports et pages répondent |
| 🟠 | Une partie seulement répond |
| 🔴 | Plus rien ne répond |

Une page qui demande un mot de passe (401 / 403) compte comme **en service** ; une erreur 5xx ou une absence de réponse, comme **en panne**.

### Pile (maître et secours)

```yaml
stack:
  no_preempt: false   # true : après une panne, le maître reste en attente au lieu de reprendre la main
```

Fichiers créés à côté de `vigix.yaml` (droits restreints, ils contiennent des jetons) :

| Fichier | Où | Contenu |
|---|---|---|
| `stack.json` | agents de secours | état copié par le maître : canaux d'alerte, clés de l'appli, appareils, agents de la pile et leurs jetons |
| `stack-priorities.json` | hub | priorités réglées depuis l'appli |
| `history.json` | tous | historique des graphiques (24 h), sauvegardé toutes les 5 minutes et à l'arrêt |

Retirer un agent de la pile : `vigix hub remove <machine>` sur le hub, puis supprimer son `stack.json`.

### Carte du réseau

Liens de la vue physique : sur quel équipement chaque appareil est branché. Se règle depuis l'appli (onglet **Carte** → un équipement → **Branché sur…**), qui l'écrit ici, sur le hub. Les noms sont ceux affichés dans l'appli (nom de la cible, nom de la machine).

```yaml
map:
  uplinks:
    "NAS Synology": "Switch bureau"
    "Poste de Marc": "Switch bureau"
    "Switch bureau": "Box internet"
```

Sans lien, un équipement est rattaché à la box. Un lien vers un nom inconnu, ou qui ferait une boucle, est ignoré.

## Exemples courants

**Ajouter un appareil**

```yaml
targets:
  # ... cibles existantes ...
  - name: "Imprimante accueil"
    address: 192.168.1.50
    ports: [631]
```

**Surveiller sans alerter** (PC éteint le soir, téléphone qui quitte le Wi-Fi) :

```yaml
  - name: "PC de Julie"
    address: 192.168.1.60
    alert: false
```

Le scan met `alert: false` sur tout ce qui n'est pas un hôte ou un équipement réseau : téléphones et tablettes, postes de travail, imprimantes, appareils non identifiés. Passe-la à `true` (ou active l'alerte dans l'appli : appareil → **Alertes**) pour être prévenu.

**Couper les alertes de n'importe quel élément** (conteneur arrêté exprès, VM de test, disque…) : depuis l'appli, appuie sur l'élément → « Recevoir des alertes ». Le hub l'ajoute à la liste `muted` :

```yaml
muted:
  - "docker|nextcloud"
  - "proxmox|VM win-test (105)"
  - "resources|[srv-docker] cpu"   # élément d'un autre agent : préfixé par [machine]
```

Format : `module|élément`, tel qu'affiché par l'agent. L'élément reste surveillé et visible, mais n'alerte plus.

**Ne plus surveiller un appareil** : supprime son bloc (de `- name:` jusqu'à la cible suivante), ou mets chaque ligne en commentaire avec `#`.

**Alertes plus rapides** (≈ 30 s) :

```yaml
interval: 15s
alert_after: 2
```

**Plusieurs clients** : un fichier par site, chacun avec son `site:` ; avec ntfy, un sujet par client, ou le même sujet pour tout recevoir au même endroit.

## En cas de problème

| Symptôme | Piste |
| --- | --- |
| `check-config` signale une erreur de ligne | Tabulation ou mauvaise indentation à cette ligne ou juste au-dessus |
| `mapping values are not allowed` | Une valeur contient `:` → mets-la entre guillemets |
| Aucune alerte reçue | `sudo vigix test-alert` montre quel canal échoue et pourquoi |
| Proxmox : `jeton refusé (401)` | `token_id` ou `token_secret` erroné → relance `sudo vigix setup` |
| Proxmox : `certificat refusé` | Ajoute `insecure_tls: true` |
| Que fait l'agent ? | `journalctl -u vigix -f` |
