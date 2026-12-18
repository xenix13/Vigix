# Fichiers de l'agent

Tous les fichiers sont à côté de la configuration : `/etc/vigix/` sous Linux, `C:\ProgramData\Vigix\` sous Windows. Ceux qui contiennent des jetons ont des droits restreints.

| Fichier | Contenu |
|---|---|
| `vigix.yaml` | La configuration |
| `vigix.yaml.bak` | La configuration précédente, gardée par `vigix setup` |
| `api-cert.pem`, `api-key.pem` | Certificat et clé de l'API, créés au premier lancement |
| `agent-id` | Identifiant de l'agent |
| `license.json` | Licence du site |
| `hub.json` | Hub : agents validés et demandes en attente |
| `joined-hub.json` | Agent : le hub qu'il a rejoint |
| `stack.json` | Agent de secours : état copié par le maître (canaux d'alerte, clés de l'appli, équipements, jetons) |
| `stack-priorities.json` | Hub : priorités réglées dans l'appli |
| `history.json` | Historique des graphiques (24 h) |
| `events.json` | Historique des incidents (90 jours) |
| `backups.json` | Historique de l'audit des sauvegardes (90 jours) |
| `protect.json` | Sécurité du réseau : appareils connus et apprentissage |
| `seen.json` | Adresses vues pour la carte du monde |
| `eventlog.json` | Windows : dernier événement lu dans chaque journal |
| `logs/` | Journaux collectés, un fichier par jour |
| `reports/` | Rapports mensuels |
| `geo/` | Base de localisation DB-IP Lite |
| `vigix.log` | Windows : journal de l'agent, tourné à 10 Mo (sous Linux : `journalctl -u vigix`) |

À côté du binaire : `vigix.previous` (Linux) ou `vigix.previous.exe` (Windows), la version précédente, gardée par la dernière mise à jour.

## Sauvegarder un agent

Copier le dossier de configuration suffit. Sur une nouvelle machine, remets-le en place **avant** d'installer, puis installe avec `./install.sh --yes` ou `.\install.ps1 -Yes`, qui gardent la configuration existante. L'agent garde son identité, son certificat (l'appli n'a pas à être appairée de nouveau) et son historique.
