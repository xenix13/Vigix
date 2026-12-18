# Flux réseau

Les flux font vivre la carte : qui échange avec qui, et avec quels pays. Inclus dans les offres **Pro** et **Entreprise**.

## Deux sources

### Chaque agent Linux

L'agent lit la **table de connexions** de Linux (conntrack) et voit les échanges de sa propre machine.

Sur une machine sans pare-feu actif, cette table reste vide. L'agent ajoute alors une table nftables `vigix_flows` qui **compte** les nouvelles connexions, sans rien bloquer. Elle est retirée à l'arrêt de l'agent, et dès que la table de connexions approche de sa taille maximale. Pour ne pas l'ajouter :

```yaml
flows:
  no_conntrack_rule: true
```

### La passerelle (tout le réseau)

Pour voir tous les échanges du site, fais envoyer **NetFlow v5, v9 ou IPFIX** par la passerelle (pfSense, OPNsense, MikroTik, UniFi…) vers un agent, port **UDP 2055** :

```yaml
flows:
  netflow: ":2055"
```

## Carte du monde

Le hub télécharge chaque mois la base libre **DB-IP Lite** (environ 125 Mo) et localise lui-même les adresses. Aucune adresse n'est envoyée à un service extérieur.

| Clé | Rôle |
|---|---|
| `no_geoip: true` | Ne pas télécharger la base : pas de carte du monde |
| `location: "43.30,5.37"` | Position du site, si elle est mal devinée |
| `location_name: "Marseille"` | Nom affiché pour cette position |
