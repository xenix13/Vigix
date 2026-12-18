# Agent usage

Each agent measures **what it costs its machine** and publishes it in the **Vigix agent (its own usage)** section of the machine's sheet. You do not have to take its word for it: the figure is right in front of you, with its history.

## What is counted

| Item | Content |
|---|---|
| **Processor** | In % of one core: the agent process **and the commands it runs** (PowerShell, ping, smartctl, apt…), which `Get-Process` or `ps` do not show. The most expensive commands are named, with the average since startup. |
| **Memory** | The agent's memory: the same value as the WS column of `Get-Process` on Windows, resident memory on Linux. |

Example: “4.3 % of one core (agent 1.8 %, commands 2.5 %) · powershell 2.1 %, ping 0.2 %, route 0.1 % · average since startup 5.3 %”.

## Measured orders of magnitude

| Machine | Processor | Memory |
|---|---|---|
| Hub on Windows Server, Hyper-V, 46 devices monitored, Windows logs | ≈ 4 % of one core | ≈ 35 MB |
| Simple Linux agent, not a hub | less than 1 % | ≈ 15 MB |

**At startup**, for a few minutes, the Windows Update search, reading the log history and the network scan raise the load. It is normal; the value then comes back down.

## The agent watches itself

| Threshold | State |
|---|---|
| More than **20 % of one core on average over 10 minutes** | 🟠 “heavy usage” |
| More than **512 MB** of memory | 🟠 |

The 10-minute average avoids a false alert when a long command, like the Windows Update search, is counted all at once when it ends.

If the agent uses too much, the Processor line says why: the most expensive command is named first.
