# Backups

## In every plan

**Backup failures** are reported: failed Proxmox backup jobs, failed Hyper Backup jobs on a Synology, and the “Failed backup” log rule that spots failure messages in the logs (Veeam, Windows Server Backup…).

## In-depth audit (Enterprise plan)

A visible failure is not the worst case: a backup that no longer runs at all produces no error. For each VM or backup job, the audit checks:

| Check | Result |
|---|---|
| Age of the **last valid restore point** | 🟠 beyond `max_age` (26 h by default) · 🔴 at three times |
| Number of restore points kept | Displayed |
| Abnormal size and duration | Reported compared to the job's usual values |
| History | 90 days, day by day, in ☰ → **Backups** |

Sources:

- **Proxmox VE**, with the read-only token (PVEAuditor role);
- **Hyper Backup** on a Synology, with an agent installed on the NAS.

```yaml
backups:
  max_age: 26h      # a daily backup, with a little margin
```

For a weekly backup, set for example `max_age: 170h`.

## Monthly report

The Enterprise plan sends a PDF report on the 1st of each month: availability, incidents and their probable cause, backups, new devices, overdue updates. Sent through the server of the `email` section, to the `reports.to` recipients. Also available in ☰ → **Reports**. It is written in the site's language.

```yaml
reports:
  logo: /etc/vigix/logo.png     # PNG or JPEG, at the top of the report
  to: [management@example.com]
```
