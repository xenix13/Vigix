# Linux et Proxmox VE

Fonctionne sur les distributions avec **systemd** : Debian, Ubuntu, Proxmox VE, RHEL, Rocky, Alma, Fedora, Raspberry Pi OS 64 bits.

## Installer

En root (ou avec `sudo`) :

```bash
tar xzf vigix-linux-amd64.tar.gz      # vigix-linux-arm64.tar.gz sur ARM
cd vigix-linux-amd64
./install.sh
```

Le script :

1. installe le binaire dans `/usr/local/bin/vigix` ;
2. installe **smartmontools** sur une machine physique, pour la santé des disques (inutile dans une VM) ;
3. lance la configuration guidée `vigix setup` : nom du site, scan du réseau, compte Proxmox, canal d'alerte ;
4. crée et démarre le service systemd `vigix`, relancé automatiquement en cas d'arrêt.

| Option | Effet |
|---|---|
| `--lang en` | Langue des messages, alertes et rapports : `fr` ou `en`. Sans cette option, le script la demande et propose celle du système. Modifiable ensuite depuis l'appli. |
| `--yes` | Aucune question, choix par défaut. Une configuration existante est **gardée**. |
| `--no-service` | N'installe pas le service systemd |
| `--uninstall` | Retire le binaire et le service (la configuration reste) |

!!! danger "Installe toujours depuis le paquet d'une version publiée"
    Le paquet contient le binaire compilé et signé, avec la clé qui permet de vérifier les mises à jour. Un agent compilé soi-même depuis le code source **refuse ensuite toute mise à jour** depuis l'appli : `install.sh` le signale par un avertissement.

## Proxmox VE

Installé sur un nœud Proxmox, `vigix setup` crée tout seul l'utilisateur `vigix@pve` avec le rôle **PVEAuditor** (lecture seule) et son jeton. Vigix voit alors les nœuds, chaque VM et conteneur LXC, les stockages et les sauvegardes. Il ne peut rien démarrer, arrêter ni modifier.

Pour surveiller un Proxmox **depuis une autre machine**, crée le jeton à la main sur un nœud :

```bash
pveum user add vigix@pve --comment "Supervision Vigix"
pveum acl modify / --users vigix@pve --roles PVEAuditor
pveum user token add vigix@pve monitoring --privsep 0   # note le secret affiché
```

puis renseigne la section [`proxmox`](../configuration/reference.md#proxmox) de la configuration.

!!! note "Pare-feu Proxmox"
    Si le pare-feu de Proxmox est activé, autorise **TCP 9100** (appli et autres agents) et **UDP 9101** (annonces des agents) dans Datacenter → Firewall.

## Vérifier

```bash
systemctl status vigix          # le service tourne ?
journalctl -u vigix -f          # ce que fait l'agent, en direct
vigix --version
vigix check-config              # la configuration est valide ?
```

## Commandes utiles

| Commande | Effet |
|---|---|
| `systemctl restart vigix` | Appliquer une modification de la configuration |
| `vigix setup` | Refaire la configuration guidée (l'ancienne est gardée en `vigix.yaml.bak`) |
| `vigix pair` | Afficher le QR code pour l'appli (sur le hub) |
| `vigix update` | Mettre l'agent à jour |

Toutes les commandes : [Commandes](../commandes.md).
