# Windows

## Services

Chaque service à **démarrage automatique** qui est arrêté passe en 🔴 : DNS, AD DS, DHCP, Bureau à distance, SQL Server, IIS… L'élément « services Windows » résume : « 71 / 71 services automatiques en marche ».

Certains services démarrent automatiquement puis s'arrêtent normalement (mises à jour de logiciels, tâches ponctuelles). Une liste intégrée les ignore déjà. Pour en ajouter :

```yaml
windows:
  ignore_services: ["MonAppliMaj", "VeeamDeploySvc"]
```

Le **nom court** d'un service se trouve dans `services.msc` → Propriétés → « Nom du service ». La comparaison se fait sur le début du nom.

## Le reste sous Windows

| Sujet | Page |
|---|---|
| CPU, RAM, disques | [Ressources](ressources.md) |
| Santé des disques | [Disques et RAID](disques.md) |
| Windows Update | [Mises à jour des systèmes](mises-a-jour.md) |
| Hyper-V | [Virtualisation](virtualisation.md#hyper-v) |
| Journaux System, Application, Security | [Journaux](../journaux/index.md) |
