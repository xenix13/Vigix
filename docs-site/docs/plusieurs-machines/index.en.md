# Several machines

On a site, **one agent per machine**. One of them is the **hub**: it gathers everything, sends the alerts and answers the app. The others attach to it, and can replace it if it goes down.

- [The hub](hub.md): how agents find it, how to approve them, and the VLAN case.
- [The stack and failover](pile.md): backup agents take over if the hub goes down.

## How many agents?

A site's number of agents depends on the plan: 3 on the free plan, 5 included in Pro, 10 included in Enterprise, with extra agents available. Devices monitored **without an agent** (switches, access points, printers…) do not count. See [Plans and licenses](../offres.md).
