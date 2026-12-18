# Alertes sur les journaux

Une règle observe les journaux sur une période et alerte quand assez de lignes correspondent.

## Règles par défaut

Sans liste `logs.alerts`, trois règles sont actives :

| Règle | Déclenche quand |
|---|---|
| Message critique | Une ligne de niveau critique |
| Échecs de connexion répétés | 10 échecs de connexion en 5 minutes |
| Sauvegarde échouée | Un message d'échec de sauvegarde |

Chaque règle se coupe depuis l'appli, comme n'importe quelle alerte.

## Écrire ses règles

```yaml
logs:
  alerts:
    - name: "Message critique"
      query: "niveau:critique"
      window: 15m
    - name: "Onduleur sur batterie"
      any: ["on battery", "sur batterie"]
      window: 10m
    - name: "Erreurs disque"
      query: "niveau:erreur+ hôte:NAS"
      any: ["ata", "i/o error", "smart"]
      threshold: 3
      window: 30m
      warning: true
```

| Clé | Défaut | Rôle |
|---|---|---|
| `name` | — | Nom de l'alerte |
| `query` | — | Recherche, avec la même syntaxe que l'appli (voir [Rechercher](recherche.md)) |
| `any` | — | Au moins un de ces textes (casse ignorée) |
| `threshold` | `1` | Nombre de lignes nécessaires |
| `window` | `15m` | Période observée |
| `warning` | `false` | Avertissement 🟠 au lieu de critique 🔴 |
| `disabled` | `false` | Désactiver la règle |

!!! note
    Définir `logs.alerts` **remplace** les trois règles par défaut. Recopie celles que tu veux garder.
