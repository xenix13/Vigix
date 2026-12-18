# Sauvegardes

## Dans toutes les offres

Les **échecs de sauvegarde** remontent : tâches de sauvegarde Proxmox en échec, sauvegardes Hyper Backup en échec sur un Synology, et la règle de journaux « Sauvegarde échouée » qui repère les messages d'échec dans les journaux (Veeam, Windows Server Backup…).

## Audit approfondi (offre Entreprise)

Un échec visible n'est pas le pire cas : une sauvegarde qui ne tourne plus du tout ne produit aucune erreur. L'audit vérifie, pour chaque VM ou tâche de sauvegarde :

| Vérification | Résultat |
|---|---|
| Âge du **dernier point de restauration valide** | 🟠 au-delà de `max_age` (26 h par défaut) · 🔴 au triple |
| Nombre de points gardés | Affiché |
| Taille et durée anormales | Signalées par rapport à l'habitude de la tâche |
| Historique | 90 jours, jour par jour, dans ☰ → **Sauvegardes** |

Sources :

- **Proxmox VE**, avec le jeton en lecture (rôle PVEAuditor) ;
- **Hyper Backup** sur un Synology, avec un agent installé sur le NAS.

```yaml
backups:
  max_age: 26h      # une sauvegarde quotidienne, avec un peu de marge
```

Pour une sauvegarde hebdomadaire, mets par exemple `max_age: 170h`.

## Rapport mensuel

L'offre Entreprise envoie le 1er de chaque mois un rapport PDF : disponibilité, incidents et leur cause probable, sauvegardes, nouveaux appareils, mises à jour en retard. Envoyé par le serveur de la section `email`, aux destinataires de `reports.to`. Consultable aussi dans ☰ → **Rapports**.

```yaml
reports:
  logo: /etc/vigix/logo.png     # PNG ou JPEG, en tête du rapport
  to: [direction@exemple.fr]
```
