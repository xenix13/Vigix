# Troubleshooting

Known problems, by symptom. Messages are quoted as they appear with `language: en`. Always start with these three checks:

=== "Linux"

    ```bash
    systemctl status vigix                 # is the service running?
    vigix check-config                     # is the configuration valid?
    journalctl -u vigix -n 50 --no-pager   # what does the agent say?
    ```

=== "Windows"

    ```powershell
    Get-Service vigix
    vigix check-config
    Get-Content C:\ProgramData\Vigix\vigix.log -Tail 50 -Encoding UTF8
    ```

## Installation

| Symptom | Cause and fix |
|---|---|
| `install.ps1` refuses to run | `Set-ExecutionPolicy -Scope Process Bypass` in the same PowerShell window, as administrator. |
| SmartScreen blocks `vigix.exe` | The executable is not yet signed with a code-signing certificate: “More info” → “Run anyway”. |
| “vigix.exe not found next to install.ps1” | Run `install.ps1` from the unzipped folder, which contains both files. |
| `check-config` points to a line | A tab or bad indentation on that line or just above. |
| `mapping values are not allowed` | A value contains `:`: put it in quotes. |

## Pairing and connection

| Symptom | Cause and fix |
|---|---|
| `vigix pair` fails on Windows | Run it in a PowerShell **as administrator**. |
| “Agent unreachable (… port 9100)” at the office | The service is not running, or a firewall blocks TCP 9100. On Proxmox, check the Datacenter firewall. A third-party antivirus can also block `vigix.exe`. |
| “connection refused” | The service is not running or started before the token was created: restart it. |
| The certificate is rejected | The hub's certificate changed (reinstall without keeping the configuration). Remove the site from the app and pair again. |
| The QR code is cut off | Enlarge the terminal window, or copy the `vigix://pair?…` code and paste it into the app. |

## Remote access

The hub must show in its log **“peer-to-peer remote access ready”**. Otherwise, read the “remote access stopped: …” line.

| Symptom | Cause and fix |
|---|---|
| “signaling server unreachable (https://ntfy.sh)” | The **phone's** network blocks ntfy.sh: filtered corporate Wi-Fi, VPN. Try over 4G or 5G; ask for an exception for `ntfy.sh` (TCP 443). |
| Works over 4G, not on one particular Wi-Fi | That Wi-Fi filters ntfy.sh or the STUN servers (UDP 19302, 3478). |
| The link fails on both sides | Very strict NAT (symmetric CGNAT, some 4G or 5G routers). Add a VPN address of the hub in ☰ → site name → **Connection addresses**. |
| The hub says “remote access stopped” | `api.no_remote: true` is set, or the hub cannot reach ntfy.sh outbound (proxy, filtering). See [Network and ports](reseau.md#proxy). |

## Alerts

| Symptom | Cause and fix |
|---|---|
| No alert received | `vigix test-alert` shows which channel fails and why. |
| No notification in the app | ☰ → **Notifications** → turn on “Receive alerts on this phone”. On some phones, exclude Vigix from battery saving. |
| Email rejected by Microsoft 365 | Allow “Authenticated SMTP” for the sending mailbox, and use port 587. |
| Email rejected by Gmail | Use an app password (2-step verification required). |
| Too many alerts for an item | Tap the item → turn off **Monitor**. For a machine switched off at night, that is the right setting. |
| A stopped VM does not trigger an alert | It was already stopped when the agent started: it is the baseline. A VM that stops afterwards alerts. |
| Alerts are in the wrong language | **Manage this site → Language of alerts and messages** in the app, or `language:` in each agent's `vigix.yaml`. |

## Updates

| Symptom | Cause and fix |
|---|---|
| “installed without a verification key” | The agent was built from the source code. Reinstall it once from a released package (`./install.sh --yes` or `.\install.ps1 -Yes`, configuration kept). |
| The app does not offer the new version | Open ☰ → **Agents and updates**: the screen asks for the latest version again. Otherwise, `vigix update` on the machine. |
| The update starts then stops | Read the reason on the updates screen, or in the agent's log (`update interrupted: …`). |
| An agent does not restart after the update | Put the previous version back: see [Rolling back](installation/mises-a-jour.md#rolling-back). |

## Resource usage

| Symptom | Cause and fix |
|---|---|
| High load a few minutes after startup | Normal: Windows Update search, reading the log history, network scan. |
| The agent uses a lot over time | Machine sheet → **Vigix agent** → **Processor**: the most expensive command is named first. |
| An odd entry named “1,9” or “2,2” among the machines | Agent on a transition version. Update it. |

## Disks

| Symptom | Cause and fix |
|---|---|
| No disk health on Linux | smartmontools missing: `apt install smartmontools`. In a VM, it is normal. |
| Only “HPE LOGICAL VOLUME” is visible | The disks are behind a RAID card: read them through the iLO. See [Disks and RAID](modules/disques.md#behind-a-raid-card). |
| The iLO answers over SNMP but without disks | Install Agentless Management Service (AMS) on the server (iLO 5 and 6). |

## Hyper-V

| Symptom | Cause and fix |
|---|---|
| VMs do not appear | The Hyper-V role must be installed on this machine (`vmms` service). The agent must run as a service, with SYSTEM rights. |

## Logs

| Symptom | Cause and fix |
|---|---|
| `Ã©` characters in `vigix.log` | PowerShell 5 reads with the wrong encoding: add `-Encoding UTF8`. The file is correct. |
| No Windows logs | Search for “Windows log” in `vigix.log`: the line says why. |
| A device's syslog does not arrive | `logs.syslog: ":514"` on the agent, UDP 514 allowed to it, and the device set to that agent's address. |
| Only warnings and errors are kept | The daily budget is reached (half of `logs.max_mb`). Raise `max_mb` or reduce the chatty syslog. |
| No more logs written | Less than 1 GB or 5 % of free disk space: the safeguard protects the machine. |

## SNMP

| Symptom | Cause and fix |
|---|---|
| “SNMP not responding” | Wrong community or credentials, SNMP disabled, or agent address not allowed on the device. |
| No device placed behind the ports | The device does not expose its MAC table over SNMP. |

## Before asking a colleague for help

Gather:

1. the version: `vigix --version`;
2. the check: `vigix check-config`;
3. the last 100 lines of the agent's log;
4. a screenshot of the relevant app screen.

**Hide the tokens, passwords and the `app_push.key` key** before sharing the configuration.
