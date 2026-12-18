# Ressources

Mesurées sur chaque machine qui a un agent, à chaque collecte. Les valeurs alimentent les graphiques sur 24 heures.

| Élément | Linux | Windows | 🟠 | 🔴 |
|---|---|---|---|---|
| CPU | ✔ | ✔ | 85 % | 95 % |
| RAM | ✔ | ✔ | 85 % | 95 % |
| Disque | `/` | chaque disque fixe (C:, D:…) | 85 % | 95 % |
| Charge | ✔ (1, 5, 15 min) | — | 100 % des cœurs | 200 % des cœurs |

La charge est rapportée au nombre de cœurs : une charge de 8 sur une machine à 8 cœurs vaut 100 %.

## Graphiques

L'onglet **Graphiques** d'une machine montre les 24 dernières heures, un point par minute. L'historique est gardé sur l'agent (`history.json`), sauvegardé toutes les 5 minutes et à l'arrêt. Un élément peut être **épinglé sur l'accueil** avec sa courbe.

## Dans une VM

Un agent installé dans une VM mesure la VM elle-même. Pour l'hôte, installe aussi un agent sur l'hyperviseur, ou laisse Proxmox ou Hyper-V remonter l'état de la VM vu de l'extérieur.
