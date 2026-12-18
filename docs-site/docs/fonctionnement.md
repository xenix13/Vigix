# Fonctionnement

## Les pièces

| Pièce | Rôle |
|---|---|
| **Agent** | Un binaire par machine. Il mesure ce qui tourne dessus (ressources, disques, VM, services…), surveille les équipements du réseau qu'on lui confie et garde ses journaux. |
| **Hub** | Un des agents du site. Il rassemble les mesures des autres, construit la vue d'ensemble, envoie seul les alertes et répond à l'appli. |
| **Agents de secours** | Les autres agents du site. Ils copient l'état du hub et prennent le relais s'il tombe (offres payantes). |
| **Appli** | Android. Elle affiche le site, règle la surveillance et reçoit les notifications. |

Il n'y a **pas de serveur central Vigix** entre tes machines et l'appli : l'appli parle directement au hub.

## Comment l'appli joint le hub

- **Au bureau** : en HTTPS direct sur le port 9100 du hub. L'appli vérifie l'empreinte du certificat du hub, enregistrée à l'appairage.
- **À distance** : en pair-à-pair chiffré (WebRTC). L'appli et le hub se mettent en relation par un canal de messages chiffrés sur ntfy.sh, puis se relient directement. Aucun port n'est à ouvrir. Détails : [accès à distance](appli/acces-distant.md).

## Le cycle de surveillance

1. Toutes les **30 secondes** (réglable, minimum 5 s), chaque agent lance ses modules.
2. Le hub récupère les résultats des agents et les ajoute aux siens.
3. Un élément en panne n'est signalé qu'après **3 échecs consécutifs** (réglable), soit 1 min 30 par défaut. Le retour à la normale est annoncé dès la première vérification réussie.
4. Quand une panne en entraîne d'autres (un switch qui tombe rend injoignables les appareils branchés dessus), chaque alerte indique la **cause probable**, et le diagnostic place la cause en tête avec le nombre d'appareils touchés.

## Ce que chaque module surveille

Chaque module ne démarre que s'il détecte ce qu'il surveille : un serveur sans Docker ne fait tourner aucun code Docker. Liste complète : [Ce que Vigix surveille](modules/index.md).

## Où sont les données

Tout est sur tes agents : la configuration, l'historique des graphiques (24 h), l'historique des incidents (90 jours), les journaux (7 jours). Rien n'est envoyé à Vigix. Les seuls services extérieurs utilisés sont listés dans [Réseau et ports](reseau.md).
