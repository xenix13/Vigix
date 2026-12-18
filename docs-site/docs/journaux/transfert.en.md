# Forwarding logs

Each agent can send a copy of its logs, continuously, to **your** server: Synology or QNAP NAS, rsyslog, syslog-ng, SIEM, Graylog. Vigix still keeps them for 7 days on its side.

## Setting it up from the app

**Logs** tab → **Forwarding** → turn sending on, choose the server type, the address, the transport and the minimum level. The setting is applied to **every agent of the site**.

## Formats

| Type | Format | For |
|---|---|---|
| `syslog` (default) | RFC 5424, “IETF” on a Synology | rsyslog, syslog-ng, NAS, recent SIEMs |
| `syslog-bsd` | RFC 3164, “BSD” | Servers that only accept the old format |
| `gelf` | GELF 1.1 | Graylog (“GELF UDP” or “GELF TCP” input) |

## Transports and default ports

| Transport | syslog | GELF |
|---|---|---|
| UDP | 514 | 12201 |
| TCP | 514 | 12201 |
| TLS (encrypted TCP) | 6514 | 12201 |

Over TCP, one line per message; over TLS, each message is preceded by its length (RFC 5425). The server's certificate must be trusted by the agent's machine.

## In the configuration

```yaml
logs:
  forward:
    format: syslog
    host: nas.company.lan
    port: 514
    protocol: udp          # udp, tcp or tls
    min_level: info        # erreur, avertissement, info or debug
```

## What the server receives

In RFC 5424, each line keeps its original machine, source, level and facility, the Windows event ID (as message ID) and structured data with the site and the agent:

```text
<83>1 2026-12-18T08:00:00.456Z srv-ad Microsoft-Windows-Security-Auditing - 4625 [vigix@32473 site="Smith Dental" agent="HOST-01"] An account failed to log on.
```

Multi-line messages (Windows events) are put back on a single line.

!!! warning "Update every agent first"
    Agents from a version too old to offer the format choice only know Graylog: they would send GELF to a syslog server. Update every agent of the site before switching to syslog.
