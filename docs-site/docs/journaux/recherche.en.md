# Searching the logs

The search bar of the **Logs** tab accepts free words and filters. Example:

```text
level:error+ host:pve,NAS source:sshd "password" -cron
```

= errors and more severe, on `pve` or `NAS`, coming from `sshd`, containing “password”, without the word “cron”.

## Filters

| Filter | Also | Example | Effect |
|---|---|---|---|
| `level:` | `niveau:` | `level:error` | One specific level |
| | | `level:warn+` | This level **and more severe** (the `+`) |
| `host:` | `hôte:`, `hote:`, `h:` | `host:srv-ad,NAS` | One or more machines |
| `source:` | `src:`, `s:` | `source:sshd` | Program or event provider |
| `cat:` | `catégorie:`, `c:` | `cat:Sécurité` | A category (see [Classifying](classement.md)) |

Categories keep their French names in filters (`Sécurité`, `Système`, `Réseau`, `Sauvegardes`, `Matériel`, `Mises à jour`, `Applications`, `Autres`): the app shows them translated.

## Levels

| Name | Also | Matches |
|---|---|---|
| `critical` | `crit`, `critique` | Emergency, alert, critical |
| `error` | `err`, `erreur` | Error |
| `warn` | `warning`, `avert`, `avertissement` | Warning |
| `info` | | Notice, information |
| `debug` | `débogage` | Debug (kept only if `logs.debug: true`) |

Windows events are converted: “Critical” → critical, “Error” → error, “Warning” → warning. An **audit failure** (for example 4625, logon refused) is classified as an error.

## Free words

- All words must appear, in any order.
- `"an exact phrase"` in quotes.
- `-word` excludes lines containing that word.
- Case is ignored.

## Windows event fields

Each event keeps its ID (`événement`), its log (`journal`) and the message detail. To find an event ID, search for it as a word: `4625`.
