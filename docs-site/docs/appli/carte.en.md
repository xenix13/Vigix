# The network map

**Map** tab. It builds itself from the agents, the network scan and SNMP.

## Logical view: who does what

The router, then the Vigix agents with their VMs, LXC and Docker containers, then the devices sorted by type (servers, computers, phones, printers…).

- An agent installed **in a VM** places itself under it, recognized by its MAC address.
- A device found by the scan that is actually a VM does not appear twice.

## Physical view: what is plugged in where

The diagram starts at the router, then goes down to switches, access points and devices. Current traffic moves along the links as animated dots.

**Placing a device**: tap it → **Plugged into…** → choose the switch or the access point. The link is saved on the hub (`map.uplinks` section of the configuration).

**Rearranging by hand**: on the drawing, tap **Rearrange**, then hold a device, a switch or a group and drop it on the equipment it is plugged into. Handy for links between switches. A link set this way overrides the one read over SNMP. **Undo** restores the previous link, **Done** leaves the mode.

- Without a link, a device is attached to the router.
- With **SNMP** enabled on a switch, Vigix sees the devices behind each port and places them on its own. A link set by hand always wins.
- **Several devices at once**: tap a group (for example Wi-Fi) → **All plugged into…**.

## Groups

Beyond **six** computers or Wi-Fi devices under the same equipment, they are grouped into a single dot, with their count. The group takes the color of its devices' worst state and adds up their traffic.

Tap a group to open its sheet: its devices (alerting ones first), **Show on the map** to expand it, **All plugged into…**. Servers, switches, access points and NAS are never grouped.

## World map

Where the site's traffic goes, country by country (Pro and Enterprise plans). Location is done **on the hub**, with the free DB-IP Lite database (about 125 MB, updated monthly). No address is sent to an outside service. See [Network flows](../modules/flux.md).
