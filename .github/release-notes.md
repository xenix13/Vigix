**Pré-version de test** (0.x) : la sortie officielle sera la 1.0.0. Agent Linux et Windows, hub, alertes et appli mobile.

## Télécharger

| Fichier | Pour |
| --- | --- |
| `vigix-android.apk` | Appli Android, téléphones récents 64 bits (autoriser les sources inconnues) |
| `vigix-android-armv7.apk` | Appli Android, anciens téléphones 32 bits |
| `vigix-windows-app-setup.exe` | Appli Windows (installateur), pour superviser depuis un PC |
| `vigix-windows-app.zip` | Appli Windows portable, sans installation |
| `vigix-linux-amd64.tar.gz` | Agent Linux (PC, serveurs, Proxmox, VM) |
| `vigix-linux-arm64.tar.gz` | Agent Linux ARM (Raspberry Pi 4/5…) |
| `vigix-windows-amd64.zip` | Agent Windows (serveurs et postes) |

## Installer l'agent

**Linux** (aucune compilation, Go non requis) :
```bash
tar -xzf vigix-linux-amd64.tar.gz && cd vigix-linux-amd64
sudo ./install.sh
```

**Windows** (PowerShell administrateur, dans le dossier décompressé) :
```powershell
Set-ExecutionPolicy -Scope Process Bypass
.\install.ps1
```

La configuration guidée s'occupe du reste : rôle de hub, Proxmox, scan du réseau, alertes ntfy. Ensuite, `vigix pair` affiche le QR code à scanner avec l'appli.

## Contenu

- Agent : ressources, Docker, Proxmox VE, SMART, mises à jour (apt, dnf, Windows Update), services Windows, appareils du réseau
- Découverte du réseau avec identification des appareils
- Alertes : ntfy, e-mail SMTP, Telegram, webhooks (Discord, Slack, JSON)
- Hub : rassemble les agents du site, validation de chaque nouvel agent
- API locale HTTPS (certificat épinglé, jeton)
- Appli Flutter : vue d'ensemble, agents, multi-sites, appairage par QR code
- Notifications chiffrées dans l'appli (sans appli ntfy)
- **Bandeau « Nouvelle version »** à l'ouverture de l'appli, avec **Tout mettre à jour** (agents puis appli)
- **Mises à jour depuis l'appli** : la pile d'agents (secours d'abord, maître en dernier) et l'appli Android ; versions signées, vérifiées avant installation
- **Pile maître / secours** (comme un stack de switchs) : si le hub tombe, un autre agent prend le relais en 30 s (alertes, appli, accès distant) et lui rend la main à son retour ; onglet **Pile** dans l'appli (priorités, bascule de test)
- **Carte** : vue logique = topologie de tes hôtes (VM / LXC en cercle, conteneurs repliés qui s'ouvrent en éventail), vue physique en étoile autour de la box
- Historique des graphiques sauvegardé sur disque
- **SMART derrière un contrôleur RAID** (HPE Smart Array, Dell PERC, LSI) : les disques physiques sont lus à travers le contrôleur ; sinon, un message explique pourquoi
- **Logo « la vigie »** : icône de l'appli (Android, iOS, web), icône des notifications
- **Nouveau thème** sombre graphite et bleu-violet ; carte radiale animée (trafic sur les câbles, Wi-Fi en pointillés roses, pannes qui pulsent)
- **Alertes réservées aux hôtes** par défaut (box, switch, borne, NAS, serveurs…) ; tout autre appareil s'active individuellement dans l'appli
- **Carte du réseau** : vue logique (agents, VM, conteneurs, appareils par type) et vue physique (qui est branché où, réglable depuis l'appli)
- **Accès à distance sans VPN ni port ouvert** : connexion directe pair-à-pair (WebRTC) au hub quand tu n'es pas chez toi

## Limites connues

- APK et `vigix.exe` non signés avec une clé de publication (avertissements Android / SmartScreen)
- Agent Windows et scan du QR code pas encore testés sur matériel réel
- Accès distant : peut échouer si le téléphone et la box sont tous deux derrière un NAT très strict (CGNAT symétrique) → adresse VPN de secours
