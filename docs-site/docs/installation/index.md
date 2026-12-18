# Installation

Un agent s'installe sur **chaque machine** à surveiller de l'intérieur : serveurs, hyperviseurs, NAS. Les équipements sans agent (switchs, bornes, imprimantes, iLO, box) sont surveillés **depuis un agent voisin**, par ping, ports, pages web ou SNMP.

## Ce qu'il faut

| | Minimum |
|---|---|
| Système | Linux x86_64 ou ARM64 avec systemd ; Windows 64 bits (serveur ou poste) |
| Droits | root sous Linux, administrateur sous Windows |
| Place | Environ 16 Mo pour le binaire. Les journaux occupent au plus 256 Mo (réglable). |
| Mémoire | De 15 à 50 Mo selon le rôle et le nombre d'équipements suivis |
| Réseau | Voir [Réseau et ports](../reseau.md). Rien d'entrant depuis Internet. |

## Choisir la page

- [Linux et Proxmox VE](linux.md) : serveurs Debian, Ubuntu, RHEL et dérivés, Proxmox, Raspberry Pi.
- [Windows](windows.md) : Windows Server (Hyper-V, AD, fichiers…) et postes.
- [NAS Synology](synology.md).

## Quel agent devient le hub ?

Le premier installé sur le site, sauf si un hub existe déjà sur le réseau : dans ce cas, le nouvel agent demande à le rejoindre. Choisis comme premier agent une machine **toujours allumée**, de préférence l'hyperviseur ou le serveur principal. Tu pourras ensuite ajouter des [agents de secours](../plusieurs-machines/pile.md).

## Après l'installation

1. [Appaire l'appli](../appli/appairage.md) avec le hub.
2. Teste les alertes : `vigix test-alert`.
3. Valide les autres agents sur le hub : `vigix hub list` puis `vigix hub accept <machine>`.
