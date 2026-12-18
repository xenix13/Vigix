# Installation

An agent is installed on **each machine** to be monitored from the inside: servers, hypervisors, NAS. Devices without an agent (switches, access points, printers, iLO, routers) are monitored **from a nearby agent**, by ping, ports, web pages or SNMP.

## What you need

| | Minimum |
|---|---|
| System | Linux x86_64 or ARM64 with systemd; 64-bit Windows (server or desktop) |
| Rights | root on Linux, administrator on Windows |
| Disk | About 16 MB for the binary. Logs take at most 256 MB (adjustable). |
| Memory | 15 to 50 MB depending on the role and the number of devices monitored |
| Network | See [Network and ports](../reseau.md). Nothing inbound from the Internet. |

## Pick the page

- [Linux and Proxmox VE](linux.md): Debian, Ubuntu, RHEL and derivative servers, Proxmox, Raspberry Pi.
- [Windows](windows.md): Windows Server (Hyper-V, AD, file server…) and desktops.
- [Synology NAS](synology.md).

## Which agent becomes the hub?

The first one installed on the site, unless a hub already exists on the network: in that case, the new agent asks to join it. Pick as first agent a machine that is **always on**, preferably the hypervisor or the main server. You can then add [backup agents](../plusieurs-machines/pile.md).

## After installing

1. [Pair the app](../appli/appairage.md) with the hub.
2. Test the alerts: `vigix test-alert`.
3. Approve the other agents on the hub: `vigix hub list`, then `vigix hub accept <machine>`.
