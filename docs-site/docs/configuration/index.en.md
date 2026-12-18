# Configuration

An agent's whole configuration fits in **a single YAML file**:

| System | File |
|---|---|
| Linux | `/etc/vigix/vigix.yaml` |
| Windows | `C:\ProgramData\Vigix\vigix.yaml` |

The installation creates it (`vigix setup`). Many settings are also made **from the app**, which writes them to this file, on the hub: items without alerts, map links, SNMP, log classification and forwarding, language.

## Changing it in three steps

=== "Linux"

    ```bash
    nano /etc/vigix/vigix.yaml       # 1. edit
    vigix check-config               # 2. check
    systemctl restart vigix          # 3. apply
    ```

=== "Windows"

    ```powershell
    notepad C:\ProgramData\Vigix\vigix.yaml    # 1. edit
    vigix check-config                         # 2. check
    vigix service restart                      # 3. apply
    ```

`vigix check-config` shows ✔ and a summary of what is enabled, or ✘ with the offending line.

To start over from scratch: `vigix setup`. The old file is kept as `vigix.yaml.bak`.

## The four YAML rules

1. **Spaces, never tabs**, two per level.
2. A **list** starts with a dash: `- name: ...`; the item's following lines are aligned under `name`.
3. `#` starts a **comment**.
4. **Quotes** around a value that contains `:`, `#`, `@`, `!`, or starts with a special character: `token_id: "vigix@pve!monitoring"`.

Durations are written `30s`, `5m`, `1h`, `26h`.

## Protecting the file

It contains tokens and passwords. The installation already protects it: readable by root only on Linux (`chmod 600`), by SYSTEM and administrators on Windows. `check-config` warns if the permissions are too broad.

## Minimal example

```yaml
site: "Smith Dental"
language: en

targets:
  - name: "Internet router"
    address: 192.168.1.1
  - name: "NAS"
    address: 192.168.1.40
    ports: [445]

email:
  host: smtp.office365.com
  port: 587
  username: alerts@smith-dental.com
  password: "app-password"
  to: [it@smith-dental.com]
```

Everything else has a default value. The full list: [Reference](reference.md).
