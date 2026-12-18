# Agent files

All files sit next to the configuration: `/etc/vigix/` on Linux, `C:\ProgramData\Vigix\` on Windows. Those containing tokens have restricted rights.

| File | Content |
|---|---|
| `vigix.yaml` | The configuration |
| `vigix.yaml.bak` | The previous configuration, kept by `vigix setup` |
| `api-cert.pem`, `api-key.pem` | API certificate and key, created on first launch |
| `agent-id` | Agent ID |
| `license.json` | Site license |
| `hub.json` | Hub: approved agents and pending requests |
| `joined-hub.json` | Agent: the hub it joined |
| `stack.json` | Backup agent: state copied by the master (alert channels, app keys, devices, tokens) |
| `stack-priorities.json` | Hub: priorities set in the app |
| `history.json` | Chart history (24 h) |
| `events.json` | Incident history (90 days) |
| `backups.json` | Backup audit history (90 days) |
| `protect.json` | Network security: known devices and learning |
| `seen.json` | Addresses seen for the world map |
| `eventlog.json` | Windows: last event read in each log |
| `logs/` | Collected logs, one file per day |
| `reports/` | Monthly reports |
| `geo/` | DB-IP Lite location database |
| `vigix.log` | Windows: the agent's log, rotated at 10 MB (on Linux: `journalctl -u vigix`) |

Next to the binary: `vigix.previous` (Linux) or `vigix.previous.exe` (Windows), the previous version, kept by the last update.

## Backing up an agent

Copying the configuration folder is enough. On a new machine, put it back **before** installing, then install with `./install.sh --yes` or `.\install.ps1 -Yes`, which keep the existing configuration. The agent keeps its identity, its certificate (the app does not need to be paired again) and its history.
