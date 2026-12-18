# Référence de la configuration

Toutes les sections de `vigix.yaml`, dans l'ordre du fichier d'exemple. Toutes sont facultatives sauf indication contraire. Un exemple complet et commenté est livré avec chaque version : `vigix.example.yaml`.

## Général

| Clé | Défaut | Rôle |
|---|---|---|
| `site` | — | Nom du site ou du client, au début de chaque alerte : `[Cabinet Durand] 🔴 NAS…` |
| `language` | `fr` | Langue des messages des éléments, des alertes, des e-mails, des rapports PDF, du journal et des commandes : `fr` ou `en`. Réglée à l'installation et modifiable depuis l'appli (**Gérer ce site → Langue des alertes et des messages**), pour tous les agents du site. |
| `interval` | `30s` | Fréquence des vérifications. Minimum `5s`. |
| `alert_after` | `3` | Échecs consécutifs avant d'alerter. Délai d'une alerte ≈ `interval × alert_after`, soit 1 min 30 par défaut. |
| `muted` | — | Éléments qui n'alertent plus, remplis par l'appli (« Surveiller » désactivé). Format : voir l'exemple ci-dessous. |

```yaml
muted:
  - "docker|nextcloud"
  - "proxmox|VM win-test (105)"
  - "resources|[srv-docker] cpu"   # élément d'un autre agent : préfixé par [machine]
```

## Canaux d'alerte

Tous cumulables. Détails et exemples : [Alertes](alertes.md).

### `ntfy`

| Clé | Rôle |
|---|---|
| `url` | `https://ntfy.sh/<sujet>` ou l'adresse de ton serveur ntfy |
| `token` | Jeton d'accès, pour un serveur ntfy privé protégé |

### `email`

| Clé | Défaut | Rôle |
|---|---|---|
| `host` | — | Serveur SMTP |
| `port` | `587` | `587` (STARTTLS) ou `465` (TLS direct). Vigix refuse un serveur qui ne chiffre pas. |
| `username` | — | Identifiant, souvent l'adresse e-mail |
| `password` | — | Mot de passe, de préférence d'application |
| `from` | `username` | Expéditeur |
| `to` | — | Liste des destinataires |

### `telegram`

| Clé | Rôle |
|---|---|
| `token` | Jeton du bot, donné par @BotFather |
| `chat_id` | Conversation ou groupe destinataire |

### `webhooks`

Une liste ; chaque entrée :

| Clé | Défaut | Rôle |
|---|---|---|
| `url` | — | Adresse appelée en POST |
| `format` | `json` | `json`, `teams`, `discord`, `slack` ou `googlechat` |

### `app_push`

Notifications chiffrées de l'appli. **Créée par `vigix pair`**, ne pas modifier à la main sauf `server`.

| Clé | Défaut | Rôle |
|---|---|---|
| `server` | `https://ntfy.sh` | Serveur ntfy servant de boîte aux lettres |
| `topic` | — | Canal secret |
| `key` | — | Clé AES-256 partagée avec l'appli par le QR code |

## `proxmox`

| Clé | Rôle |
|---|---|
| `url` | `https://<ip>:8006` |
| `token_id` | `vigix@pve!monitoring`, entre guillemets |
| `token_secret` | Secret affiché une seule fois à la création du jeton |
| `insecure_tls` | `true` si le certificat de Proxmox est auto-signé (cas par défaut) |

