# Plusieurs machines

Sur un site, **un agent par machine**. L'un d'eux est le **hub** : il rassemble tout, envoie les alertes et répond à l'appli. Les autres s'y rattachent, et peuvent le remplacer s'il tombe.

- [Le hub](hub.md) : comment les agents le trouvent, comment les valider, et le cas des VLAN.
- [La pile et la relève](pile.md) : les agents de secours prennent le relais si le hub tombe.

## Combien d'agents ?

Le nombre d'agents d'un site dépend de l'offre : 3 en gratuit, 5 inclus en Pro, 10 inclus en Entreprise, avec des agents supplémentaires possibles. Les équipements surveillés **sans agent** (switchs, bornes, imprimantes…) ne comptent pas. Voir [Offres et licences](../offres.md).
