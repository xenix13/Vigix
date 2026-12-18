# Log alerts

A rule watches the logs over a period and alerts when enough lines match.

## Default rules

Without a `logs.alerts` list, three rules are active:

| Rule | Triggers when |
|---|---|
| Critical message | A critical-level line |
| Repeated logon failures | 10 logon failures in 5 minutes |
| Failed backup | A backup failure message |

Each rule can be muted from the app, like any alert.

## Writing your own rules

```yaml
logs:
  alerts:
    - name: "Critical message"
      query: "level:critical"
      window: 15m
    - name: "UPS on battery"
      any: ["on battery", "sur batterie"]
      window: 10m
    - name: "Disk errors"
      query: "level:error+ host:NAS"
      any: ["ata", "i/o error", "smart"]
      threshold: 3
      window: 30m
      warning: true
```

| Key | Default | Role |
|---|---|---|
| `name` | — | Alert name |
| `query` | — | Search, with the same syntax as the app (see [Searching](recherche.md)) |
| `any` | — | At least one of these texts (case ignored) |
| `threshold` | `1` | Number of lines needed |
| `window` | `15m` | Period watched |
| `warning` | `false` | Warning 🟠 instead of critical 🔴 |
| `disabled` | `false` | Disable the rule |

!!! note
    Defining `logs.alerts` **replaces** the three default rules. Copy the ones you want to keep.
