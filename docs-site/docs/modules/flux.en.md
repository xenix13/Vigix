# Network flows

Flows bring the map to life: who talks to whom, and with which countries. Included in the **Pro** and **Enterprise** plans.

## Two sources

### Each Linux agent

The agent reads Linux's **connection table** (conntrack) and sees its own machine's traffic.

On a machine without an active firewall, this table stays empty. The agent then adds a `vigix_flows` nftables table that **counts** new connections, without blocking anything. It is removed when the agent stops, and as soon as the connection table nears its maximum size. To not add it:

```yaml
flows:
  no_conntrack_rule: true
```

### The gateway (whole network)

To see all of the site's traffic, have the gateway (pfSense, OPNsense, MikroTik, UniFi…) send **NetFlow v5, v9 or IPFIX** to an agent, on **UDP port 2055**:

```yaml
flows:
  netflow: ":2055"
```

## World map

Every month, the hub downloads the free **DB-IP Lite** database (about 125 MB) and locates addresses itself. No address is sent to an outside service.

| Key | Role |
|---|---|
| `no_geoip: true` | Do not download the database: no world map |
| `location: "45.50,-73.57"` | Site position, if it is guessed wrong |
| `location_name: "Montreal"` | Name shown for this position |
