# Disques et RAID

## Santé SMART

Vérifiée **toutes les 30 minutes**, sans réveiller les disques en veille.

| Constat | État |
|---|---|
| Test de santé SMART échoué | 🔴 « remplacer le disque » |
| Secteurs illisibles | 🔴 |
| Secteurs réalloués ou instables | 🟠 |
| NVMe : alerte critique du disque | 🔴 |
| NVMe : erreurs média | 🟠 |
| NVMe : usure de 90 % ou plus | 🟠 |
| Température de 60 °C ou plus | 🟠 |

### Linux

Le module utilise **smartmontools** (`smartctl`). `install.sh` l'installe sur une machine physique. Sans lui, l'appli indique comment l'installer :

```bash
apt install smartmontools      # Debian, Ubuntu, Proxmox
dnf install smartmontools      # RHEL et dérivés
```

Dans une VM ou un conteneur, il n'y a pas de disque physique à lire : c'est normal que le module ne remonte rien.

### Windows

La santé est lue **nativement**, par l'état des disques que Windows connaît (stockage et compteurs de fiabilité), sans rien installer. Si smartmontools pour Windows est installé dans `C:\Program Files\smartmontools`, il est utilisé à la place, pour plus de détails.

## Derrière une carte RAID

Une carte RAID matérielle ne montre au système qu'un **volume logique** (par exemple « HPE LOGICAL VOLUME »). La santé lue est celle du volume, pas celle des disques physiques : un disque qui lâche dans le RAID passe inaperçu tant que le volume tient.

### Serveurs HPE : par l'iLO

Vigix lit les disques physiques, les volumes RAID et la batterie du cache du contrôleur Smart Array **par SNMP sur l'iLO** :

1. Sur l'iLO : **Management → SNMP Settings** → active SNMP avec une communauté en lecture seule (évite « public »).
2. **iLO 5 et 6** (Gen10 et plus récents) : installe **Agentless Management Service (AMS)** sur le système du serveur. Sans lui, l'iLO ne connaît pas l'état des disques.
3. Dans l'appli : ajoute l'adresse de l'iLO comme équipement, puis sur sa fiche active **SNMP** avec ta communauté.

| Élément | Contenu | États |
|---|---|---|
| Chaque disque physique | Baie (« Port 1I Box 1 Bay 2 »), modèle, taille | 🔴 en panne · 🟠 panne prévue ou SSD usé |
| Chaque volume RAID | Niveau (RAID 1/10, 5, 6…), taille | 🔴 dégradé, en panne · 🟠 reconstruction en cours (avec le %) |
| Contrôleur | État et batterie du cache | 🟠 batterie en panne : le cache en écriture est désactivé, les écritures ralentissent |

Les résultats apparaissent dans **Santé des disques**. Un équipement sans contrôleur HPE n'est réinterrogé qu'une fois par heure sur ce point.

### Autres constructeurs

Les contrôleurs Dell (iDRAC), Lenovo (XClarity) et LSI ne sont pas encore lus. Surveille au moins leur interface de gestion comme [cible](cibles.md), et ses alertes par son propre système de notification.
