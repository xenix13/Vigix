# Sécurité

## Ce qui est exposé

| Sujet | Ce que fait Vigix |
|---|---|
| **Depuis Internet** | Aucun port entrant. L'accès à distance passe par une liaison pair-à-pair que le hub établit lui-même, en sortant. |
| **Sur le réseau local** | L'API écoute en HTTPS sur le port 9100. Sans jeton configuré, elle est désactivée. Sous Windows, elle n'est ouverte qu'aux réseaux privés et de domaine. |
| **Droits de l'agent** | root ou SYSTEM, pour lire les disques, les journaux et les services. L'agent ne modifie rien sur la machine, à une exception près : sous Linux sans pare-feu, la table nftables de comptage `vigix_flows`, qui ne bloque rien (désactivable). |
| **Droits sur Proxmox** | Rôle PVEAuditor : lecture seule. Rien ne peut être démarré, arrêté ni modifié. |
| **SNMP** | Lecture seule. Utilise une communauté ou un utilisateur v3 en lecture. |

## Authentification et chiffrement

- **Un jeton par appareil** : chaque appli et chaque agent a son propre jeton d'accès à l'API (24 caractères minimum).
- **Certificat épinglé** : le certificat de l'API est auto-signé, créé au premier lancement. L'appli enregistre son **empreinte SHA-256** à l'appairage et refuse tout autre certificat, comme SSH. Un faux serveur sur le réseau est refusé.
- **Notifications chiffrées de bout en bout** (AES-256-GCM) avant de quitter le site : ntfy.sh ne transporte que des données illisibles.
- **Accès à distance** : liaison WebRTC chiffrée de bout en bout ; la mise en relation passe par des messages chiffrés ; le jeton reste exigé.
- **Adhésion des agents** : rien n'est accepté sans validation sur le hub (`vigix hub accept`). Un agent retient son hub et ignore tout autre « hub » apparu ensuite.

## Mises à jour signées

- Chaque version publie la liste des empreintes `SHA256SUMS`, **signée en Ed25519**.
- Les agents et l'appli **refusent** tout fichier dont l'empreinte ne figure pas dans une liste correctement signée.
- L'ancienne version de l'agent est gardée pour revenir en arrière.
- Les versions sont publiées sur [github.com/xenix13/vigix-releases](https://github.com/xenix13/vigix-releases).

## Données

- Mesures, historique, incidents et journaux restent **sur tes agents**. Rien n'est envoyé à Vigix.
- La carte du monde localise les adresses sur le hub, avec une base téléchargée : aucune adresse n'est envoyée à un service de localisation.
- Le serveur de comptes ne connaît que ton e-mail, ton offre et tes sites, pour la licence.

## Fichiers sensibles

La configuration et les fichiers d'état contiennent des jetons. Ils sont créés avec des droits restreints : `0600` sous Linux, SYSTEM et administrateurs sous Windows. Voir [Fichiers de l'agent](fichiers.md).

## Signaler une faille

Écris à [adresse de contact sécurité] avec les détails nécessaires pour reproduire le problème.
