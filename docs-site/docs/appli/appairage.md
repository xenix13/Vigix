# Appairer un site

L'appli se connecte au **hub** du site. L'appairage lui transmet l'adresse du hub, un jeton d'accès, l'empreinte de son certificat et la clé du canal de notifications chiffré.

## Avec le QR code

1. Sur le hub, en root ou en administrateur :
   ```bash
   vigix pair
   ```
2. Dans l'appli : **Connecter mon Vigix** (premier site) ou ☰ → nom du site → **Ajouter**, puis **Scanner un QR code**.
3. Vise le code affiché. L'appli vérifie le certificat et ajoute le site.

Sous Windows, agrandis la fenêtre PowerShell si le QR code est coupé.

## Sans caméra : coller le code

`vigix pair` affiche aussi un texte qui commence par `vigix://pair?`. Copie-le (par e-mail, gestionnaire de mots de passe…) puis dans l'appli : **Connecter un site** → colle-le dans **Code d'appairage** → **Connecter**.

## Saisie à la main

**Saisir les informations à la main** : adresse (`192.168.1.10:9100`), jeton et empreinte du certificat. Ces trois valeurs sont affichées par :

```bash
vigix api
```

!!! warning "Le code donne accès au site"
    Le QR code et le texte `vigix://pair?…` contiennent le jeton d'accès. Ne les envoie pas par un canal public et ne les laisse pas traîner dans une capture d'écran partagée.

## Notifications

Après l'appairage : ☰ → **Notifications** → **Recevoir les alertes sur ce téléphone**. Android affiche une petite notification permanente « Vigix veille » : c'est ce qui permet de recevoir les alertes en arrière-plan.

Les alertes sont **chiffrées de bout en bout** (AES-256-GCM) avant de quitter le site : le service de notifications ne voit que des données illisibles.

## Plusieurs sites

Chaque client ou agence est un site distinct, avec son propre hub. Ajoute-les un par un ; on passe ensuite de l'un à l'autre en touchant le nom du site en haut de l'écran. Au-delà de trois sites, une barre de recherche permet de les retrouver par leur nom ou leur adresse.

## Si l'appairage échoue

| Message | Piste |
|---|---|
| « Agent injoignable (… port 9100) » | Le téléphone n'est pas sur le même réseau que le hub, ou le port 9100 est filtré. L'appli tente alors l'accès à distance. |
| « serveur de signalisation injoignable (https://ntfy.sh) » | Le réseau **du téléphone** bloque ntfy.sh (Wi-Fi d'entreprise filtré, VPN). Essaie en 4G ou 5G. |
| « connection refused » | Le service du hub ne tourne pas : `systemctl restart vigix` ou `vigix service restart`. |
| Empreinte refusée | Le certificat du hub a changé (réinstallation complète). Retire le site de l'appli et appaire à nouveau. |

Plus de cas : [Dépannage](../depannage.md#appairage-et-connexion).
