# Pairing a site

The app connects to the site's **hub**. Pairing gives it the hub's address, an access token, its certificate fingerprint and the key of the encrypted notification channel.

## With the QR code

1. On the hub, as root or administrator:
   ```bash
   vigix pair
   ```
2. In the app: **Connect my Vigix** (first site) or ☰ → site name → **Add**, then **Scan a QR code**.
3. Point at the displayed code. The app checks the certificate and adds the site.

On Windows, enlarge the PowerShell window if the QR code is cut off.

## Without a camera: paste the code

`vigix pair` also shows a text starting with `vigix://pair?`. Copy it (by email, password manager…), then in the app: **Connect a site** → paste it in **Pairing code** → **Connect**.

## Manual entry

**Enter the details manually**: address (`192.168.1.10:9100`), token and certificate fingerprint. These three values are shown by:

```bash
vigix api
```

!!! warning "The code gives access to the site"
    The QR code and the `vigix://pair?…` text contain the access token. Do not send them over a public channel and do not leave them in a shared screenshot.

## Notifications

After pairing: ☰ → **Notifications** → **Receive alerts on this phone**. Android shows a small persistent “Vigix is watching” notification: that is what lets alerts arrive in the background.

Alerts are **end-to-end encrypted** (AES-256-GCM) before leaving the site: the notification service only sees unreadable data.

## Several sites

Each client or branch is a separate site, with its own hub. Add them one by one; you then switch between them by tapping the site name at the top of the screen. Beyond three sites, a search bar finds them by name or address.

## If pairing fails

| Message | Lead |
|---|---|
| “Agent unreachable (… port 9100)” | The phone is not on the same network as the hub, or port 9100 is filtered. The app then tries remote access. |
| “signaling server unreachable (https://ntfy.sh)” | The **phone's** network blocks ntfy.sh (filtered corporate Wi-Fi, VPN). Try over 4G or 5G. |
| “connection refused” | The hub's service is not running: `systemctl restart vigix` or `vigix service restart`. |
| Fingerprint rejected | The hub's certificate changed (full reinstall). Remove the site from the app and pair again. |

More cases: [Troubleshooting](../depannage.md#pairing-and-connection).
