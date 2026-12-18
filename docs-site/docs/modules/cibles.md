# Équipements et cibles

Les équipements sans agent (box, switchs, bornes, imprimantes, iLO, caméras, NAS…) sont surveillés **depuis un agent**, en général le hub. Ils sont ajoutés par le scan du réseau, depuis l'appli, ou dans la section `targets` de la configuration.

## Trois façons de vérifier

```yaml
targets:
  # Par ping (sans ports ni pages)
  - name: "Box internet"
    address: 192.168.1.1

  # Des ports TCP : tous doivent répondre
  - name: "Serveur de fichiers"
    address: 192.168.1.20
    ports: [445, 3389]

  # Des pages web
  - name: "Interface de l'onduleur"
    address: 192.168.1.30
    urls: ["https://192.168.1.30"]
    timeout: 5s
```

| État | Quand |
|---|---|
| 🟢 | Tous les ports et pages répondent |
| 🟠 | Une partie seulement répond |
| 🔴 | Plus rien ne répond |

Une page qui demande un mot de passe (401, 403) compte comme **en service** ; une erreur 5xx ou une absence de réponse, comme **en panne**.

## Alerte ou pas

Sans la ligne `alert`, Vigix décide selon le type d'appareil :

- **alerte** pour les hôtes et équipements réseau : box, switch, borne, NAS, serveurs, Proxmox, iLO… ;
- **pas d'alerte** pour le reste : téléphones, postes, imprimantes, objets connectés. Ils restent affichés et mesurés.

Change-le appareil par appareil depuis l'appli (fiche → **Surveiller**) ou avec `alert: true` ou `alert: false`.

## Le scan du réseau

`vigix setup` scanne le réseau à l'installation. Pour relancer un scan :

```bash
vigix discover                          # réseaux de la machine
vigix discover --subnet 192.168.1.0/24  # un réseau précis
vigix discover --output cibles.yaml     # écrire le résultat dans un fichier
```

Pour chaque adresse, Vigix teste des ports courants, lit la table ARP, cherche le nom DNS, lit la page d'accueil web et devine le type d'appareil : contrôleur de domaine, serveur RDS, poste Windows, borne Wi-Fi, routeur, switch, NAS, imprimante, caméra, onduleur, Proxmox, téléphone… Aucun droit root n'est nécessaire. Un réseau plus grand qu'un /22 est ramené au /24 de la machine.

La base des fabricants (préfixes MAC) se télécharge une fois avec `vigix discover --update-oui`.

!!! warning
    Ne scanne que des réseaux qui t'appartiennent ou que tu es autorisé à analyser.

## Un équipement dans un autre réseau

L'agent qui le surveille doit pouvoir le joindre. Pour un VLAN isolé, installe un agent dans ce VLAN : il rejoindra le hub par son adresse (`federation.hub`, voir [Le hub](../plusieurs-machines/hub.md)).
