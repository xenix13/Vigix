# Security

## What is exposed

| Topic | What Vigix does |
|---|---|
| **From the Internet** | No inbound port. Remote access goes through a peer-to-peer link that the hub sets up itself, outbound. |
| **On the local network** | The API listens over HTTPS on port 9100. Without a configured token, it is disabled. On Windows, it is only open to private and domain networks. |
| **Agent rights** | root or SYSTEM, to read disks, logs and services. The agent changes nothing on the machine, with one exception: on Linux without a firewall, the `vigix_flows` nftables counting table, which blocks nothing (can be disabled). |
| **Rights on Proxmox** | PVEAuditor role: read-only. Nothing can be started, stopped or changed. |
| **SNMP** | Read-only. Use a read-only community or v3 user. |

## Authentication and encryption

- **One token per device**: each app and each agent has its own API access token (24 characters minimum).
- **Pinned certificate**: the API certificate is self-signed, created on first launch. The app saves its **SHA-256 fingerprint** at pairing and refuses any other certificate, like SSH. A fake server on the network is rejected.
- **End-to-end encrypted notifications** (AES-256-GCM) before leaving the site: ntfy.sh only carries unreadable data.
- **Remote access**: end-to-end encrypted WebRTC link; putting app and hub in touch goes through encrypted messages; the token is still required.
- **Agents joining**: nothing is accepted without approval on the hub (`vigix hub accept`). An agent remembers its hub and ignores any other “hub” that appears later.

## Signed updates

- Each version publishes the `SHA256SUMS` hash list, **signed with Ed25519**.
- Agents and the app **refuse** any file whose hash is not in a correctly signed list.
- The agent's previous version is kept for rolling back.
- Versions are published on [github.com/xenix13/vigix-releases](https://github.com/xenix13/vigix-releases).

## Data

- Measurements, history, incidents and logs stay **on your agents**. Nothing is sent to Vigix.
- The world map locates addresses on the hub, with a downloaded database: no address is sent to a location service.
- The accounts server only knows your email, your plan and your sites, for the license.

## Sensitive files

The configuration and state files contain tokens. They are created with restricted rights: `0600` on Linux, SYSTEM and administrators on Windows. See [Agent files](fichiers.md).

## Reporting a vulnerability

Write to [security contact address] with the details needed to reproduce the problem.
