# Finding your way in the app

## The five tabs

| Tab | Content |
|---|---|
| **Home** | What needs handling, the diagnosis (probable cause of current outages), recent history and a summary of each host. Customizable with the icon at the top right. |
| **Hosts** | Each machine with an agent, then the network devices. A machine opens two tabs: **Charts** (24 h) and **Status** (each monitored item). |
| **Map** | Logical view, physical view and world map of traffic. See [The network map](carte.md). |
| **Security** | Devices seen on the network, local network security alerts. See [Network security](../modules/securite-reseau.md). |
| **Logs** | The whole site's logs, classified and searchable. See [Logs](../journaux/index.md). |

## The ☰ menu

**This site**

| Entry | Role |
|---|---|
| Incident history | Every outage of the last 90 days, with start, end and duration |
| Backups | Backup audit (Enterprise plan) |
| Reports | Monthly PDF reports (Enterprise plan) |
| Log classification | Classification categories and rules |
| Agents and updates | The site's agents, their version, the stack, the update |
| Manage this site | Rename, connection addresses, language of alerts and messages, test remote access, remove the site |

**App**: Language, Notifications, My account, App updates, Add a site.

## Language

The app exists in English and French. By default, it follows the phone's language; menu ☰ → **Language** to force one.

Messages that come from the agents (item status, notifications, emails, reports) follow the **site's** language, set on its agents: **Manage this site → Language of alerts and messages**. The hub passes the setting on to every agent of the site. Item names stay the same in the data: changing language affects neither muted alerts, nor pins, nor history.

## Switching site

Tap the site name at the top of the screen. The list shows the current site first. Beyond three sites, a search bar finds a site by name or address, ignoring accents. A site's ⋮ button opens its management.

## An item's sheet

Tap any item (a disk, a VM, a service, a device):

| Setting | Effect |
|---|---|
| **Monitor: alerts and diagnosis** | When off, the item stays displayed and measured, but no longer sends alerts and no longer enters the diagnosis. Handy for a test VM or a computer switched off at night. |
| **History of this item** | Its outages and alerts over the last 90 days |
| **Pin to home** | Shown at the top of home with its value and its curve |

Depending on the item, the sheet also offers **Plugged into…** (physical map) or the **SNMP** settings.

## Colors

| | Meaning |
|---|---|
| 🟢 | All good |
| 🟠 | Warning: to watch (disk at 85 %, pending update, some ports not responding…) |
| 🔴 | Critical: down or close to failing |
| ⚪ | Unknown: the measurement could not be made |
