Première version complète de Vigix : agent Linux et Windows, hub, alertes et appli mobile.

## Télécharger

| Fichier | Pour |
| --- | --- |
| `vigix-android.apk` | Appli Android (autoriser les sources inconnues) |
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
- **Accès à distance sans VPN ni port ouvert** : connexion directe pair-à-pair (WebRTC) au hub quand tu n'es pas chez toi

## Limites connues

- APK et `vigix.exe` non signés avec une clé de publication (avertissements Android / SmartScreen)
- Agent Windows et scan du QR code pas encore testés sur matériel réel
- Accès distant : peut échouer si le téléphone et la box sont tous deux derrière un NAT très strict (CGNAT symétrique) → adresse VPN de secours
