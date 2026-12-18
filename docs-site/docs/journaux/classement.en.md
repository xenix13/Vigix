# Classifying logs

Each line is filed **automatically** in a category:

**Security · System · Network · Backups · Hardware · Updates · Applications · Other**

In the configuration and in search filters, categories keep their French names (`Sécurité`, `Système`, `Réseau`, `Sauvegardes`, `Matériel`, `Mises à jour`, `Applications`, `Autres`): they are identifiers shared by every agent, and the app shows them translated.

Automatic classification relies on known Windows event IDs, sources (sshd, Kerberos, Hyper-V…) and keywords (checking whole words for short ones). It happens **when reading**: a new rule also applies to lines already kept.

## Adding your own rules

From the app: ☰ → **Log classification**, or the rules icon in the Logs tab.

Or in the configuration:

```yaml
logs:
  categories:
    - category: "Sauvegardes"
      sources: ["Veeam MP"]
      event_ids: ["190", "490"]
    - category: "Printers"             # new category
      keywords: ["spooler", "toner"]
```

A rule applies if **every criterion filled in** matches:

| Criterion | Matches if |
|---|---|
| `keywords` | At least one of the words appears in the message (case ignored) |
| `event_ids` | The Windows event ID is one of these |
| `sources` | The source is one of these |

A rule has a category and at least one criterion. Rules come **before** automatic classification, in list order. A category that does not exist yet is created.
