# Remote access

**Nothing to install, no port to open, no VPN.** Outside the site's network, the app reaches the hub over encrypted peer-to-peer, automatically.

## How it works

1. The app first tries the hub's local address (port 9100). Outside the site, it does not respond.
2. The app then sends an **encrypted connection request** on the site's message channel (ntfy.sh). The hub, which listens to this channel all the time, answers.
3. The app and the hub set up a **direct** WebRTC link, like a video call. Public STUN servers help them get through routers and firewalls.
4. All traffic then goes through this link, end-to-end encrypted. The access token is still required.

ntfy.sh is only used to put them in touch and only sees encrypted messages. It does not carry your data.

For this to work, the hub must show in its log: **“peer-to-peer remote access ready”**.

## Required flows

**Outbound** only, on the hub side as on the phone side:

| Destination | Port | Role |
|---|---|---|
| ntfy.sh | TCP 443 | Putting app and hub in touch |
| STUN servers (Google, Cloudflare) | UDP 19302 and 3478 | NAT traversal |

## Testing

☰ → site name → **Test remote access**: the app connects as if you were away from the site.

## When it does not work

- **The phone's network blocks ntfy.sh**: some corporate Wi-Fi networks or VPNs filter it. Switch to 4G or 5G to check, then ask for an exception for `ntfy.sh` (TCP 443).
- **Very strict NAT on both sides** (some 4G/5G routers, symmetric CGNAT): the direct link can fail. Add a VPN address of the hub (NetBird, Tailscale, WireGuard…) in ☰ → site name → **Connection addresses**. `vigix pair` automatically adds the hub's VPN address to the QR code if it has one.
- **Third-party antivirus on the hub**: it can block `vigix.exe`'s outbound connections. Allow them.

## Public address and ISP changes

The site list shows the site's **public address** (as seen from the Internet), which the hub looks up every 10 minutes. The local address stays visible in ☰ → site name.

Remote access does not depend on this address: after a change of ISP or router, the app keeps reaching the hub with nothing to set.

If you forwarded the hub's port (9100) on the router, ☰ → site name → **Connection addresses** → **Use it as a backup address** adds the public address to the backup addresses. It is updated automatically when it changes. The hub's certificate is checked as on any other address.

## Turning remote access off

In the hub's configuration:

```yaml
api:
  no_remote: true
```

The app will then only work on the site's network, or through a VPN address.

## Using your own ntfy server

The `app_push` section of the configuration (created by `vigix pair`) contains `server`, `topic` and `key`. Replace `server` with the address of your own ntfy server so you depend on no third-party service, then pair the app again.
