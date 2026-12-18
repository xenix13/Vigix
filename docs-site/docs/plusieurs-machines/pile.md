# La pile et la relève

Les agents fonctionnent comme une **pile de switchs** : le hub est le **maître**, chaque agent validé est un **agent de secours**. Inclus dans les offres Pro et Entreprise.

## Ce que fait un agent de secours

- Le maître lui copie en continu ce qu'il faut pour le remplacer : équipements surveillés, éléments sans alerte, liens de la carte, canaux d'alerte, clés de l'appli, historique des graphiques.
- Les agents se surveillent entre eux **toutes les 10 secondes**.
- Si le maître ne répond plus pendant **30 secondes**, le secours le mieux classé **prend le relais** : il surveille les équipements du réseau, envoie les alertes, répond à l'appli et à l'accès à distance. Une notification te prévient : « srv-docker a pris le relais ».
- L'appli connaît les adresses et les certificats des secours : elle **bascule toute seule**.

## Le retour du maître

Quand le maître revient, il **reprend la main** et te le dit. Pour qu'il reste en attente à la place :

```yaml
stack:
  no_preempt: true
```

## Classement

1. La **priorité** la plus haute : hub 200, autres agents 100, réglable dans l'appli (☰ → **Agents et mises à jour**).
2. À égalité, l'agent le plus ancien dans la pile.

**Basculer maintenant** (même écran) : le maître cède sa place 10 minutes, pour vérifier que la relève fonctionne.

## Limites pendant la relève

- Ce que seul le maître voyait de l'intérieur (API Proxmox de sa machine, ses disques, ses conteneurs) n'est plus mesuré, mais sa panne est signalée.
- Les réglages (éléments sans alerte, liens de la carte) se modifient au retour du maître.
- Les agents doivent se joindre sur le réseau local (TCP 9100).

## Mise à jour de la pile

Les secours d'abord, un par un, le maître en dernier ; chacun doit revenir avec la nouvelle version avant de passer au suivant. Voir [Mettre à jour](../installation/mises-a-jour.md).

## Retirer un agent de la pile

Sur le hub : `vigix hub remove <machine>`, puis supprime le fichier `stack.json` de cet agent.
