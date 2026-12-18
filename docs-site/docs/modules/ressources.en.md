# Resources

Measured on each machine with an agent, at every collection. The values feed the 24-hour charts.

| Item | Linux | Windows | 🟠 | 🔴 |
|---|---|---|---|---|
| CPU | ✔ | ✔ | 85 % | 95 % |
| RAM | ✔ | ✔ | 85 % | 95 % |
| Disk | `/` | each fixed disk (C:, D:…) | 85 % | 95 % |
| Load | ✔ (1, 5, 15 min) | — | 100 % of cores | 200 % of cores |

Load is relative to the number of cores: a load of 8 on an 8-core machine counts as 100 %.

## Charts

A machine's **Charts** tab shows the last 24 hours, one point per minute. The history is kept on the agent (`history.json`), saved every 5 minutes and on shutdown. An item can be **pinned to home** with its curve.

## Inside a VM

An agent installed in a VM measures the VM itself. For the host, also install an agent on the hypervisor, or let Proxmox or Hyper-V report the VM's state as seen from outside.
