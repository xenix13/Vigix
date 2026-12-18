# Logs

Each agent collects its machine's logs. The hub gathers them on demand: the app's **Logs** tab searches the whole site.

## Sources

| Source | Where | Setting |
|---|---|---|
| **journald** | Linux | Automatic |
| **Windows logs**: System, Application, Security | Windows | Automatic. Other logs: `logs.windows_channels`. |
| Devices' **syslog** | Any agent | `logs.syslog: ":514"`, then on each device: syslog server = agent's address, port 514, UDP |

On Windows, the agent is **subscribed** to the logs through the Windows API: it is woken up when an event arrives, without rereading the log or running any program. On its very first start, it reads the last 300 events of each log, then always resumes at the last event read, even after a restart.

```yaml
logs:
  syslog: ":514"
  windows_channels: [System, Application, Security, "Microsoft-Windows-TerminalServices-LocalSessionManager/Operational"]
```

## Bounded storage

Logs are kept on the agent that collected them, **without ever filling the disk**:

| Rule | Default |
|---|---|
| Retention | 7 days (`logs.retention_days`) |
| Maximum space | 256 MB (`logs.max_mb`) |
| Daily budget | Past half of the maximum space in a day, only warnings and errors are kept |
| Disk safeguard | No more writing below **1 GB** or **5 %** of free space |

The agent's own log on Windows (`vigix.log`) rotates at 10 MB.

## In the app

The **Logs** tab has three views:

| View | Content |
|---|---|
| **Summary** | The period's most frequent important messages, grouped: what deserves a look. |
| **Equipment** | Logs per machine or device. |
| **All** | Every line, with search and category filters. |

Identical consecutive lines are grouped, with their count.

## Next

- [Searching](recherche.md): the search syntax.
- [Classifying](classement.md): automatic categories and custom rules.
- [Log alerts](alertes.md).
- [Forwarding](transfert.md) to a syslog server, a SIEM or Graylog.
