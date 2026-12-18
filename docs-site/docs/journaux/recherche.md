# Rechercher dans les journaux

La barre de recherche de l'onglet **Journaux** accepte des mots libres et des filtres. Exemple :

```text
niveau:erreur+ hôte:pve,NAS source:sshd "mot de passe" -cron
```

= les erreurs et plus grave, sur `pve` ou `NAS`, venant de `sshd`, contenant « mot de passe », sans le mot « cron ».

## Filtres

| Filtre | Aussi | Exemple | Effet |
|---|---|---|---|
| `niveau:` | `level:` | `niveau:erreur` | Un niveau précis |
| | | `niveau:avert+` | Ce niveau **et plus grave** (le `+`) |
| `hôte:` | `hote:`, `host:`, `h:` | `hôte:srv-ad,NAS` | Une ou plusieurs machines |
| `source:` | `src:`, `s:` | `source:sshd` | Programme ou fournisseur d'événements |
| `cat:` | `catégorie:`, `c:` | `cat:Sécurité` | Une catégorie (voir [Classer](classement.md)) |

## Niveaux

| Nom | Aussi | Correspond à |
|---|---|---|
| `critique` | `crit`, `critical` | Urgence, alerte, critique |
| `erreur` | `err`, `error` | Erreur |
| `avert` | `avertissement`, `warn`, `warning` | Avertissement |
| `info` | | Notice, information |
| `debug` | `débogage` | Débogage (gardé seulement si `logs.debug: true`) |

Les événements Windows sont convertis : « Critique » → critique, « Erreur » → erreur, « Avertissement » → avertissement. Un **échec d'audit** (par exemple 4625, ouverture de session refusée) est classé en erreur.

## Mots libres

- Tous les mots doivent apparaître, dans n'importe quel ordre.
- `"une phrase exacte"` entre guillemets.
- `-mot` exclut les lignes qui contiennent ce mot.
- La casse est ignorée.

## Champs des événements Windows

Chaque événement garde son numéro (`événement`), son journal (`journal`) et le détail du message. Pour retrouver un numéro d'événement, cherche-le comme un mot : `4625`.
