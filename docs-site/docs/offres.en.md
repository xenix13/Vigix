# Plans and licenses

## The plans

| | Free | Pro | Enterprise |
|---|---|---|---|
| Price | €0 | €9 / month | €29 / month |
| Agents included | 3 per site | 5 | 10, shared across all your sites |
| Extra agent | — | €2.50 / month | €3 / month |
| Monitoring, alerts, app, remote access, logs, map | ✔ | ✔ | ✔ |
| Probable cause diagnosis | | ✔ | ✔ |
| Network flows and world map | | ✔ | ✔ |
| Local network security | | ✔ | ✔ |
| Backup agents (hub failover) | | ✔ | ✔ |
| Backup audit | | | ✔ |
| Monthly PDF report | | | ✔ |

- **Yearly**: 10 months paid for 12.
- **Trial**: 15 days of the Pro plan when the account is created.
- Devices monitored **without an agent** (switches, access points, printers, iLO…) do not count.

Launch prices, which may change for new subscriptions.

## How the license works

- Each site receives a **signed license**, which carries the plan and the number of agents assigned to the site. With the Enterprise plan, you share your agents across your sites from the app (☰ → **My account**).
- The agent checks the license **locally**, by its signature: no call to a server is needed for it to be valid.
- The agent **renews it on its own** before it expires.

## If the license server becomes unreachable

Monitoring never stops:

1. The license stays valid until its **expiry**.
2. Then, **14 days of grace**: the plan stays active, the app warns you.
3. After the grace period, the site moves to the **free plan**: 3 agents; monitoring, alerts and logs keep running. Only paid features stop, and agents beyond 3 are no longer polled by the hub.

## Changing plan or agents

☰ → **My account**: choose the plan, the number of agents, monthly or yearly payment. Payment goes through Stripe; Vigix never sees your card.
