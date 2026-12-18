# Dépannage

Les problèmes connus, par symptôme. Commence toujours par ces trois vérifications :

=== "Linux"

    ```bash
    systemctl status vigix                 # le service tourne ?
    vigix check-config                     # la configuration est valide ?
    journalctl -u vigix -n 50 --no-pager   # que dit l'agent ?
    ```

=== "Windows"

    ```powershell
    Get-Service vigix
    vigix check-config
    Get-Content C:\ProgramData\Vigix\vigix.log -Tail 50 -Encoding UTF8
    ```

## Installation

| Symptôme | Cause et solution |
|---|---|
| `install.ps1` refuse de s'exécuter | `Set-ExecutionPolicy -Scope Process Bypass` dans la même fenêtre PowerShell, en administrateur. |
| SmartScreen bloque `vigix.exe` | L'exécutable n'est pas encore signé par un certificat de code : « Informations complémentaires » → « Exécuter quand même ». |
| « vigix.exe introuvable à côté de install.ps1 » | Lance `install.ps1` depuis le dossier décompressé, qui contient les deux fichiers. |
| `check-config` signale une ligne | Une tabulation ou une mauvaise indentation à cette ligne ou juste au-dessus. |
| `mapping values are not allowed` | Une valeur contient `:` : mets-la entre guillemets. |

## Appairage et connexion

| Symptôme | Cause et solution |
|---|---|
| `vigix pair` échoue sous Windows | Lance-le dans un PowerShell **en administrateur**. |
| « Agent injoignable (… port 9100) » au bureau | Le service ne tourne pas, ou un pare-feu bloque TCP 9100. Sous Proxmox, vérifie le pare-feu du Datacenter. Un antivirus tiers peut aussi bloquer `vigix.exe`. |
| « connection refused » | Le service ne tourne pas ou a démarré avant la création du jeton : redémarre-le. |
| Le certificat est refusé | Le certificat du hub a changé (réinstallation sans garder la configuration). Retire le site de l'appli et appaire de nouveau. |
| Le QR code est coupé | Agrandis la fenêtre du terminal, ou copie le code `vigix://pair?…` et colle-le dans l'appli. |

## Accès à distance

Le hub doit afficher dans son journal **« accès distant pair-à-pair prêt »**. Sinon, lis la ligne « accès distant arrêté : … ».

