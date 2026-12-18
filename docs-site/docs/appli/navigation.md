# Se repérer dans l'appli

## Les cinq onglets

| Onglet | Contenu |
|---|---|
| **Accueil** | Ce qui est à traiter, le diagnostic (cause probable des pannes en cours), l'historique récent et un résumé de chaque hôte. Personnalisable avec l'icône en haut à droite. |
| **Hôtes** | Chaque machine avec un agent, puis les appareils du réseau. Une machine ouvre deux onglets : **Graphiques** (24 h) et **État** (chaque élément surveillé). |
| **Carte** | Vue logique, vue physique et carte du monde des échanges. Voir [La carte du réseau](carte.md). |
| **Sécurité** | Appareils vus sur le réseau, alertes de sécurité du réseau local. Voir [Sécurité du réseau](../modules/securite-reseau.md). |
| **Journaux** | Les journaux de tout le site, classés et cherchables. Voir [Journaux](../journaux/index.md). |

## Le menu ☰

**Ce site**

| Entrée | Rôle |
|---|---|
| Historique des incidents | Toutes les coupures des 90 derniers jours, avec début, fin et durée |
| Sauvegardes | Audit des sauvegardes (offre Entreprise) |
| Rapports | Rapports mensuels PDF (offre Entreprise) |
| Classement des journaux | Catégories et règles de classement |
| Agents et mises à jour | Agents du site, leur version, la pile, la mise à jour |
| Gérer ce site | Renommer, adresses de connexion, tester l'accès distant, retirer le site |

**Application** : Notifications, Mon compte, Mises à jour de l'appli, Ajouter un site.

## Changer de site

Touche le nom du site en haut de l'écran. La liste affiche le site courant en premier. Au-delà de trois sites, une barre de recherche trouve un site par son nom ou son adresse, sans tenir compte des accents. Le bouton ⋮ d'un site ouvre sa gestion.

## La fiche d'un élément

Touche n'importe quel élément (un disque, une VM, un service, un appareil) :

| Réglage | Effet |
|---|---|
| **Surveiller : alertes et diagnostic** | Désactivé, l'élément reste affiché et mesuré, mais n'envoie plus d'alerte et n'entre plus dans le diagnostic. Pratique pour une VM de test ou un poste qu'on éteint le soir. |
| **Historique de cet élément** | Ses coupures et alertes des 90 derniers jours |
| **Épingler sur l'accueil** | Affiché en tête de l'accueil avec sa valeur et sa courbe |

Selon l'élément, la fiche propose aussi **Branché sur…** (carte physique) ou les réglages **SNMP**.

## Couleurs

| | Signification |
|---|---|
| 🟢 | Tout va bien |
| 🟠 | Avertissement : à surveiller (disque à 85 %, mise à jour en attente, une partie des ports ne répond pas…) |
| 🔴 | Critique : en panne ou proche de la panne |
| ⚪ | Inconnu : la mesure n'a pas pu être faite |
