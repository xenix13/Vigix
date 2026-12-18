# The stack and failover

Agents work like a **switch stack**: the hub is the **master**, each approved agent is a **backup agent**. Included in the Pro and Enterprise plans.

## What a backup agent does

- The master continuously copies to it what it needs to take over: monitored devices, items without alerts, map links, alert channels, app keys, chart history.
- Agents watch each other **every 10 seconds**.
- If the master stops responding for **30 seconds**, the highest-ranked backup **takes over**: it monitors the network devices, sends the alerts, answers the app and remote access. A notification tells you: “srv-docker took over”.
- The app knows the backups' addresses and certificates: it **switches on its own**.

## The master's return

When the master comes back, it **takes over again** and tells you. To keep it on standby instead:

```yaml
stack:
  no_preempt: true
```

## Ranking

1. The highest **priority**: hub 200, other agents 100, adjustable in the app (☰ → **Agents and updates**).
2. On a tie, the oldest agent in the stack.

**Switch over now** (same screen): the master steps aside for 10 minutes, to check that failover works.

## Limits during failover

- What only the master saw from the inside (the Proxmox API of its machine, its disks, its containers) is no longer measured, but its outage is reported.
- Settings (items without alerts, map links) can be changed once the master is back.
- Agents must reach each other on the local network (TCP 9100).

## Updating the stack

Backups first, one by one, the master last; each must come back with the new version before moving on to the next. See [Updating](../installation/mises-a-jour.md).

## Removing an agent from the stack

On the hub: `vigix hub remove <machine>`, then delete that agent's `stack.json` file.
