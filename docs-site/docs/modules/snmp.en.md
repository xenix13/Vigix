# SNMP

For switches, routers, access points, firewalls, NAS and iLO. Vigix queries the device **read-only**, over SNMP **v2c** or **v3**.

## What is reported

- **Each port**: state, inbound and outbound throughput, errors.
- Device **restarts**.
- **Devices seen behind each port** (MAC address table). Vigix deduces what is plugged in where and places the devices on the [physical map](../appli/carte.md) on its own.
- **HPE servers**: physical disks, RAID volumes and cache battery, through the iLO. See [Disks and RAID](disques.md#hpe-servers-through-the-ilo).

## Enabling

**From the app**: tap the device → **SNMP** → community (v2c) or credentials (v3) → save. The hub writes it to its configuration.

**In the configuration**:

```yaml
targets:
  - name: "Office switch"
    address: 192.168.1.3
    snmp:
      community: "read-only"

  - name: "Core switch"
    address: 192.168.1.2
    snmp:
      version: "3"
      user: "vigix"
      auth_proto: SHA256      # SHA (default), SHA256 or MD5
      auth_pass: "…"
      priv_proto: AES         # AES (default) or DES
      priv_pass: "…"
```

On the device, create a **read-only** community or user, and allow the address of the agent querying it (usually the hub). Port: UDP 161, from the agent to the device.

## Automatic placement on the map

A device seen behind an access port (three MAC addresses at most on that port) is attached to this equipment. A port that sees many addresses is a link to another switch: it is not used for placement. A link set by hand in the app always wins.

## If nothing shows up

| Symptom | Lead |
|---|---|
| Item in ⚪ “SNMP not responding: …” | Wrong community or credentials, SNMP disabled, or agent address not allowed on the device |
| Ports visible, but no device placed | The device does not expose its MAC table (BRIDGE-MIB or Q-BRIDGE-MIB) over SNMP |
| iLO without disks | AMS missing from the server (iLO 5 and 6) |
