# Disks and RAID

## SMART health

Checked **every 30 minutes**, without waking sleeping disks.

| Finding | State |
|---|---|
| SMART health test failed | 🔴 “replace the disk” |
| Uncorrectable sectors | 🔴 |
| Reallocated or pending sectors | 🟠 |
| NVMe: critical warning from the disk | 🔴 |
| NVMe: media errors | 🟠 |
| NVMe: wear of 90 % or more | 🟠 |
| Temperature of 60 °C or more | 🟠 |

### Linux

The module uses **smartmontools** (`smartctl`). `install.sh` installs it on a physical machine. Without it, the app says how to install it:

```bash
apt install smartmontools      # Debian, Ubuntu, Proxmox
dnf install smartmontools      # RHEL and derivatives
```

In a VM or a container, there is no physical disk to read: it is normal for the module to report nothing.

### Windows

Health is read **natively**, from the disk state Windows knows (storage and reliability counters), with nothing to install. If smartmontools for Windows is installed in `C:\Program Files\smartmontools`, it is used instead, for more detail.

## Behind a RAID card

A hardware RAID card only shows the system a **logical volume** (for example “HPE LOGICAL VOLUME”). The health read is the volume's, not the physical disks': a disk failing inside the RAID goes unnoticed as long as the volume holds.

### HPE servers: through the iLO

Vigix reads the physical disks, the RAID volumes and the cache battery of the Smart Array controller **over SNMP on the iLO**:

1. On the iLO: **Management → SNMP Settings** → enable SNMP with a read-only community (avoid “public”).
2. **iLO 5 and 6** (Gen10 and newer): install **Agentless Management Service (AMS)** on the server's operating system. Without it, the iLO does not know the disk state.
3. In the app: add the iLO's address as a device, then on its sheet enable **SNMP** with your community.

| Item | Content | States |
|---|---|---|
| Each physical disk | Bay (“Port 1I Box 1 Bay 2”), model, size | 🔴 failed · 🟠 predicted failure or worn SSD |
| Each RAID volume | Level (RAID 1/10, 5, 6…), size | 🔴 degraded, failed · 🟠 rebuilding (with the %) |
| Controller | State and cache battery | 🟠 battery failed: write cache is disabled, writes slow down |

The results appear in **Disk health**. A device without an HPE controller is only queried again once an hour on this point.

### Other vendors

Dell (iDRAC), Lenovo (XClarity) and LSI controllers are not read yet. At least monitor their management interface as a [target](cibles.md), and its alerts through its own notification system.
