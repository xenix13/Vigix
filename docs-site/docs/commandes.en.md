# Commands

Run them as **root** on Linux, in a PowerShell **as administrator** on Windows. The default configuration file is `/etc/vigix/vigix.yaml` or `C:\ProgramData\Vigix\vigix.yaml`; the `--config` option points to another one. Commands answer in the language set in the configuration (`language`).

## Installation and configuration

| Command | Effect |
|---|---|
| `vigix setup` | Guided setup: site name, network scan, Proxmox account, alert channel. The old file is kept as `vigix.yaml.bak`. Options: `--yes` (no questions), `--site "Name"`, `--lang en` (language of messages). |
| `vigix check-config` | Checks the file and sums up what it enables. ✘ with the offending line on error. |
| `vigix test-alert` | Sends a test alert on each channel: ✔ or ✘ with the reason. |

## App

| Command | Effect |
|---|---|
| `vigix pair` | QR code and `vigix://pair?…` code for the app. Creates the encrypted notification channel if missing. Option `--address <ip>` to force the address put in the code. |
| `vigix api` | Address, token and certificate fingerprint, for manual entry in the app. |

## Several machines

| Command | Effect |
|---|---|
| `vigix hub list` | Approved agents and pending requests |
| `vigix hub accept <machine>` | Approve an agent (machine name or ID) |
| `vigix hub remove <machine>` | Reject or remove an agent |

## Updates

| Command | Effect |
|---|---|
| `vigix update --check` | Installed version and latest published version |
| `vigix update` | Installs the latest version, verified by signature, and restarts the service |

## Service

| Linux | Windows | Effect |
|---|---|---|
| `systemctl status vigix` | `vigix service status` | State |
| `systemctl restart vigix` | `vigix service restart` | Restart, to apply the configuration |
| `systemctl stop vigix` | `vigix service stop` | Stop |
| `systemctl start vigix` | `vigix service start` | Start |
| `journalctl -u vigix -f` | `Get-Content C:\ProgramData\Vigix\vigix.log -Tail 50 -Wait -Encoding UTF8` | Follow what the agent does |

## Network scan

| Command | Effect |
|---|---|
| `vigix discover` | Scans the machine's networks and shows the devices found |
| `vigix discover --subnet 192.168.1.0/24` | Scans a specific network (several, comma-separated) |
| `vigix discover --output file.yaml` | Writes the targets found to a file |
| `vigix discover --update-oui` | Downloads the manufacturer database (MAC prefixes) |

Options: `--timeout 500ms` (timeout per connection), `--workers 256` (simultaneous connections).

## Running the agent by hand

Useful for testing, with the service stopped:

| Command | Effect |
|---|---|
| `vigix --once` | One collection, displayed, then exits |
| `vigix --once --json` | Same, in JSON |
| `vigix --interval 10s` | Loop with another interval |
| `vigix --version` | Version |
| `vigix --docker-socket <path>` | Another path for the Docker socket |
