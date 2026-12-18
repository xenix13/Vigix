# Configuration

Toute la configuration d'un agent tient dans **un seul fichier YAML** :

| Système | Fichier |
|---|---|
| Linux | `/etc/vigix/vigix.yaml` |
| Windows | `C:\ProgramData\Vigix\vigix.yaml` |

L'installation le crée (`vigix setup`). Beaucoup de réglages se font aussi **depuis l'appli**, qui les écrit dans ce fichier, sur le hub : éléments sans alerte, liens de la carte, SNMP, classement et transfert des journaux.

## Modifier en trois étapes

=== "Linux"

    ```bash
    nano /etc/vigix/vigix.yaml       # 1. modifier
    vigix check-config               # 2. vérifier
    systemctl restart vigix          # 3. appliquer
    ```

=== "Windows"

    ```powershell
    notepad C:\ProgramData\Vigix\vigix.yaml    # 1. modifier
    vigix check-config                         # 2. vérifier
    vigix service restart                      # 3. appliquer
    ```

`vigix check-config` affiche ✔ et un résumé de ce qui est activé, ou ✘ avec la ligne en cause.

Pour tout refaire depuis zéro : `vigix setup`. L'ancien fichier est gardé en `vigix.yaml.bak`.

## Les quatre règles du YAML

1. **Des espaces, jamais de tabulations**, deux par niveau.
2. Une **liste** commence par un tiret : `- name: ...` ; les lignes suivantes de l'élément sont alignées sous `name`.
3. `#` commence un **commentaire**.
4. **Guillemets** autour d'une valeur qui contient `:`, `#`, `@`, `!`, ou qui commence par un caractère spécial : `token_id: "vigix@pve!monitoring"`.

Les durées s'écrivent `30s`, `5m`, `1h`, `26h`.

## Protéger le fichier

Il contient des jetons et des mots de passe. L'installation le protège déjà : lecture par root seul sous Linux (`chmod 600`), par SYSTEM et les administrateurs sous Windows. `check-config` prévient si les droits sont trop larges.

## Exemple minimal

```yaml
site: "Cabinet Durand"

targets:
  - name: "Box internet"
    address: 192.168.1.1
  - name: "NAS"
    address: 192.168.1.40
    ports: [445]

email:
  host: smtp.office365.com
  port: 587
  username: alertes@cabinet-durand.fr
  password: "mot-de-passe-d-application"
  to: [it@cabinet-durand.fr]
```

Tout le reste a une valeur par défaut. La liste complète : [Référence](reference.md).
