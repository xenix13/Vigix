# System updates

Vigix reports each machine's pending updates, including security ones, and a required restart. It **installs nothing**: it is a read-only simulation.

| System | Method | Frequency |
|---|---|---|
| Debian, Ubuntu, Proxmox | `apt-get -s dist-upgrade` (simulation, no lock) | Every 6 hours |
| RHEL and derivatives | `dnf updateinfo` | Every 6 hours |
| Windows | Windows Update, in the background | Every 6 hours |

Example: “2 update(s) available, none for security · restart required”.

| Finding | State |
|---|---|
| System up to date | 🟢 |
| Pending updates, none for security | 🟢 (shown for information) |
| At least one security update | 🟠 |
| Restart required | 🟠 |

!!! note "Startup peak on Windows"
    The Windows Update search, run when the agent starts and then every 6 hours, can keep one core busy for a few minutes. That is the cost of Windows Update itself.
