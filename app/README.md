# Appli Vigix (Flutter)

Une seule base de code pour Android, iOS, Windows, macOS et Linux.

- **Accueil** : état global avec répartition par couleur, indicateurs (machines, appareils en ligne), problèmes à traiter, cartes des machines avec CPU / RAM de la dernière heure. Rafraîchi toutes les 30 s.
- **Machines** : une fiche par machine, avec onglets **Graphiques** (CPU, mémoire, disques, températures sur 1 h, 6 h ou 24 h) et **État** (mesures par module).
- **Appareils** : recherche, filtre « hors ligne ou dégradés », latence et mini-courbe pour chaque appareil.
- **Alertes à la carte** : appuie sur n'importe quel élément (appareil, conteneur, VM, disque…) pour couper ou rétablir ses alertes. Un élément sans alerte reste affiché, en gris, mais ne sort plus dans « À traiter » ni dans le résumé. Le réglage est enregistré dans `vigix.yaml` sur le hub.
- **Accueil personnalisable** : épingle en tête les éléments à suivre (valeur + courbe), masque les sections inutiles (bouton réglages en haut à droite).
- **Agents** : valider ou refuser les machines qui demandent à rejoindre le hub, retirer un agent.
- **Plusieurs sites** (clients) : sélecteur en haut de l'écran.
- **Appairage** : sur le hub, `vigix pair` affiche un QR code ; l'appli le scanne (ou on colle le code sur PC).
- **Sécurité** : l'appli ne fait confiance qu'au certificat dont l'empreinte a été enregistrée à l'appairage ; jetons stockés dans le coffre chiffré du système (Keychain, Keystore, Credential Manager, libsecret).
- **Démo** : « Essayer avec des données de démonstration », sans agent.

Hors du réseau local, l'appli joint le hub via le VPN du site (NetBird, Tailscale, WireGuard…).

## Développement

```bash
cd app
flutter pub get
flutter test                 # tests unitaires et d'écrans
flutter run                  # sur un téléphone branché ou un émulateur
flutter build apk --release  # Android
flutter build windows        # Windows (sur un PC Windows)
```

Test de bout en bout contre un vrai agent :

```bash
VIGIX_PAIR="$(vigix pair | grep '^vigix://')" flutter test test/live_test.dart
```
