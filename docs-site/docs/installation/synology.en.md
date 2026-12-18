# Synology NAS

An agent installed **on the NAS** follows its packages (Hyper Backup, Active Backup, Container Manager…) and the result of Hyper Backup jobs. Its containers go through the Docker module.

!!! tip "Rather not install an agent on the NAS?"
    A NAS can also be monitored **from another agent**, with nothing installed on it: reachability (ping, ports 445 or 5001) and, if you enable SNMP in DSM, its network interfaces. See [Devices and targets](../modules/cibles.md) and [SNMP](../modules/snmp.md).

## Install on DSM 7

1. In DSM: **Control Panel → Terminal & SNMP** → enable the SSH service.
2. Copy the package to the NAS (`vigix-linux-amd64.tar.gz` for an Intel or AMD model, `vigix-linux-arm64.tar.gz` for a 64-bit ARM model).
3. Log in over SSH with an administrator account, become root, then install as on Linux:

```bash
sudo -i
tar xzf vigix-linux-amd64.tar.gz
cd vigix-linux-amd64
./install.sh --lang en
```

4. Once the installation is done, you can disable SSH in DSM: the agent does not need it.

## What is reported

| Item | Content |
|---|---|
| Packages | Each installed package and whether it is running |
| Hyper Backup | Result of the latest backups |
| Docker | Container Manager containers, as on any Docker host |
| Backups (Enterprise plan) | Age of the last valid restore point, 90-day history: see [Backups](../modules/sauvegardes.md) |

!!! note "DSM updates"
    A major DSM update can remove the installed service. If the agent stops responding after a DSM update, run `./install.sh --yes` again from the package: the configuration is kept.
