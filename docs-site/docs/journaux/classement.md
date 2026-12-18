# Classer les journaux

Chaque ligne est rangée **toute seule** dans une catégorie :

**Sécurité · Système · Réseau · Sauvegardes · Matériel · Mises à jour · Applications · Autres**

Le classement automatique s'appuie sur les numéros d'événement Windows connus, les sources (sshd, Kerberos, Hyper-V…) et des mots clés (en vérifiant les mots entiers pour les mots courts). Il se fait **à la lecture** : une nouvelle règle s'applique aussi aux lignes déjà gardées.

## Ajouter ses règles

Depuis l'appli : ☰ → **Classement des journaux**, ou l'icône des règles dans l'onglet Journaux.

Ou dans la configuration :

```yaml
logs:
  categories:
    - category: "Sauvegardes"
      sources: ["Veeam MP"]
      event_ids: ["190", "490"]
    - category: "Imprimantes"          # nouvelle catégorie
      keywords: ["spooler", "toner"]
```

Une règle s'applique si **chaque critère renseigné** correspond :

| Critère | Correspond si |
|---|---|
| `keywords` | Au moins un des mots apparaît dans le message (casse ignorée) |
| `event_ids` | Le numéro d'événement Windows est l'un de ceux-là |
| `sources` | La source est l'une de celles-là |

Une règle a une catégorie et au moins un critère. Les règles passent **avant** le classement automatique, dans l'ordre de la liste. Une catégorie qui n'existe pas encore est créée.
