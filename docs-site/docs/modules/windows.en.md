# Windows

## Services

Each **automatic-start** service that is stopped turns 🔴: DNS, AD DS, DHCP, Remote Desktop, SQL Server, IIS… The “Windows services” item sums up: “71 / 71 automatic services running”.

Some services start automatically and then stop normally (software updaters, one-off tasks). A built-in list already ignores them. To add more:

```yaml
windows:
  ignore_services: ["MyAppUpdater", "VeeamDeploySvc"]
```

A service's **short name** is found in `services.msc` → Properties → “Service name”. Matching is done on the start of the name.

## The rest on Windows

| Topic | Page |
|---|---|
| CPU, RAM, disks | [Resources](ressources.md) |
| Disk health | [Disks and RAID](disques.md) |
| Windows Update | [System updates](mises-a-jour.md) |
| Hyper-V | [Virtualization](virtualisation.md#hyper-v) |
| System, Application, Security logs | [Logs](../journaux/index.md) |
