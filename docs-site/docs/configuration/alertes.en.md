# Alerts

## When an alert goes out

- The **first collection** is the baseline: nothing is sent at startup. A VM already stopped when the agent starts does not alert; a VM that stops afterwards does.
- An outage is announced after **`alert_after` consecutive failures** (3 by default), i.e. 1 min 30 with the 30 s interval. A single miss wakes nobody up.
- The **return to normal** is announced at the first successful check.
- Only the **hub** sends the site's alerts: no duplicates when several agents see the same outage.

For faster alerts (about 30 s):

```yaml
interval: 15s
alert_after: 2
```

## The diagnosis

When a device goes down, the ones plugged in behind it go down with it. Each alert then gives its **probable cause**:

> 💡 NAS has not responded since 14:02; probable cause: Office switch, which it depends on, went down at 14:01; 6 devices behind Office switch are affected.

In the app, the **Diagnosis** block on home puts the causes first, with the number of affected devices: you know right away where to start. Dependencies come from the physical map (**Plugged into…** and SNMP). The diagnosis also quotes the last useful log line before the outage. Included in the Pro and Enterprise plans.

## The channels

All optional and combinable. **Test them** after every change:

```bash
vigix test-alert
```

Each channel shows ✔, or ✘ with the reason for the failure.

### Vigix app

Enabled by pairing. End-to-end encrypted alerts. See [Pairing a site](../appli/appairage.md#notifications).

### Email

```yaml
email:
  host: smtp.office365.com
  port: 587
  username: alerts@example.com
  password: "app-password"
  to: [admin@example.com, technician@example.com]
```

- **Microsoft 365**: `smtp.office365.com`, port 587. “Authenticated SMTP” must be allowed for the mailbox used.
- **Gmail**: `smtp.gmail.com`, port 587, with an app password (2-step verification required).
- Vigix refuses to send if the server does not encrypt the connection.

### ntfy

```yaml
ntfy:
  url: "https://ntfy.sh/vigix-a-long-secret-name"
```

On ntfy.sh, anyone who knows the topic name can read the alerts: choose a long, unpredictable name (`vigix setup` generates one), or use your own ntfy server with `token`.

### Telegram

```yaml
telegram:
  token: "123456789:AAH..."
  chat_id: "123456789"
```

Create the bot with @BotFather (`/newbot`). To find `chat_id`: send the bot a message, open `https://api.telegram.org/bot<TOKEN>/getUpdates` and note `chat.id`.

### Webhooks

```yaml
webhooks:
  - url: "https://discord.com/api/webhooks/xxx/yyy"
    format: discord
  - url: "https://ticketing.example.com/api/vigix"
    format: json
```

| Format | For |
|---|---|
| `teams` | Microsoft Teams: in the channel, **Workflows** → “Post to a channel when a webhook request is received”, then paste the flow's address |
| `discord` | Discord: channel settings → Integrations → Webhooks |
| `slack` | Slack, and compatible tools: Mattermost, Rocket.Chat |
| `googlechat` | Google Chat: Apps & integrations → Webhooks |
| `json` | Anything else (see below) |

The `json` format sends a POST with: `site`, `target`, `title`, `message`, `status` (`ok`, `warning`, `critical`), `recovery`, `time`. Useful for a ticketing tool, Home Assistant, n8n or Node-RED.

## Language of alerts

Alerts, emails and reports are written in the site's language (`language: en` or `fr`), set at installation and changeable from the app: **Manage this site → Language of alerts and messages**.

## Muting an item

In the app, tap the item → turn off **Monitor: alerts and diagnosis**. It stays measured and displayed, but no longer alerts. The hub adds it to the `muted` list of its configuration.

Devices found by the scan that are neither hosts nor network equipment (phones, computers, printers, smart devices) are added **without alerts** by default (`alert: false`). Turn them on one by one if needed.

## History

Each incident is kept for **90 days**, with its start, end and duration: ☰ → **Incident history**, or from an item's sheet.
