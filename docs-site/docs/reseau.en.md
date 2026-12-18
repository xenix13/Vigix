# Network and ports

**From the Internet: no inbound port.** Nothing to open or forward on the firewall, not even for remote access.

## Local network

| Direction | Port | Use | When |
|---|---|---|---|
| To each agent | **TCP 9100** | HTTPS API: the app at the office, the hub polling the agents | Always |
| Between agents | **UDP 9101** | Announcements: a site's agents find each other on their own | Always, unless `federation.silent` |
| To an agent | UDP 514 | Receiving devices' syslog | If `logs.syslog` is set |
| To an agent | UDP 2055 | NetFlow v5/v9 or IPFIX from the gateway | If `flows.netflow` is set |
| From an agent | UDP 161 | SNMP to switches, access points, iLO | For SNMP devices |
| From an agent | ICMP, TCP, HTTP(S) | Checking targets | For targets |

On Windows, `install.ps1` opens TCP 9100 and UDP 9101 in the Windows firewall itself, for **private and domain** networks only. On Proxmox with the firewall enabled, allow them in Datacenter → Firewall.

## To the Internet (outbound only)

| Destination | Port | Use | If blocked |
|---|---|---|---|
| `ntfy.sh` | TCP 443 | Putting app and hub in touch for remote access, encrypted app notifications | No remote access and no notifications in the app. Replaceable by your own ntfy server. |
| STUN servers (Google, Cloudflare) | UDP 19302, 3478 | NAT traversal for remote access | Remote access may fail |
| `api.github.com`, `github.com` | TCP 443 | Checking and downloading updates | No updates from the app |
| Vigix accounts server | TCP 443 | Renewing the license | 14 days of grace after expiry, then free plan. Monitoring keeps running. |
| DB-IP Lite database | TCP 443 | World map, once a month, from the hub | No world map |
| Your SMTP server | TCP 587 or 465 | Email alerts | No email |
| `api.telegram.org`, webhooks | TCP 443 | Telegram and webhook alerts | No such channel |

## On the phone side

For remote access, the app needs the same outbound access as the hub: **ntfy.sh** (TCP 443) and the **STUN** servers (UDP). A filtered corporate Wi-Fi or a VPN can block them: check over 4G or 5G.

## Proxy

The agent uses the standard `HTTPS_PROXY` and `NO_PROXY` environment variables for its outbound HTTPS access (updates, notifications, license, world map). The peer-to-peer link of remote access does not go through an HTTP proxy.

The variables must be seen **by the service**:

=== "Linux"

    ```bash
    systemctl edit vigix
    # add:
    # [Service]
    # Environment=HTTPS_PROXY=http://proxy.example.lan:3128
    # Environment=NO_PROXY=localhost,127.0.0.1,.example.lan
    systemctl restart vigix
    ```

=== "Windows"

    Set `HTTPS_PROXY` as a **system** environment variable, then restart the machine: the Windows service manager only rereads system variables at boot.
