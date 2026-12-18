# Le hub

## Comment un agent rejoint le hub

1. À l'installation, `vigix setup` cherche un hub sur le réseau. S'il n'en trouve pas, l'agent devient le hub ; sinon, il le rejoindra.
2. Chaque agent **s'annonce toutes les 30 secondes** sur le réseau local (UDP 9101).
3. Un nouvel agent envoie une **demande d'adhésion** au hub, qui la signale : journal, et alerte « Nouvel agent à valider ».
4. **Rien n'est accepté sans toi.** Sur le hub :

```bash
vigix hub list                 # agents validés et demandes en attente
vigix hub accept srv-docker    # valider (nom de machine ou identifiant)
vigix hub remove srv-docker    # refuser ou retirer
```

Le hub interroge ensuite chaque agent validé par son API, en vérifiant l'empreinte de son certificat. Un agent qui ne répond plus déclenche l'alerte 🔴 « Agent injoignable ».

## Pas de doublon, pas de trou

- Un agent interrogé par son hub **n'envoie pas** ses propres alertes : le hub s'en charge.
- Si le hub ne l'interroge plus pendant **3 cycles**, l'agent reprend ses alertes lui-même.

## Hub dans un autre réseau (VLAN)

Les annonces UDP ne traversent pas les routeurs. Pour un agent dans un autre VLAN, donne-lui l'adresse du hub :

```yaml
federation:
  hub: "192.168.20.5:9100"
```

L'agent doit pouvoir joindre le hub en TCP 9100, et inversement.

| Clé | Effet |
|---|---|
| `federation.hub` | Adresse du hub, quand les annonces ne passent pas |
| `federation.silent: true` | Aucune annonce sur le réseau : le hub n'est joint que par son adresse |
| `federation.disabled: true` | Agent autonome : ni annonce ni adhésion |

## Changer de hub

Un agent retient le premier hub qui accepte sa demande (`joined-hub.json`) et ignore ensuite tout autre « hub » apparu sur le réseau : un faux hub ne peut pas le capter. Pour le rattacher à un autre hub, supprime ce fichier et redémarre l'agent.

La demande d'adhésion transmet au hub le jeton d'API de l'agent, en lecture seule.
