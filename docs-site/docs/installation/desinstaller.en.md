# Uninstalling

=== "Linux"

    From the package folder:

    ```bash
    ./install.sh --uninstall
    ```

    The service and the binary are removed. The configuration and data stay in `/etc/vigix`: delete that folder to erase everything.

=== "Windows"

    In PowerShell as administrator, from the package folder:

    ```powershell
    .\install.ps1 -Uninstall
    ```

    The service, the binary and the firewall rules are removed. Delete `C:\ProgramData\Vigix` to erase the configuration and data.

## Removing an agent from a site

Before uninstalling an agent that is not the hub, remove it from the site, on the hub:

```bash
vigix hub remove <machine>
```

Otherwise, the hub will report “Agent unreachable”.

## What you keep

Vigix locks nothing in:

- your logs may have been copied continuously to your own syslog or Graylog server ([Forwarding](../journaux/transfert.md));
- the configuration is a text file, reusable as is;
- no account and no data remain with Vigix.
