---
title: Vigix documentation
hide:
  - toc
---

# Vigix documentation

Vigix monitors your servers, virtual machines and network devices, and warns you on your phone when something goes down. A lightweight **agent** runs on your machines; an **app** shows everything and receives the alerts. There is no monitoring server to set up, no database to maintain and no cloud storing your data.

This documentation is written so you can **install, configure and troubleshoot everything on your own**. Vigix has no support: the tool is designed to work without it, and this documentation answers the questions a support team would handle.

<div class="vx-grid">
<a class="vx-card" href="demarrage/"><strong>Quick start</strong><span>From zero to the first alert in about ten minutes.</span></a>
<a class="vx-card" href="installation/"><strong>Installation</strong><span>Linux, Proxmox, Windows, Synology NAS.</span></a>
<a class="vx-card" href="configuration/reference/"><strong>Configuration reference</strong><span>Every vigix.yaml key, with its default value.</span></a>
<a class="vx-card" href="modules/"><strong>What Vigix monitors</strong><span>Each module, its thresholds and what it reports.</span></a>
<a class="vx-card" href="reseau/"><strong>Network and ports</strong><span>The flows to allow. No inbound port from the Internet.</span></a>
<a class="vx-card" href="depannage/"><strong>Troubleshooting</strong><span>Known problems and their fix, symptom by symptom.</span></a>
</div>

## What to know in thirty seconds

- **A single binary**, with no dependencies, for Linux (x86_64, ARM64) and Windows (x64).
- **A readable configuration file**: `/etc/vigix/vigix.yaml` on Linux, `C:\ProgramData\Vigix\vigix.yaml` on Windows.
- **One agent per machine.** On each site, one of them acts as the **hub**: it gathers everything and sends the alerts.
- **The Android app** connects to the hub, at the office or remotely, with no VPN and no open port.
- **Your data stays with you**: measurements, logs and history are stored on your agents.
- **In English or French**: the app, the agent's messages and alerts, and this documentation.

!!! tip "Find an answer fast"
    The search at the top of the page covers the whole documentation. Type an error message, a command or a module name.
