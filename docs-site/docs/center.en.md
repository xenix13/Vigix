# Vigix Center

Vigix Center is a console installed at the service provider or the client: it follows **every site of a Vigix account** from a browser. It will be offered as an option of the Enterprise plan.

!!! note "First step"
    This version shows the account's sites and their outages. The full interface (the app's screens in the browser), technician accounts and actions on several sites come in the next steps. For now, the interface only listens on Center's machine (`127.0.0.1`), and a site must be reachable directly or through a VPN.

## Install

Center is the same binary as the agent. On an always-on Linux machine, as root:

```bash
vigix center service install      # creates the service and its dedicated account, without rights
vigix center login                # email and password of the Vigix account
systemctl enable --now vigix-center
```

Then, on that machine: `http://127.0.0.1:9200`.

`vigix center sites` shows the same list in the terminal.

## Sites

Center reads the sites **of the Vigix account**, the ones the app syncs. A hub paired from the app shows up in Center at the next sync (5 minutes at most). A site removed from the account is no longer followed.

The first time it meets a site, Center asks the hub for a **token of its own**, using the app's token kept in memory only for that call. Only this limited token is then kept, encrypted, in `/var/lib/vigix-center`.

## What Center can do on a site

Rights are set **on the hub**, not by Center:

| Allowed | Refused |
|---|---|
| Read status, logs, map, backups, reports | Change alert channels or log forwarding |
| Mute or unmute an item's alerts | Add targets, set up SNMP, scan the network |
| Map links, language, classification rules | Pair, approve or remove an agent |
| Request an update (the hub checks the signature itself) | Read tokens, keys, the license or the stack's full state |

Each Center request is rate-limited, and each change is written to the hub's log.

## The client stays in control

In the hub's configuration:

```yaml
center:
  read_only: true    # Center can only read
  # disabled: true   # no Center allowed
```

To remove access from every Center, on the hub:

```bash
vigix hub revoke-center
```

Center then shows “access removed by the site” and **does not enroll again on its own**, even if it still knows the app's token.

## Commands

| Command | Effect |
|---|---|
| `vigix center login` | Links Center to the Vigix account |
| `vigix center logout` | Unlinks Center from the account |
| `vigix center sites` | The sites followed and their state |
| `vigix center run` | Runs Center by hand (`--listen 127.0.0.1:9200`) |
| `vigix center service install` | `vigix-center` systemd service, under the `vigix-center` account |
| `vigix center ... --lang en` | Center's language |
