# Sécurité du réseau

Le hub surveille le réseau local à la recherche de signes d'intrusion ou d'attaque. Inclus dans les offres **Pro** et **Entreprise**. Les constats sont visibles dans l'onglet **Sécurité** de l'appli.

| Constat | Ce qui se passe |
|---|---|
| **Nouvel appareil** | Un appareil jamais vu apparaît. Simple information par défaut : sur un réseau d'entreprise, il en arrive tous les jours. |
| **Usurpation de la passerelle (ARP)** | Une autre machine se fait passer pour la box ou le routeur : signe classique d'une interception du trafic. |
| **Conflit d'adresse IP** | Deux appareils utilisent la même adresse. |
| **Serveur DHCP pirate** | Un second serveur distribue des adresses : il peut détourner les postes vers une fausse passerelle. Le hub l'interroge comme le ferait un poste, sans demander d'adresse réelle. |
| **DNS détourné** | Les réponses DNS ne sont plus cohérentes. |

## Apprentissage

Pendant les **24 premières heures**, le hub apprend le réseau sans alerter : appareils habituels, passerelle, serveur DHCP. Ensuite, seuls les écarts sont signalés.

Les agents de secours reçoivent cet apprentissage : s'ils prennent le relais, ils connaissent déjà le réseau et n'envoient pas de rafale d'alertes. Un seul agent surveille le réseau à la fois.

## Reconnaître les appareils

Dans l'onglet **Sécurité**, chaque appareil vu peut être reconnu : son type et son nom servent ensuite partout dans l'appli.

## Réglages

```yaml
protect:
  new_device_alert: true    # un nouvel appareil déclenche une alerte
  # disabled: true          # désactiver le module
```

Chaque constat se coupe aussi depuis sa fiche, comme n'importe quelle alerte.
