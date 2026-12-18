# NAS Synology

Un agent installé **sur le NAS** suit ses paquets (Hyper Backup, Active Backup, Container Manager…) et le résultat des sauvegardes Hyper Backup. Ses conteneurs passent par le module Docker.

!!! tip "Pas envie d'installer un agent sur le NAS ?"
    Un NAS peut aussi être surveillé **depuis un autre agent**, sans rien installer dessus : joignabilité (ping, ports 445 ou 5001) et, si tu actives SNMP dans DSM, ses interfaces réseau. Voir [Équipements et cibles](../modules/cibles.md) et [SNMP](../modules/snmp.md).

## Installer sur DSM 7

1. Dans DSM : **Panneau de configuration → Terminal et SNMP** → active le service SSH.
2. Copie le paquet sur le NAS (`vigix-linux-amd64.tar.gz` pour un modèle Intel ou AMD, `vigix-linux-arm64.tar.gz` pour un modèle ARM 64 bits).
3. Connecte-toi en SSH avec un compte administrateur, passe root, puis installe comme sur Linux :

```bash
sudo -i
tar xzf vigix-linux-amd64.tar.gz
cd vigix-linux-amd64
./install.sh
```

4. Une fois l'installation finie, tu peux désactiver SSH dans DSM : l'agent n'en a pas besoin.

## Ce qui est remonté

| Élément | Contenu |
|---|---|
| Paquets | Chaque paquet installé et s'il est en marche |
| Hyper Backup | Résultat des dernières sauvegardes |
| Docker | Conteneurs de Container Manager, comme sur tout hôte Docker |
| Sauvegardes (offre Entreprise) | Âge du dernier point de restauration valide, historique de 90 jours : voir [Sauvegardes](../modules/sauvegardes.md) |

!!! note "Mises à jour de DSM"
    Une mise à jour majeure de DSM peut retirer le service installé. Si l'agent ne répond plus après une mise à jour de DSM, relance `./install.sh --yes` depuis le paquet : la configuration est gardée.