Créé automatiquement par `vigix setup` sur un nœud Proxmox. Voir [Linux et Proxmox](../installation/linux.md#proxmox-ve).

## `windows`

| Clé | Rôle |
|---|---|
| `ignore_services` | Services à démarrage automatique qu'il est normal de voir arrêtés (nom court du service, comparé par le début du nom). S'ajoute à la liste intégrée. |

## `api`

| Clé | Défaut | Rôle |
|---|---|---|
| `listen` | `0.0.0.0:9100` | Adresse et port d'écoute HTTPS |
| `token` | — | Jeton d'accès, 24 caractères minimum, généré par `vigix setup`. **Sans jeton, l'API est désactivée.** |
| `no_remote` | `false` | `true` coupe l'accès à distance pair-à-pair |

## `hub` et `federation`

| Clé | Défaut | Rôle |
|---|---|---|
| `hub.enabled` | `false` | Cet agent est le hub du site |
| `federation.hub` | — | Adresse du hub (`192.168.20.5:9100`) quand il est dans un autre réseau ou VLAN |
| `federation.silent` | `false` | Aucune annonce sur le réseau : le hub n'est joint que par `federation.hub` |
| `federation.disabled` | `false` | Agent autonome : ni annonce ni adhésion |

Voir [Plusieurs machines](../plusieurs-machines/index.md).

## `stack`

| Clé | Défaut | Rôle |
|---|---|---|
| `no_preempt` | `false` | `true` : après une panne, le hub revenu reste en attente au lieu de reprendre la main |

## `targets`

Liste des équipements surveillés depuis cet agent. Seule `address` est obligatoire.

| Clé | Défaut | Rôle |
|---|---|---|
| `name` | l'adresse | Nom affiché |
| `address` | — | Adresse IP ou nom DNS |
| `ports` | — | Ports TCP qui doivent répondre : `[22, 443]` |
| `urls` | — | Pages qui doivent répondre : `["https://192.168.1.10:8006"]` |
| `timeout` | `2s` | Délai d'attente par vérification |
| `alert` | selon le type | `false` : surveillé et affiché, jamais d'alerte |
| `snmp` | — | Interroger l'équipement en SNMP (voir ci-dessous) |
| `mac`, `role`, `vendor` | — | Remplis par le scan, pour la carte |

Sans `ports` ni `urls`, la cible est vérifiée par **ping**. Détails : [Équipements et cibles](../modules/cibles.md).

### `targets[].snmp`

| Clé | Défaut | Rôle |
|---|---|---|
| `version` | `2c` | `2c` ou `3` |
| `community` | `public` | Communauté en lecture (v2c) |
| `user` | — | Utilisateur (v3) |
| `auth_proto` | `SHA` | `SHA`, `SHA256` ou `MD5` (v3) |
| `auth_pass` | — | Mot de passe d'authentification (v3) |
| `priv_proto` | `AES` | `AES` ou `DES` (v3) ; sans `priv_pass`, pas de chiffrement |
| `priv_pass` | — | Mot de passe de chiffrement (v3) |
| `port` | `161` | Port UDP |

## `map`

| Clé | Rôle |
|---|---|
| `uplinks` | Sur quel équipement chaque appareil est branché : `"NAS": "Switch bureau"`. Rempli par l'appli (**Branché sur…**). Un lien vers un nom inconnu, ou qui ferait une boucle, est ignoré. |

## `logs`

| Clé | Défaut | Rôle |
|---|---|---|
| `retention_days` | `7` | Jours de journaux gardés |
| `max_mb` | `256` | Place maximale sur le disque |
| `syslog` | — | Écoute syslog UDP pour les équipements, par exemple `":514"` |
| `windows_channels` | System, Application, Security | Journaux Windows lus |
| `debug` | `false` | Garder aussi les messages de débogage |
| `disabled` | `false` | Ne collecter aucun journal |
| `categories` | — | Règles de classement. Voir [Classer](../journaux/classement.md). |
| `alerts` | 3 règles par défaut | Alertes sur les journaux. Voir [Alertes sur les journaux](../journaux/alertes.md). |
| `forward` | — | Copie vers un serveur syslog ou Graylog. Voir [Transférer](../journaux/transfert.md). |

## `flows`

| Clé | Défaut | Rôle |
|---|---|---|
| `netflow` | — | Écoute NetFlow v5/v9 ou IPFIX envoyé par la passerelle, par exemple `":2055"` |
| `no_geoip` | `false` | Ne pas télécharger la base de localisation (carte du monde) |
| `no_conntrack_rule` | `false` | Linux : ne pas ajouter la règle de comptage nftables (voir [Flux réseau](../modules/flux.md)) |
| `location` | déduite | Position du site, `"latitude,longitude"` |
| `location_name` | — | Nom affiché pour cette position |
| `disabled` | `false` | Ne mesurer aucun flux |

## `protect`

| Clé | Défaut | Rôle |
|---|---|---|
| `new_device_alert` | `false` | Un nouvel appareil sur le réseau déclenche une alerte (sinon, simple information) |
| `disabled` | `false` | Désactiver la sécurité du réseau local |

## `backups`

| Clé | Défaut | Rôle |
|---|---|---|
| `max_age` | `26h` | Âge maximal du dernier point de restauration valide. Au-delà : avertissement ; au triple : critique. |
| `disabled` | `false` | Désactiver l'audit des sauvegardes |

## `reports`

| Clé | Défaut | Rôle |
|---|---|---|
| `logo` | — | Image PNG ou JPEG en tête du rapport |
| `to` | destinataires de `email` | Destinataires du rapport mensuel |
| `disabled` | `false` | Ne pas envoyer de rapport |
