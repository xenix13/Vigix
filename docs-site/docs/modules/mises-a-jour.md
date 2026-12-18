# Mises à jour des systèmes

Vigix signale les mises à jour en attente de chaque machine, dont celles de sécurité, et un redémarrage nécessaire. Il **n'installe rien** : c'est une simulation en lecture seule.

| Système | Méthode | Fréquence |
|---|---|---|
| Debian, Ubuntu, Proxmox | `apt-get -s dist-upgrade` (simulation, sans verrou) | Toutes les 6 heures |
| RHEL et dérivés | `dnf updateinfo` | Toutes les 6 heures |
| Windows | Windows Update, en arrière-plan | Toutes les 6 heures |

Exemple : « 2 mise(s) à jour disponible(s), aucune de sécurité · redémarrage nécessaire ».

| Constat | État |
|---|---|
| Système à jour | 🟢 |
| Mises à jour en attente, aucune de sécurité | 🟢 (affiché pour information) |
| Au moins une mise à jour de sécurité | 🟠 |
| Redémarrage nécessaire | 🟠 |

!!! note "Pic au démarrage sous Windows"
    La recherche Windows Update, lancée au démarrage de l'agent puis toutes les 6 heures, peut occuper un cœur pendant quelques minutes. C'est le coût de Windows Update lui-même.
