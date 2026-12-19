# La carte du réseau

Onglet **Carte**. Elle se construit toute seule à partir des agents, du scan du réseau et de SNMP.

## Vue logique : qui fait quoi

La box, puis les agents Vigix avec leurs VM, conteneurs LXC et Docker, puis les appareils rangés par type (serveurs, postes, téléphones, imprimantes…).

- Un agent installé **dans une VM** se range tout seul sous elle, reconnu par son adresse MAC.
- Un appareil trouvé par le scan qui est en fait une VM n'apparaît pas en double.

## Vue physique : qui est branché où

Le schéma part de la box, puis descend vers les switchs, les bornes et les appareils. Les échanges en cours circulent sur les liens, sous forme de points animés.

**Placer un appareil** : touche-le → **Branché sur…** → choisis le switch ou la borne. Le lien est enregistré sur le hub (section `map.uplinks` de la configuration).

**Réorganiser au doigt** : sur le dessin, touche **Réorganiser**, puis maintiens un appareil, un switch ou un groupe et dépose-le sur l'équipement où il est branché. Pratique pour les interconnexions entre switchs. Le lien posé ainsi l'emporte sur celui lu par SNMP. **Annuler** remet le lien d'avant, **Terminé** quitte le mode.

- Sans lien, un appareil est rattaché à la box.
- Avec **SNMP** activé sur un switch, Vigix voit les appareils derrière chaque port et les place tout seul. Un lien posé à la main passe toujours avant.
- **Plusieurs appareils d'un coup** : touche un groupe (par exemple Wi-Fi) → **Tous branchés sur…**.

## Les groupes

Au-delà de **six** postes ou appareils Wi-Fi sous un même équipement, ils sont regroupés en un seul point, avec leur nombre. Le groupe prend la couleur du pire état de ses appareils et cumule leur trafic.

Touche un groupe pour ouvrir sa fiche : ses appareils (ceux en alerte d'abord), **Afficher sur la carte** pour le déplier, **Tous branchés sur…**. Les serveurs, switchs, bornes et NAS ne sont jamais regroupés.

## Carte du monde

Où partent les échanges du site, pays par pays (offres Pro et Entreprise). La localisation se fait **sur le hub**, avec la base libre DB-IP Lite (environ 125 Mo, mise à jour chaque mois). Aucune adresse n'est envoyée à un service extérieur. Voir [Flux réseau](../modules/flux.md).
