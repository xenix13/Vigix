# Updating

## From the app (recommended)

Menu ☰ → **Agents and updates** → **Update the stack**.

The hub updates the agents **one by one**, starting with the backup agents and ending with itself:

1. the agent downloads the new version;
2. it checks its **signature** and its hash;
3. it replaces its binary, keeping the old one next to it (`vigix.previous`);
4. it restarts and must come back **with the new version** within 4 minutes.

If a step fails, **everything stops**: the following agents are not touched, and the app shows the error.

Opening the screen immediately asks for the latest published version. Otherwise, each agent asks again every 30 minutes.

## From the command line

On the machine, as root or administrator:

```bash
vigix update --check     # shows the installed version and the latest published one
vigix update             # installs the latest version and restarts the service
```

`vigix update` queries GitHub directly, without waiting for the 30 minutes.

## Rolling back

The previous version is kept next to the binary. To put it back:

=== "Linux"

    ```bash
    systemctl stop vigix
    mv /usr/local/bin/vigix.previous /usr/local/bin/vigix
    systemctl start vigix
    ```

=== "Windows"

    ```powershell
    vigix service stop
    Move-Item -Force "C:\Program Files\Vigix\vigix.previous.exe" "C:\Program Files\Vigix\vigix.exe"
    vigix service start
    ```

## Reinstalling over it

A released package installs over the old version, **configuration kept**: `./install.sh --yes` on Linux, `.\install.ps1 -Yes` on Windows. It is also the fix when an agent refuses to update.

## Error messages

| Message | Cause and fix |
|---|---|
| “installed without a verification key” | The agent was built from the source code. Reinstall it once from a released package. |
| “is not signed” | The published version has no signed hash list: it is rejected for safety. Wait for the next version. |
| “download …” or “version list …” | The agent cannot reach `github.com` or `api.github.com` (proxy, filtering). See [Network and ports](../reseau.md). |
| “The update starts when the hub is the master” | A backup agent has taken over. Wait for the hub to come back, or update from the command line. |

## The app

Menu ☰ → **App updates** → **Install**. Android asks for a confirmation. The app also checks the file's signature and hash.
