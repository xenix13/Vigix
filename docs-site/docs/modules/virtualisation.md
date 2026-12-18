# Virtualisation et conteneurs

## Proxmox VE

Lu par l'**API de Proxmox**, avec un jeton en lecture seule (rôle PVEAuditor) : Vigix ne peut rien démarrer, arrêter ni modifier. Installation du jeton : [Linux et Proxmox](../installation/linux.md#proxmox-ve).

| Élément | 🟢 | 🟠 | 🔴 |
|---|---|---|---|
| Nœud | En ligne | RAM ≥ 90 % | Hors ligne, ou RAM ≥ 97 % |
| VM, conteneur LXC | En marche | Arrêté, en pause, RAM ≥ 95 % | RAM ≥ 99 % |
| Stockage | < 85 % | ≥ 85 % | ≥ 95 %, ou inactif |

- Une VM déjà arrêtée au démarrage de l'agent sert de référence et n'alerte pas ; une VM qui s'arrête ensuite, oui. Pour une VM de test souvent éteinte, désactive **Surveiller** sur sa fiche.
- Le résultat des sauvegardes Proxmox remonte aussi : voir [Sauvegardes](sauvegardes.md).
- Les adresses MAC des VM servent à les reconnaître sur la carte.

## Hyper-V

Sur un Windows Server avec le rôle Hyper-V (service `vmms` présent), l'agent lit chaque VM à chaque collecte :

- état (en marche, arrêtée, en pause, enregistrée) ;
- CPU et mémoire utilisée, avec la part demandée en mémoire dynamique ;
- depuis quand elle tourne.

Les VM apparaissent dans la section **Hyper-V** de l'hôte et sous lui sur la carte logique. La lecture passe par PowerShell (`Get-VM`) : c'est l'essentiel de la consommation processeur de l'agent sur un hôte Hyper-V, autour de 2 % d'un cœur.

## Docker

Si le socket `/var/run/docker.sock` existe, chaque conteneur est suivi : arrêté, en boucle de redémarrage, en mauvaise santé (healthcheck). Lecture seule, par l'API de Docker.

L'agent doit pouvoir lire le socket : il tourne en root avec le service installé. Un autre chemin se donne avec l'option `--docker-socket`.

Un conteneur arrêté exprès : désactive **Surveiller** sur sa fiche.
