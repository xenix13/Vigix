# Quick start

From zero to the first alert on your phone, in about ten minutes. You install an agent on one machine, which becomes the site's **hub**, then connect the app to it.

## 1. Download

Releases are published on [github.com/xenix13/vigix-releases](https://github.com/xenix13/vigix-releases/releases). Take the latest one:

| File | For |
|---|---|
| `vigix-linux-amd64.tar.gz` | Linux x86_64 (servers, Proxmox VE, x86 Synology NAS) |
| `vigix-linux-arm64.tar.gz` | 64-bit ARM Linux (64-bit Raspberry Pi, ARM NAS) |
| `vigix-windows-amd64.zip` | Windows Server and 64-bit Windows |
| `vigix-android.apk` | The app, for recent Android phones |
| `vigix-android-armv7.apk` | The app, for older 32-bit Android phones |
| `vigix-windows-app-setup.exe` | The app for Windows PCs (installer) |

## 2. Install the agent

=== "Linux"

    As root:

    ```bash
    tar xzf vigix-linux-amd64.tar.gz
    cd vigix-linux-amd64
    ./install.sh --lang en
    ```

=== "Windows"

    In PowerShell **as administrator**:

    ```powershell
    Expand-Archive .\vigix-windows-amd64.zip .
    cd vigix-windows-amd64
    Set-ExecutionPolicy -Scope Process Bypass
    .\install.ps1 -Lang en
    ```

The script asks a few questions (Enter = default choice):

1. **Language** of messages, alerts and reports: English or French (skipped with `--lang en`).
2. **Site name**: it appears at the start of every alert, for example “[Smith Dental]”.
3. **Network scan**: the devices found are offered for monitoring.
4. **Proxmox**: if detected, a read-only account is created automatically.

The service then starts and the agent becomes the site's **hub**, since it is the first one.

## 3. Install the app

On your Android phone, open the `vigix-android.apk` file and accept the installation. Android may ask you to allow app installs from your browser or file manager.

## 4. Pair the app

On the hub:

```bash
vigix pair
```

A QR code appears. In the app: **Connect my Vigix** → scan the code. Done: the app shows the site, and alerts will arrive on your phone.

!!! warning "On Windows"
    Run `vigix pair` in a PowerShell **as administrator**, otherwise it cannot read the configuration.

## 5. Check the alerts

```bash
vigix test-alert
```

Each configured channel shows ✔ or ✘ with the reason. In the app, turn on **Notifications** in the menu if it is not already done.

## What next?

- Install an agent on your other machines: it joins the hub on its own, you only need to [approve](plusieurs-machines/hub.md) it.
- Add your switches and access points over [SNMP](modules/snmp.md) to see their ports.
- Send your devices' syslog to the [logs](journaux/index.md).
- Go through the [configuration reference](configuration/reference.md) to fine-tune everything.
