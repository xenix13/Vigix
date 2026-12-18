# SNMP

Pour les switchs, routeurs, bornes, pare-feu, NAS et iLO. Vigix interroge l'équipement en **lecture seule**, en SNMP **v2c** ou **v3**.

## Ce qui remonte

- **Chaque port** : état, débit entrant et sortant, erreurs.
- **Redémarrages** de l'équipement.
- **Appareils vus derrière chaque port** (table des adresses MAC). Vigix en déduit qui est branché où et place les appareils sur la [carte physique](../appli/carte.md) tout seul.
- **Serveurs HPE** : disques physiques, volumes RAID et batterie du cache, par l'iLO. Voir [Disques et RAID](disques.md#serveurs-hpe-par-lilo).

## Activer

**Depuis l'appli** : touche l'équipement → **SNMP** → communauté (v2c) ou identifiants (v3) → enregistrer. Le hub l'écrit dans sa configuration.

**Dans la configuration** :

```yaml
targets:
  - name: "Switch bureau"
    address: 192.168.1.3
    snmp:
      community: "lecture-seule"

  - name: "Cœur de réseau"
    address: 192.168.1.2
    snmp:
      version: "3"
      user: "vigix"
      auth_proto: SHA256      # SHA (défaut), SHA256 ou MD5
      auth_pass: "…"
      priv_proto: AES         # AES (défaut) ou DES
      priv_pass: "…"
```

Sur l'équipement, crée une communauté ou un utilisateur **en lecture seule**, et autorise l'adresse de l'agent qui l'interroge (en général le hub). Port : UDP 161, depuis l'agent vers l'équipement.

## Placement automatique sur la carte

Un appareil vu derrière un port d'accès (trois adresses MAC au plus sur ce port) est rattaché à cet équipement. Un port qui voit beaucoup d'adresses est un lien vers un autre switch : il n'est pas utilisé pour le placement. Un lien posé à la main dans l'appli passe toujours avant.

## Si rien ne remonte

| Symptôme | Piste |
|---|---|
| Élément en ⚪ « SNMP ne répond pas : … » | Communauté ou identifiants faux, SNMP désactivé, ou adresse de l'agent non autorisée sur l'équipement |
| Ports visibles, mais aucun appareil placé | L'équipement n'expose pas sa table MAC (BRIDGE-MIB ou Q-BRIDGE-MIB) en SNMP |
| iLO sans disques | AMS absent du serveur (iLO 5 et 6) |
