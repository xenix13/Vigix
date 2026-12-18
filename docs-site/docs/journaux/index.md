# Journaux

Chaque agent collecte les journaux de sa machine. Le hub les rassemble à la demande : l'onglet **Journaux** de l'appli cherche dans tout le site.

## Sources

| Source | Où | Réglage |
|---|---|---|
| **journald** | Linux | Automatique |
| **Journaux Windows** : System, Application, Security | Windows | Automatique. Autres journaux : `logs.windows_channels`. |
| **Syslog** des équipements | Tout agent | `logs.syslog: ":514"`, puis sur chaque équipement : serveur syslog = adresse de l'agent, port 514, UDP |

Sous Windows, l'agent est **abonné** aux journaux par l'API de Windows : il est réveillé quand un événement arrive, sans relire le journal ni lancer de programme. Au tout premier démarrage, il lit les 300 derniers événements de chaque journal, puis reprend toujours au dernier événement lu, même après un redémarrage.

```yaml
logs:
  syslog: ":514"
  windows_channels: [System, Application, Security, "Microsoft-Windows-TerminalServices-LocalSessionManager/Operational"]
```

## Stockage borné

Les journaux sont gardés sur l'agent qui les a collectés, **sans jamais remplir le disque** :

| Règle | Défaut |
|---|---|
| Durée de conservation | 7 jours (`logs.retention_days`) |
| Place maximale | 256 Mo (`logs.max_mb`) |
| Budget du jour | Passé la moitié de la place maximale dans la journée, seuls les avertissements et erreurs sont gardés |
| Garde-fou disque | Plus aucune écriture sous **1 Go** ou **5 %** d'espace libre |

Le journal propre de l'agent sous Windows (`vigix.log`) tourne à 10 Mo.

## Dans l'appli

L'onglet **Journaux** a trois vues :

| Vue | Contenu |
|---|---|
| **Résumé** | Les messages importants les plus fréquents de la période, regroupés : ce qui mérite un coup d'œil. |
| **Équipements** | Les journaux par machine ou équipement. |
| **Tout** | Toutes les lignes, avec la recherche et les filtres par catégorie. |

Les lignes identiques consécutives sont regroupées, avec leur nombre.

## La suite

- [Rechercher](recherche.md) : la syntaxe de recherche.
- [Classer](classement.md) : catégories automatiques et règles maison.
- [Alertes sur les journaux](alertes.md).
- [Transférer](transfert.md) vers un serveur syslog, un SIEM ou Graylog.