| Symptôme | Cause et solution |
|---|---|
| « serveur de signalisation injoignable (https://ntfy.sh) » | Le réseau **du téléphone** bloque ntfy.sh : Wi-Fi d'entreprise filtré, VPN. Essaie en 4G ou 5G ; demande une exception pour `ntfy.sh` (TCP 443). |
| Ça marche en 4G, pas sur un Wi-Fi précis | Ce Wi-Fi filtre ntfy.sh ou les serveurs STUN (UDP 19302, 3478). |
| La liaison échoue des deux côtés | NAT très strict (CGNAT symétrique, certaines box 4G ou 5G). Ajoute une adresse VPN du hub dans ☰ → nom du site → **Adresses de connexion**. |
| Le hub dit « accès distant arrêté » | `api.no_remote: true` est réglé, ou le hub ne joint pas ntfy.sh en sortie (proxy, filtrage). Voir [Réseau et ports](reseau.md#proxy). |

## Alertes

| Symptôme | Cause et solution |
|---|---|
| Aucune alerte reçue | `vigix test-alert` montre quel canal échoue et pourquoi. |
| Pas de notification dans l'appli | ☰ → **Notifications** → active « Recevoir les alertes sur ce téléphone ». Sur certains téléphones, exclue Vigix de l'économie de batterie. |
| E-mail refusé par Microsoft 365 | Autorise « SMTP authentifié » pour la boîte d'envoi, et utilise le port 587. |
| E-mail refusé par Gmail | Utilise un mot de passe d'application (validation en deux étapes obligatoire). |
| Trop d'alertes pour un élément | Touche l'élément → désactive **Surveiller**. Pour une machine qu'on éteint le soir, c'est le bon réglage. |
| Une VM éteinte ne déclenche pas d'alerte | Elle était déjà arrêtée au démarrage de l'agent : elle sert de référence. Une VM qui s'arrête ensuite alerte. |

## Mises à jour

| Symptôme | Cause et solution |
|---|---|
| « installé sans clé de vérification » | L'agent a été compilé depuis le code source. Réinstalle-le une fois depuis le paquet d'une version publiée (`./install.sh --yes` ou `.\install.ps1 -Yes`, configuration gardée). |
| L'appli ne propose pas la nouvelle version | Ouvre ☰ → **Agents et mises à jour** : l'écran redemande la dernière version. Sinon, `vigix update` sur la machine. |
| La mise à jour démarre puis s'arrête | Lis la raison dans l'écran des mises à jour, ou dans le journal de l'agent (`mise à jour interrompue : …`). |
| Un agent ne redémarre pas après la mise à jour | Remets l'ancienne version : voir [Revenir en arrière](installation/mises-a-jour.md#revenir-en-arriere). |

## Consommation

| Symptôme | Cause et solution |
|---|---|
| Charge élevée quelques minutes après le démarrage | Normal : recherche Windows Update, lecture de l'historique des journaux, scan du réseau. |
| L'agent consomme durablement | Fiche de la machine → **Agent Vigix** → **Processeur** : la commande la plus coûteuse est nommée en premier. |
| Une entrée bizarre nommée « 1,9 » ou « 2,2 » dans les machines | Agent dans une version de transition. Mets-le à jour. |

## Disques

| Symptôme | Cause et solution |
|---|---|
| Pas de santé des disques sous Linux | smartmontools absent : `apt install smartmontools`. Dans une VM, c'est normal. |
| Seul « HPE LOGICAL VOLUME » est visible | Les disques sont derrière une carte RAID : lis-les par l'iLO. Voir [Disques et RAID](modules/disques.md#derriere-une-carte-raid). |
| L'iLO répond en SNMP mais sans disques | Installe Agentless Management Service (AMS) sur le serveur (iLO 5 et 6). |

## Hyper-V

| Symptôme | Cause et solution |
|---|---|
| Les VM n'apparaissent pas | Le rôle Hyper-V doit être installé sur cette machine (service `vmms`). L'agent doit tourner en service, avec les droits SYSTEM. |

## Journaux

| Symptôme | Cause et solution |
|---|---|
| Caractères `Ã©` dans `vigix.log` | Lecture dans le mauvais encodage par PowerShell 5 : ajoute `-Encoding UTF8`. Le fichier est correct. |
| Pas de journaux Windows | Cherche « journal Windows » dans `vigix.log` : la ligne dit pourquoi. |
| Le syslog d'un équipement n'arrive pas | `logs.syslog: ":514"` sur l'agent, UDP 514 autorisé vers lui, et l'équipement réglé sur l'adresse de cet agent. |
| Seuls les avertissements et erreurs sont gardés | Le budget du jour est atteint (la moitié de `logs.max_mb`). Augmente `max_mb` ou réduis le syslog bavard. |
| Plus aucun journal écrit | Moins de 1 Go ou de 5 % d'espace libre sur le disque : le garde-fou protège la machine. |

## SNMP

| Symptôme | Cause et solution |
|---|---|
| « SNMP ne répond pas » | Communauté ou identifiants faux, SNMP désactivé, ou adresse de l'agent non autorisée sur l'équipement. |
| Aucun appareil placé derrière les ports | L'équipement n'expose pas sa table MAC en SNMP. |

## Avant de demander de l'aide à un collègue

Rassemble :

1. la version : `vigix --version` ;
2. la vérification : `vigix check-config` ;
3. les 100 dernières lignes du journal de l'agent ;
4. une capture de l'écran de l'appli concerné.

**Masque les jetons, mots de passe et la clé `app_push.key`** avant de partager la configuration.
