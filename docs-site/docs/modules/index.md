# Ce que Vigix surveille

Chaque module ne démarre que s'il détecte ce qu'il surveille : un serveur sans Docker ne fait tourner aucun code Docker. Il n'y a rien à activer à la main, sauf les équipements à surveiller depuis l'agent ([cibles](cibles.md)) et quelques options.

| Module | Où | Contenu | Page |
|---|---|---|---|
| Ressources | Linux, Windows | CPU, RAM, disques, charge | [Ressources](ressources.md) |
| Santé des disques | Linux, Windows | SMART, NVMe, RAID HPE par l'iLO | [Disques et RAID](disques.md) |
| Proxmox | Proxmox VE | Nœuds, VM, LXC, stockages | [Virtualisation](virtualisation.md#proxmox-ve) |
| Hyper-V | Windows Server | VM : état, CPU, mémoire | [Virtualisation](virtualisation.md#hyper-v) |
| Docker | Linux | Conteneurs : état, santé, redémarrages | [Virtualisation](virtualisation.md#docker) |
| Synology | DSM | Paquets, Hyper Backup | [NAS Synology](../installation/synology.md) |
| Services Windows | Windows | Services automatiques arrêtés | [Windows](windows.md) |
| Mises à jour | Linux, Windows | En attente, sécurité, redémarrage | [Mises à jour des systèmes](mises-a-jour.md) |
| Cibles | Depuis un agent | Ping, ports TCP, pages web | [Équipements et cibles](cibles.md) |
| SNMP | Depuis un agent | Ports, débits, erreurs, appareils par port, RAID HPE | [SNMP](snmp.md) |
| Sauvegardes | Proxmox, Synology | Âge du dernier point valide, historique | [Sauvegardes](sauvegardes.md) |
| Sécurité du réseau | Hub | Nouveaux appareils, ARP, DHCP, DNS | [Sécurité du réseau](securite-reseau.md) |
| Flux réseau | Linux, passerelle | Qui échange avec qui, carte du monde | [Flux réseau](flux.md) |
| Agent Vigix | Partout | Consommation de l'agent lui-même | [Consommation de l'agent](agent-vigix.md) |
| Journaux | Partout | journald, journaux Windows, syslog | [Journaux](../journaux/index.md) |

## Les seuils par défaut

| | 🟠 Avertissement | 🔴 Critique |
|---|---|---|
| CPU, RAM | 85 % | 95 % |
| Disque rempli | 85 % | 95 % |
| Charge (Linux), rapportée au nombre de cœurs | 100 % | 200 % |
| Température d'un disque | 60 °C | — |

## Une mesure « inconnue »

Un élément en ⚪ n'a pas pu être mesuré : droits insuffisants, outil absent, équipement qui ne répond pas à la requête. La fiche de l'élément donne la raison.
