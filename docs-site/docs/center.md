# Vigix Center

Vigix Center est une console installée chez le prestataire ou le client : elle suit **tous les sites d'un compte Vigix** depuis un navigateur. Elle sera proposée en option de l'offre Entreprise.

!!! note "Première étape"
    Cette version affiche les sites du compte et leurs pannes. L'interface complète (les écrans de l'appli dans le navigateur), les comptes des techniciens et les actions sur plusieurs sites arrivent dans les étapes suivantes. Pour l'instant, l'interface n'écoute que sur la machine de Center (`127.0.0.1`), et un site doit être joignable directement ou par VPN.

## Installer

Center est le même binaire que l'agent. Sur une machine Linux toujours allumée, en root :

```bash
vigix center service install      # crée le service et son compte dédié, sans droits
vigix center login                # e-mail et mot de passe du compte Vigix
systemctl enable --now vigix-center
```

Puis, sur cette machine : `http://127.0.0.1:9200`.

`vigix center sites` affiche la même liste dans le terminal.

## Les sites

Center lit les sites **du compte Vigix**, ceux que l'appli synchronise. Un hub appairé depuis l'appli apparaît dans Center à la synchronisation suivante (5 minutes au plus). Un site retiré du compte n'est plus suivi.

À la première rencontre d'un site, Center demande au hub un **jeton qui lui est propre**, avec le jeton de l'appli gardé en mémoire le temps de cet appel. Seul ce jeton limité est ensuite gardé, chiffré, dans `/var/lib/vigix-center`.

## Ce que Center peut faire sur un site

Les droits sont fixés **sur le hub**, pas par Center :

| Permis | Refusé |
|---|---|
| Lire l'état, les journaux, la carte, les sauvegardes, les rapports | Changer les canaux d'alerte ou le transfert des journaux |
| Couper ou rétablir les alertes d'un élément | Ajouter des cibles, régler le SNMP, scanner le réseau |
| Liens de la carte, langue, règles de classement | Appairer, valider ou retirer un agent |
| Demander une mise à jour (le hub vérifie lui-même la signature) | Lire les jetons, les clés, la licence ou l'état complet de la pile |

Chaque requête de Center est limitée en débit, et chaque modification est écrite dans le journal du hub.

## Le client garde la main

Dans la configuration du hub :

```yaml
center:
  read_only: true    # Center peut seulement lire
  # disabled: true   # aucun Center admis
```

Pour retirer l'accès à tous les Center, sur le hub :

```bash
vigix hub revoke-center
```

Center affiche alors « accès retiré par le site » et **ne se réenrôle pas tout seul**, même s'il connaît encore le jeton de l'appli.

## Commandes

| Commande | Effet |
|---|---|
| `vigix center login` | Relie Center au compte Vigix |
| `vigix center logout` | Délie Center du compte |
| `vigix center sites` | Les sites suivis et leur état |
| `vigix center run` | Lance Center à la main (`--listen 127.0.0.1:9200`) |
| `vigix center service install` | Service systemd `vigix-center`, sous le compte `vigix-center` |
| `vigix center ... --lang en` | Langue de Center |
