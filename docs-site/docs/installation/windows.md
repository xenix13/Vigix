# Windows

Pour Windows Server (hôte Hyper-V, contrôleur de domaine, serveur de fichiers, SQL…) et les postes Windows 64 bits.

## Installer

Décompresse `vigix-windows-amd64.zip`, puis dans **PowerShell en administrateur** :

```powershell
Expand-Archive .\vigix-windows-amd64.zip .
cd vigix-windows-amd64
Set-ExecutionPolicy -Scope Process Bypass
.\install.ps1
```

Le script :

1. installe `vigix.exe` dans `C:\Program Files\Vigix` et l'ajoute au PATH ;
2. protège `C:\ProgramData\Vigix` (configuration, état, journaux) : accès réservé à SYSTEM et aux administrateurs ;
3. lance la configuration guidée ;
4. crée le **service Windows « Vigix »** : démarrage automatique, redémarrage en cas d'arrêt ;
5. ouvre dans le pare-feu Windows **TCP 9100** et **UDP 9101**, pour les réseaux privés et de domaine uniquement.

| Option | Effet |
|---|---|
| `-Lang en` | Langue des messages, alertes et rapports : `fr` ou `en`. Sans cette option, le script la demande et propose celle de Windows. Modifiable ensuite depuis l'appli. |
| `-Yes` | Aucune question. Une configuration existante est **gardée** : sert aussi à réinstaller ou mettre à jour à la main. |
| `-Uninstall` | Désinstalle le service et le binaire |

!!! note "SmartScreen"
    L'exécutable n'est pas encore signé par un certificat de code : Windows SmartScreen peut afficher un avertissement au premier lancement.

## Ce qui est surveillé sous Windows

| Module | Contenu |
|---|---|
| Ressources | CPU, RAM, chaque disque fixe (C:, D:…) |
| Services Windows | Chaque service à démarrage automatique arrêté |
| Mises à jour | Windows Update : en attente, dont sécurité, redémarrage nécessaire |
| Disques | Santé SMART, lue nativement par Windows, ou par smartmontools s'il est installé |
| Hyper-V | Chaque VM : état, CPU, mémoire, depuis quand elle tourne |
| Journaux | System, Application et Security, lus en direct par l'API de Windows |

Détails : [Windows](../modules/windows.md), [Virtualisation](../modules/virtualisation.md), [Journaux](../journaux/index.md).

## Vérifier

```powershell
Get-Service vigix
vigix --version
vigix check-config
Get-Content C:\ProgramData\Vigix\vigix.log -Tail 40 -Encoding UTF8
```

!!! tip "Caractères bizarres dans le journal"
    PowerShell 5 lit le fichier dans le mauvais encodage (`Ã©` au lieu de `é`). Ajoute `-Encoding UTF8` à `Get-Content` ou `Select-String`.

## Commandes utiles

| Commande | Effet |
|---|---|
| `vigix service restart` | Appliquer une modification de la configuration |
| `vigix service status` | État du service |
| `vigix pair` | QR code pour l'appli (sur le hub, **en administrateur**) |
| `vigix update` | Mettre l'agent à jour |

Le journal de l'agent est `C:\ProgramData\Vigix\vigix.log`, tourné automatiquement à 10 Mo.
