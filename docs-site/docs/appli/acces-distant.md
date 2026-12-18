# Accès à distance

**Rien à installer, aucun port à ouvrir, pas de VPN.** Hors du réseau du site, l'appli joint le hub en pair-à-pair chiffré, automatiquement.

## Comment ça marche

1. L'appli essaie d'abord l'adresse locale du hub (port 9100). Hors du site, elle ne répond pas.
2. L'appli envoie alors une **demande de connexion chiffrée** sur le canal de messages du site (ntfy.sh). Le hub, qui écoute ce canal en permanence, répond.
3. L'appli et le hub établissent une liaison **directe** WebRTC, comme un appel vidéo. Des serveurs STUN publics les aident à traverser les box et pare-feu.
4. Tout le trafic passe ensuite par cette liaison, chiffrée de bout en bout. Le jeton d'accès reste exigé.

ntfy.sh ne sert qu'à la mise en relation et ne voit que des messages chiffrés. Il ne transporte pas tes données.

Pour que ça marche, le hub doit afficher dans son journal : **« accès distant pair-à-pair prêt »**.

## Flux nécessaires

Uniquement **sortants**, côté hub comme côté téléphone :

| Destination | Port | Rôle |
|---|---|---|
| ntfy.sh | TCP 443 | Mise en relation |
| Serveurs STUN (Google, Cloudflare) | UDP 19302 et 3478 | Traversée du NAT |

## Tester

☰ → nom du site → **Tester l'accès distant** : l'appli se connecte comme si tu étais hors du site.

## Quand ça ne passe pas

- **Le réseau du téléphone bloque ntfy.sh** : certains Wi-Fi d'entreprise ou VPN le filtrent. Passe en 4G ou 5G pour vérifier, puis demande une exception pour `ntfy.sh` (TCP 443).
- **NAT très strict des deux côtés** (certaines box 4G/5G, CGNAT symétrique) : la liaison directe peut échouer. Ajoute une adresse VPN du hub (NetBird, Tailscale, WireGuard…) dans ☰ → nom du site → **Adresses de connexion**. `vigix pair` ajoute automatiquement au QR code l'adresse VPN du hub s'il en a une.
- **Antivirus tiers sur le hub** : il peut bloquer les connexions sortantes de `vigix.exe`. Autorise-les.

## Adresse publique et changement d'opérateur

La liste des sites affiche l'**adresse publique** du site (celle vue d'Internet), que le hub retrouve toutes les 10 minutes. L'adresse locale reste visible dans ☰ → nom du site.

L'accès distant ne dépend pas de cette adresse : après un changement d'opérateur ou de box, l'appli continue de joindre le hub sans rien régler.

Si tu as redirigé le port du hub (9100) sur la box, ☰ → nom du site → **Adresses de connexion** → **S'en servir comme adresse de secours** ajoute l'adresse publique aux adresses de secours. Elle est mise à jour toute seule quand elle change. Le certificat du hub est vérifié comme sur les autres adresses.

## Couper l'accès distant

Dans la configuration du hub :

```yaml
api:
  no_remote: true
```

L'appli ne fonctionnera alors que sur le réseau du site, ou par une adresse VPN.

## Utiliser son propre serveur ntfy

La section `app_push` de la configuration (créée par `vigix pair`) contient `server`, `topic` et `key`. Remplace `server` par l'adresse de ton propre serveur ntfy pour ne dépendre d'aucun service tiers, puis appaire de nouveau l'appli.
