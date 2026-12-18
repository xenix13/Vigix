# Windows

For Windows Server (Hyper-V host, domain controller, file server, SQL…) and 64-bit Windows desktops.

## Install

Unzip `vigix-windows-amd64.zip`, then in **PowerShell as administrator**:

```powershell
Expand-Archive .\vigix-windows-amd64.zip .
cd vigix-windows-amd64
Set-ExecutionPolicy -Scope Process Bypass
.\install.ps1 -Lang en
```

The script:

1. installs `vigix.exe` in `C:\Program Files\Vigix` and adds it to the PATH;
2. protects `C:\ProgramData\Vigix` (configuration, state, logs): access restricted to SYSTEM and administrators;
3. runs the guided setup;
4. creates the **“Vigix” Windows service**: automatic start, restart if it stops;
5. opens **TCP 9100** and **UDP 9101** in the Windows firewall, for private and domain networks only.

| Option | Effect |
|---|---|
| `-Lang en` | Language of messages, alerts and reports: `en` or `fr`. Without this option, the script asks and suggests Windows' language. Can be changed later from the app. |
| `-Yes` | No questions. An existing configuration is **kept**: also used to reinstall or update by hand. |
| `-Uninstall` | Uninstalls the service and the binary |

!!! note "SmartScreen"
    The executable is not yet signed with a code-signing certificate: Windows SmartScreen may show a warning the first time it runs.

## What is monitored on Windows

| Module | Content |
|---|---|
| Resources | CPU, RAM, each fixed disk (C:, D:…) |
| Windows services | Each stopped automatic-start service |
| Updates | Windows Update: pending, of which security, restart required |
| Disks | SMART health, read natively by Windows, or by smartmontools if installed |
| Hyper-V | Each VM: state, CPU, memory, uptime |
| Logs | System, Application and Security, read live through the Windows API |

Details: [Windows](../modules/windows.md), [Virtualization](../modules/virtualisation.md), [Logs](../journaux/index.md).

## Check

```powershell
Get-Service vigix
vigix --version
vigix check-config
Get-Content C:\ProgramData\Vigix\vigix.log -Tail 40 -Encoding UTF8
```

!!! tip "Odd characters in the log"
    PowerShell 5 reads the file with the wrong encoding (`Ã©` instead of `é`). Add `-Encoding UTF8` to `Get-Content` or `Select-String`.

## Useful commands

| Command | Effect |
|---|---|
| `vigix service restart` | Apply a configuration change |
| `vigix service status` | Service state |
| `vigix pair` | QR code for the app (on the hub, **as administrator**) |
| `vigix update` | Update the agent |

The agent's log is `C:\ProgramData\Vigix\vigix.log`, rotated automatically at 10 MB.
