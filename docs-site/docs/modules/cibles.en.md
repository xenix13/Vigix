# Devices and targets

Devices without an agent (router, switches, access points, printers, iLO, cameras, NAS…) are monitored **from an agent**, usually the hub. They are added by the network scan, from the app, or in the `targets` section of the configuration.

## Three ways to check

```yaml
targets:
  # By ping (no ports or pages)
  - name: "Internet router"
    address: 192.168.1.1

  # TCP ports: all must respond
  - name: "File server"
    address: 192.168.1.20
    ports: [445, 3389]

  # Web pages
  - name: "UPS interface"
    address: 192.168.1.30
    urls: ["https://192.168.1.30"]
    timeout: 5s
```

| State | When |
|---|---|
| 🟢 | All ports and pages respond |
| 🟠 | Only some respond |
| 🔴 | Nothing responds any more |

A page asking for a password (401, 403) counts as **up**; a 5xx error or no response, as **down**.

## Alert or not

Without the `alert` line, Vigix decides by device type:

- **alerts** for hosts and network equipment: router, switch, access point, NAS, servers, Proxmox, iLO…;
- **no alert** for the rest: phones, computers, printers, smart devices. They stay displayed and measured.

Change it device by device from the app (sheet → **Monitor**) or with `alert: true` or `alert: false`.

## The network scan

`vigix setup` scans the network at installation. To run a scan again:

```bash
vigix discover                          # the machine's networks
vigix discover --subnet 192.168.1.0/24  # a specific network
vigix discover --output targets.yaml    # write the result to a file
```

For each address, Vigix tests common ports, reads the ARP table, looks up the DNS name, reads the web home page and guesses the device type: domain controller, RDS server, Windows workstation, Wi-Fi access point, router, switch, NAS, printer, camera, UPS, Proxmox, phone… No root rights are needed. A network larger than a /22 is reduced to the machine's /24.

The manufacturer database (MAC prefixes) is downloaded once with `vigix discover --update-oui`.

!!! warning
    Only scan networks that you own or are allowed to analyze.

## A device in another network

The agent monitoring it must be able to reach it. For an isolated VLAN, install an agent in that VLAN: it will join the hub by its address (`federation.hub`, see [The hub](../plusieurs-machines/hub.md)).
