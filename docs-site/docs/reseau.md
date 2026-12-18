# Réseau et ports

**Depuis Internet : aucun port entrant.** Rien à ouvrir ni à rediriger sur le pare-feu, même pour l'accès à distance.

## Réseau local

| Sens | Port | Usage | Quand |
|---|---|---|---|
| Vers chaque agent | **TCP 9100** | API HTTPS : l'appli au bureau, le hub qui interroge les agents | Toujours |
| Entre agents | **UDP 9101** | Annonces : les agents d'un site se trouvent seuls | Toujours, sauf `federation.silent` |
| Vers un agent | UDP 514 | Réception du syslog des équipements | Si `logs.syslog` est réglé |
| Vers un agent | UDP 2055 | NetFlow v5/v9 ou IPFIX de la passerelle | Si `flows.netflow` est réglé |
| Depuis un agent | UDP 161 | SNMP vers les switchs, bornes, iLO | Pour les équipements en SNMP |
| Depuis un agent | ICMP, TCP, HTTP(S) | Vérification des cibles | Pour les cibles |

Sous Windows, `install.ps1` ouvre lui-même TCP 9100 et UDP 9101 dans le pare-feu Windows, pour les réseaux **privés et de domaine** uniquement. Sous Proxmox avec le pare-feu activé, autorise-les dans Datacenter → Firewall.

## Vers Internet (sortant uniquement)

| Destination | Port | Usage | Si bloqué |
|---|---|---|---|
| `ntfy.sh` | TCP 443 | Mise en relation pour l'accès à distance, notifications chiffrées de l'appli | Pas d'accès à distance ni de notifications dans l'appli. Remplaçable par ton propre serveur ntfy. |
| Serveurs STUN (Google, Cloudflare) | UDP 19302, 3478 | Traversée du NAT pour l'accès à distance | L'accès à distance peut échouer |
| `api.github.com`, `github.com` | TCP 443 | Vérifier et télécharger les mises à jour | Pas de mise à jour depuis l'appli |
| Serveur de comptes Vigix | TCP 443 | Renouveler la licence | 14 jours de grâce après l'échéance, puis offre gratuite. La supervision continue. |
| Base DB-IP Lite | TCP 443 | Carte du monde, une fois par mois, depuis le hub | Pas de carte du monde |
| Ton serveur SMTP | TCP 587 ou 465 | Alertes par e-mail | Pas d'e-mail |
| `api.telegram.org`, webhooks | TCP 443 | Alertes Telegram et webhooks | Pas de ce canal |

## Côté téléphone

L'appli a besoin des mêmes accès sortants que le hub pour l'accès à distance : **ntfy.sh** (TCP 443) et les serveurs **STUN** (UDP). Un Wi-Fi d'entreprise filtré ou un VPN peut les bloquer : vérifie en 4G ou 5G.

## Proxy

L'agent utilise les variables d'environnement standard `HTTPS_PROXY` et `NO_PROXY` pour ses accès HTTPS sortants (mises à jour, notifications, licence, carte du monde). La liaison pair-à-pair de l'accès à distance, elle, ne passe pas par un proxy HTTP.

Les variables doivent être vues **par le service** :

=== "Linux"

    ```bash
    systemctl edit vigix
    # ajouter :
    # [Service]
    # Environment=HTTPS_PROXY=http://proxy.exemple.lan:3128
    # Environment=NO_PROXY=localhost,127.0.0.1,.exemple.lan
    systemctl restart vigix
    ```

=== "Windows"

    Définis `HTTPS_PROXY` comme variable d'environnement **système**, puis redémarre la machine : le gestionnaire de services de Windows ne relit les variables système qu'au démarrage.
