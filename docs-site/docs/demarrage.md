# Démarrage rapide

De zéro à la première alerte sur ton téléphone, en une dizaine de minutes. On installe un agent sur une machine, qui devient le **hub** du site, puis on y connecte l'appli.

## 1. Télécharger

Les versions sont publiées sur [github.com/xenix13/vigix-releases](https://github.com/xenix13/vigix-releases/releases). Prends la plus récente :

| Fichier | Pour |
|---|---|
| `vigix-linux-amd64.tar.gz` | Linux x86_64 (serveurs, Proxmox VE, NAS Synology x86) |
| `vigix-linux-arm64.tar.gz` | Linux ARM 64 bits (Raspberry Pi 64 bits, NAS ARM) |
| `vigix-windows-amd64.zip` | Windows Server et Windows 64 bits |
| `vigix-android.apk` | L'appli, pour les téléphones Android récents |
| `vigix-android-armv7.apk` | L'appli, pour les anciens téléphones Android 32 bits |
| `vigix-windows-app-setup.exe` | L'appli pour PC Windows (installateur) |

## 2. Installer l'agent

=== "Linux"

    En root :

    ```bash
    tar xzf vigix-linux-amd64.tar.gz
    cd vigix-linux-amd64
    ./install.sh
    ```

=== "Windows"

    Dans PowerShell **en administrateur** :

    ```powershell
    Expand-Archive .\vigix-windows-amd64.zip .
    cd vigix-windows-amd64
    Set-ExecutionPolicy -Scope Process Bypass
    .\install.ps1
    ```

Le script pose quelques questions (Entrée = choix par défaut) :

1. **Langue** des messages, alertes et rapports : français ou anglais (ou directement `--lang fr`).
2. **Nom du site** : il apparaîtra au début de chaque alerte, par exemple « [Cabinet Durand] ».
3. **Scan du réseau** : les appareils trouvés sont proposés à la surveillance.
4. **Proxmox** : s'il est détecté, un compte en lecture seule est créé tout seul.

Le service démarre ensuite et l'agent devient le **hub** du site, puisqu'il est le premier.

## 3. Installer l'appli

Sur ton téléphone Android, ouvre le fichier `vigix-android.apk` et accepte l'installation. Android peut demander d'autoriser l'installation d'applications depuis ton navigateur ou ton gestionnaire de fichiers.

## 4. Appairer l'appli

Sur le hub :

```bash
vigix pair
```

Un QR code s'affiche. Dans l'appli : **Connecter mon Vigix** → scanne le code. C'est fait : l'appli affiche le site, et les alertes arriveront sur ton téléphone.

!!! warning "Sous Windows"
    Lance `vigix pair` dans un PowerShell **en administrateur**, sinon il ne peut pas lire la configuration.

## 5. Vérifier les alertes

```bash
vigix test-alert
```

Chaque canal configuré affiche ✔ ou ✘ avec la raison. Dans l'appli, active **Notifications** dans le menu du site si ce n'est pas déjà fait.

## Et ensuite ?

- Installe un agent sur tes autres machines : il rejoint le hub tout seul, il ne reste qu'à le [valider](plusieurs-machines/hub.md).
- Ajoute tes switchs et tes bornes en [SNMP](modules/snmp.md) pour voir leurs ports.
- Fais remonter le syslog de tes équipements dans les [journaux](journaux/index.md).
- Parcours la [référence de la configuration](configuration/reference.md) pour tout ajuster.
