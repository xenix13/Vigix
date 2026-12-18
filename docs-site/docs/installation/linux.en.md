# Linux and Proxmox VE

Works on distributions with **systemd**: Debian, Ubuntu, Proxmox VE, RHEL, Rocky, Alma, Fedora, 64-bit Raspberry Pi OS.

## Install

As root (or with `sudo`):

```bash
tar xzf vigix-linux-amd64.tar.gz      # vigix-linux-arm64.tar.gz on ARM
cd vigix-linux-amd64
./install.sh --lang en
```

The script:

1. installs the binary in `/usr/local/bin/vigix`;
2. installs **smartmontools** on a physical machine, for disk health (useless in a VM);
3. runs the guided setup `vigix setup`: site name, network scan, Proxmox account, alert channel;
4. creates and starts the `vigix` systemd service, restarted automatically if it stops.

| Option | Effect |
|---|---|
| `--lang en` | Language of messages, alerts and reports: `en` or `fr`. Without this option, the script asks and suggests the system's language. Can be changed later from the app. |
| `--yes` | No questions, default choices. An existing configuration is **kept**. |
| `--no-service` | Does not install the systemd service |
| `--uninstall` | Removes the binary and the service (the configuration stays) |

!!! danger "Always install from a released package"
    The package contains the compiled, signed binary, with the key used to verify updates. An agent you compile yourself from the source code **then refuses every update** from the app: `install.sh` warns about it.

## Proxmox VE

Installed on a Proxmox node, `vigix setup` creates the `vigix@pve` user with the **PVEAuditor** role (read-only) and its token on its own. Vigix then sees the nodes, each VM and LXC container, the storages and the backups. It cannot start, stop or change anything.

To monitor a Proxmox **from another machine**, create the token by hand on a node:

```bash
pveum user add vigix@pve --comment "Vigix monitoring"
pveum acl modify / --users vigix@pve --roles PVEAuditor
pveum user token add vigix@pve monitoring --privsep 0   # note the secret shown
```

then fill in the [`proxmox`](../configuration/reference.md#proxmox) section of the configuration.

!!! note "Proxmox firewall"
    If the Proxmox firewall is enabled, allow **TCP 9100** (app and other agents) and **UDP 9101** (agent announcements) in Datacenter → Firewall.

## Check

```bash
systemctl status vigix          # is the service running?
journalctl -u vigix -f          # what the agent does, live
vigix --version
vigix check-config              # is the configuration valid?
```

## Useful commands

| Command | Effect |
|---|---|
| `systemctl restart vigix` | Apply a configuration change |
| `vigix setup` | Redo the guided setup (the old one is kept as `vigix.yaml.bak`) |
| `vigix pair` | Show the QR code for the app (on the hub) |
| `vigix update` | Update the agent |

All commands: [Commands](../commandes.md).
