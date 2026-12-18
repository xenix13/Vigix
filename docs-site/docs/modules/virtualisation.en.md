# Virtualization and containers

## Proxmox VE

Read through the **Proxmox API**, with a read-only token (PVEAuditor role): Vigix cannot start, stop or change anything. Setting up the token: [Linux and Proxmox](../installation/linux.md#proxmox-ve).

| Item | 🟢 | 🟠 | 🔴 |
|---|---|---|---|
| Node | Online | RAM ≥ 90 % | Offline, or RAM ≥ 97 % |
| VM, LXC container | Running | Stopped, paused, RAM ≥ 95 % | RAM ≥ 99 % |
| Storage | < 85 % | ≥ 85 % | ≥ 95 %, or inactive |

- A VM already stopped when the agent starts is the baseline and does not alert; a VM that stops afterwards does. For a test VM that is often off, turn off **Monitor** on its sheet.
- The result of Proxmox backups is reported too: see [Backups](sauvegardes.md).
- VM MAC addresses are used to recognize them on the map.

## Hyper-V

On a Windows Server with the Hyper-V role (`vmms` service present), the agent reads each VM at every collection:

- state (running, stopped, paused, saved);
- CPU and memory used, with the share requested under dynamic memory;
- uptime.

VMs appear in the host's **Hyper-V** section and under it on the logical map. Reading goes through PowerShell (`Get-VM`): it is most of the agent's processor usage on a Hyper-V host, around 2 % of one core.

## Docker

If the `/var/run/docker.sock` socket exists, each container is followed: stopped, restarting in a loop, unhealthy (healthcheck). Read-only, through the Docker API.

The agent must be able to read the socket: it runs as root with the installed service. Another path is given with the `--docker-socket` option.

A container stopped on purpose: turn off **Monitor** on its sheet.
