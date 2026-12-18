# The hub

## How an agent joins the hub

1. At installation, `vigix setup` looks for a hub on the network. If it finds none, the agent becomes the hub; otherwise, it will join it.
2. Each agent **announces itself every 30 seconds** on the local network (UDP 9101).
3. A new agent sends a **join request** to the hub, which reports it: log, and a “New agent to approve” alert.
4. **Nothing is accepted without you.** On the hub:

```bash
vigix hub list                 # approved agents and pending requests
vigix hub accept srv-docker    # approve (machine name or ID)
vigix hub remove srv-docker    # reject or remove
```

The hub then polls each approved agent through its API, checking its certificate fingerprint. An agent that stops responding triggers the 🔴 “Agent unreachable” alert.

## No duplicates, no gaps

- An agent polled by its hub **does not send** its own alerts: the hub does it.
- If the hub stops polling it for **3 cycles**, the agent takes its alerts back itself.

## Hub in another network (VLAN)

UDP announcements do not cross routers. For an agent in another VLAN, give it the hub's address:

```yaml
federation:
  hub: "192.168.20.5:9100"
```

The agent must be able to reach the hub on TCP 9100, and vice versa.

| Key | Effect |
|---|---|
| `federation.hub` | Hub address, when announcements do not get through |
| `federation.silent: true` | No announcement on the network: the hub is only reached by its address |
| `federation.disabled: true` | Standalone agent: neither announcement nor joining |

## Changing hub

An agent remembers the first hub that accepts its request (`joined-hub.json`) and then ignores any other “hub” that appears on the network: a fake hub cannot capture it. To attach it to another hub, delete this file and restart the agent.

The join request gives the hub the agent's API token, read-only.
