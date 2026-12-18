---
title: Documentation Vigix
hide:
  - toc
---

# Documentation Vigix

Vigix surveille tes serveurs, tes machines virtuelles et tes équipements réseau, et te prévient sur ton téléphone quand quelque chose tombe. Un **agent** léger tourne sur tes machines, une **appli** affiche tout et reçoit les alertes. Il n'y a ni serveur de supervision à monter, ni base de données à entretenir, ni cloud qui stocke tes données.

Cette documentation est faite pour que tu puisses **tout installer, régler et dépanner seul**. Vigix n'a pas de support : l'outil est conçu pour fonctionner sans, et cette documentation répond aux questions qu'un support traiterait.

<div class="vx-grid">
<a class="vx-card" href="demarrage/"><strong>Démarrage rapide</strong><span>De zéro à la première alerte en une dizaine de minutes.</span></a>
<a class="vx-card" href="installation/"><strong>Installation</strong><span>Linux, Proxmox, Windows, NAS Synology.</span></a>
<a class="vx-card" href="configuration/reference/"><strong>Référence de la configuration</strong><span>Toutes les clés de vigix.yaml, avec leurs valeurs par défaut.</span></a>
<a class="vx-card" href="modules/"><strong>Ce que Vigix surveille</strong><span>Chaque module, ses seuils et ce qu'il remonte.</span></a>
<a class="vx-card" href="reseau/"><strong>Réseau et ports</strong><span>Les flux à autoriser. Aucun port entrant depuis Internet.</span></a>
<a class="vx-card" href="depannage/"><strong>Dépannage</strong><span>Les problèmes connus et leur solution, symptôme par symptôme.</span></a>
</div>

## Ce qu'il faut savoir en trente secondes

- **Un seul binaire**, sans dépendance, pour Linux (x86_64, ARM64) et Windows (x64).
- **Un fichier de configuration** lisible : `/etc/vigix/vigix.yaml` sous Linux, `C:\ProgramData\Vigix\vigix.yaml` sous Windows.
- **Un agent par machine.** Sur chaque site, l'un d'eux sert de **hub** : il rassemble tout et envoie les alertes.
- **L'appli Android** se connecte au hub, au bureau comme à distance, sans VPN ni port ouvert.
- **Tes données restent chez toi** : mesures, journaux et historique sont stockés sur tes agents.

!!! tip "Trouver vite une réponse"
    La recherche en haut de page couvre toute la documentation. Tape un message d'erreur, une commande ou le nom d'un module.
