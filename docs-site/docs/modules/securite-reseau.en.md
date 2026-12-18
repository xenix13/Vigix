# Network security

The hub watches the local network for signs of intrusion or attack. Included in the **Pro** and **Enterprise** plans. Findings are visible in the app's **Security** tab.

| Finding | What happens |
|---|---|
| **New device** | A never-seen device appears. Information only by default: on a business network, new ones arrive every day. |
| **Gateway spoofing (ARP)** | Another machine pretends to be the router: a classic sign of traffic interception. |
| **IP address conflict** | Two devices use the same address. |
| **Rogue DHCP server** | A second server hands out addresses: it can divert computers to a fake gateway. The hub queries it the way a computer would, without requesting a real address. |
| **Hijacked DNS** | DNS answers are no longer consistent. |

## Learning

During the **first 24 hours**, the hub learns the network without alerting: usual devices, gateway, DHCP server. After that, only deviations are reported.

Backup agents receive this learning: if they take over, they already know the network and do not send a burst of alerts. Only one agent watches the network at a time.

## Recognizing devices

In the **Security** tab, each device seen can be recognized: its type and name are then used everywhere in the app.

## Settings

```yaml
protect:
  new_device_alert: true    # a new device triggers an alert
  # disabled: true          # disable the module
```

Each finding can also be muted from its sheet, like any alert.
