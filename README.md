# Vigix

Supervision simple d'installation, gérable depuis smartphone et PC.

> Dépôt privé — tous droits réservés.

## État : V0.1 (socle de l'agent)

| Module | Ce qu'il surveille | Activation |
| --- | --- | --- |
| `resources` | CPU, RAM, disque `/`, charge | Automatique sous Linux |
| `docker` | État et santé de chaque conteneur | Si `/var/run/docker.sock` existe |

Aucune dépendance externe : uniquement la bibliothèque standard Go.

## Installation tout-en-un

Installe git, make et Go si besoin, compile, installe `vigix` dans `/usr/local/bin` et lance un test :

```bash
git clone git@github.com:xenix13/vigix.git && cd vigix
sudo ./install.sh                 # installation + test rapide
sudo ./install.sh --test-docker   # + test avec 4 conteneurs de démonstration
sudo ./install.sh --service       # + service systemd (logs : journalctl -u vigix -f)
sudo ./install.sh --uninstall     # désinstalle
```

Les options se combinent : `sudo ./install.sh --test-docker --service`.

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

Types reconnus : borne Wi-Fi, routeur / box, switch, NAS, imprimante, caméra, onduleur, Proxmox, Home Assistant, Plex, Jellyfin, téléphone / tablette.

Ne scanne que des réseaux qui t'appartiennent ou que tu es autorisé à analyser.

## Options de l'agent

| Option | Défaut | Rôle |
| --- | --- | --- |
| `--interval` | `30s` | Intervalle entre deux collectes |
| `--once` | `false` | Une seule collecte |
| `--json` | `false` | Sortie JSON |
| `--docker-socket` | `/var/run/docker.sock` | Chemin du socket Docker |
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
- [ ] Surveillance des cibles de `vigix.yaml` (ping / HTTP / TCP)
- [ ] Alertes via ntfy sur changement de statut
- [ ] API locale HTTP exposant les derniers résultats
- [ ] API Proxmox (VM, LXC), SMART, mises à jour de l'hôte
