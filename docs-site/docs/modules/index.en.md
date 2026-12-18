# What Vigix monitors

Each module only starts if it detects what it monitors: a server without Docker runs no Docker code. There is nothing to enable by hand, except the devices to monitor from the agent ([targets](cibles.md)) and a few options.

| Module | Where | Content | Page |
|---|---|---|---|
| Resources | Linux, Windows | CPU, RAM, disks, load | [Resources](ressources.md) |
| Disk health | Linux, Windows | SMART, NVMe, HPE RAID through the iLO | [Disks and RAID](disques.md) |
| Proxmox | Proxmox VE | Nodes, VMs, LXC, storages | [Virtualization](virtualisation.md#proxmox-ve) |
| Hyper-V | Windows Server | VMs: state, CPU, memory | [Virtualization](virtualisation.md#hyper-v) |
| Docker | Linux | Containers: state, health, restarts | [Virtualization](virtualisation.md#docker) |
| Synology | DSM | Packages, Hyper Backup | [Synology NAS](../installation/synology.md) |
| Windows services | Windows | Stopped automatic services | [Windows](windows.md) |
| Updates | Linux, Windows | Pending, security, restart | [System updates](mises-a-jour.md) |
| Targets | From an agent | Ping, TCP ports, web pages | [Devices and targets](cibles.md) |
| SNMP | From an agent | Ports, throughput, errors, devices per port, HPE RAID | [SNMP](snmp.md) |
| Backups | Proxmox, Synology | Age of the last valid restore point, history | [Backups](sauvegardes.md) |
| Network security | Hub | New devices, ARP, DHCP, DNS | [Network security](securite-reseau.md) |
| Network flows | Linux, gateway | Who talks to whom, world map | [Network flows](flux.md) |
| Vigix agent | Everywhere | The agent's own usage | [Agent usage](agent-vigix.md) |
| Logs | Everywhere | journald, Windows logs, syslog | [Logs](../journaux/index.md) |

## Default thresholds

| | 🟠 Warning | 🔴 Critical |
|---|---|---|
| CPU, RAM | 85 % | 95 % |
| Disk full | 85 % | 95 % |
| Load (Linux), relative to the number of cores | 100 % | 200 % |
| Disk temperature | 60 °C | — |

## An “unknown” measurement

An item in ⚪ could not be measured: insufficient rights, missing tool, device not answering the request. The item's sheet gives the reason.
