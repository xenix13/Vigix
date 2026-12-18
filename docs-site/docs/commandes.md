# Commandes

À lancer en **root** sous Linux, dans un PowerShell **en administrateur** sous Windows. Le fichier de configuration par défaut est `/etc/vigix/vigix.yaml` ou `C:\ProgramData\Vigix\vigix.yaml` ; l'option `--config` en désigne un autre.

## Installation et configuration

| Commande | Effet |
|---|---|
| `vigix setup` | Configuration guidée : nom du site, scan du réseau, compte Proxmox, canal d'alerte. L'ancien fichier est gardé en `vigix.yaml.bak`. Options : `--yes` (sans question), `--site "Nom"`, `--lang en` (langue des messages). |
| `vigix check-config` | Vérifie le fichier et résume ce qu'il active. ✘ avec la ligne en cause en cas d'erreur. |
| `vigix test-alert` | Envoie une alerte de test sur chaque canal : ✔ ou ✘ avec la raison. |

## Appli

| Commande | Effet |
|---|---|
| `vigix pair` | QR code et code `vigix://pair?…` pour l'appli. Crée le canal de notifications chiffré s'il manque. Option `--address <ip>` pour imposer l'adresse mise dans le code. |
| `vigix api` | Adresse, jeton et empreinte du certificat, pour une saisie à la main dans l'appli. |

## Plusieurs machines

| Commande | Effet |
|---|---|
| `vigix hub list` | Agents validés et demandes en attente |
| `vigix hub accept <machine>` | Valider un agent (nom de machine ou identifiant) |
| `vigix hub remove <machine>` | Refuser ou retirer un agent |

## Mises à jour

| Commande | Effet |
|---|---|
| `vigix update --check` | Version installée et dernière version publiée |
| `vigix update` | Installe la dernière version, vérifiée par signature, et redémarre le service |

## Service

| Linux | Windows | Effet |
|---|---|---|
| `systemctl status vigix` | `vigix service status` | État |
| `systemctl restart vigix` | `vigix service restart` | Redémarrer, pour appliquer la configuration |
| `systemctl stop vigix` | `vigix service stop` | Arrêter |
| `systemctl start vigix` | `vigix service start` | Démarrer |
| `journalctl -u vigix -f` | `Get-Content C:\ProgramData\Vigix\vigix.log -Tail 50 -Wait -Encoding UTF8` | Suivre ce que fait l'agent |

## Scan du réseau

| Commande | Effet |
|---|---|
| `vigix discover` | Scanne les réseaux de la machine et affiche les appareils trouvés |
| `vigix discover --subnet 192.168.1.0/24` | Scanne un réseau précis (plusieurs, séparés par des virgules) |
| `vigix discover --output fichier.yaml` | Écrit les cibles trouvées dans un fichier |
| `vigix discover --update-oui` | Télécharge la base des fabricants (préfixes MAC) |

Options : `--timeout 500ms` (délai par connexion), `--workers 256` (connexions simultanées).

## Lancer l'agent à la main

Utile pour tester, service arrêté :

| Commande | Effet |
|---|---|
| `vigix --once` | Une collecte, affichée, puis quitte |
| `vigix --once --json` | Idem, en JSON |
| `vigix --interval 10s` | Boucle avec un autre intervalle |
| `vigix --version` | Version |
| `vigix --docker-socket <chemin>` | Autre chemin pour le socket Docker |
