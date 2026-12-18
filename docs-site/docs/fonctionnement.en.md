# How it works

## The pieces

| Piece | Role |
|---|---|
| **Agent** | One binary per machine. It measures what runs on it (resources, disks, VMs, services…), monitors the network devices assigned to it and keeps its logs. |
| **Hub** | One of the site's agents. It gathers the others' measurements, builds the overall view, alone sends the alerts and answers the app. |
| **Backup agents** | The site's other agents. They copy the hub's state and take over if it goes down (paid plans). |
| **App** | Android. It shows the site, sets up monitoring and receives notifications. |

There is **no central Vigix server** between your machines and the app: the app talks directly to the hub.

## How the app reaches the hub

- **At the office**: over direct HTTPS on the hub's port 9100. The app checks the fingerprint of the hub's certificate, saved at pairing.
- **Remotely**: over encrypted peer-to-peer (WebRTC). The app and the hub get in touch through a channel of encrypted messages on ntfy.sh, then connect directly. No port needs to be opened. Details: [remote access](appli/acces-distant.md).

## The monitoring cycle

1. Every **30 seconds** (adjustable, minimum 5 s), each agent runs its modules.
2. The hub collects the agents' results and adds them to its own.
3. A failed item is only reported after **3 consecutive failures** (adjustable), i.e. 1 min 30 by default. The return to normal is announced at the first successful check.
4. When one failure causes others (a switch going down makes the devices plugged into it unreachable), each alert gives the **probable cause**, and the diagnosis puts the cause first with the number of affected devices.

## What each module monitors

Each module only starts if it detects what it monitors: a server without Docker runs no Docker code. Full list: [What Vigix monitors](modules/index.md).

## Where the data lives

Everything is on your agents: the configuration, the chart history (24 h), the incident history (90 days), the logs (7 days). Nothing is sent to Vigix. The only outside services used are listed in [Network and ports](reseau.md).

## Language

The app, the agent and this documentation exist in English and French. The app follows the phone's language (menu ☰ → **Language** to force one). The agent writes its messages, alerts, emails and reports in the site's language, set at installation and changeable from the app.
