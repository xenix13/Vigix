# Mettre à jour

## Depuis l'appli (recommandé)

Menu ☰ → **Agents et mises à jour** → **Mettre à jour la pile**.

Le hub met à jour les agents **un par un**, en commençant par les agents de secours et en finissant par lui-même :

1. l'agent télécharge la nouvelle version ;
2. il vérifie sa **signature** et son empreinte ;
3. il remplace son binaire, en gardant l'ancien à côté (`vigix.previous`) ;
4. il redémarre et doit revenir **avec la nouvelle version** dans les 4 minutes.

Si une étape échoue, **tout s'arrête** : les agents suivants ne sont pas touchés, et l'appli affiche l'erreur.

Ouvrir l'écran demande tout de suite la dernière version publiée. Sinon, chaque agent la redemande toutes les 30 minutes.

## En ligne de commande

Sur la machine, en root ou en administrateur :

```bash
vigix update --check     # affiche la version installée et la dernière publiée
vigix update             # installe la dernière version et redémarre le service
```

`vigix update` interroge GitHub directement, sans attendre les 30 minutes.

## Revenir en arrière

L'ancienne version est gardée à côté du binaire. Pour la remettre :

=== "Linux"

    ```bash
    systemctl stop vigix
    mv /usr/local/bin/vigix.previous /usr/local/bin/vigix
    systemctl start vigix
    ```

=== "Windows"

    ```powershell
    vigix service stop
    Move-Item -Force "C:\Program Files\Vigix\vigix.previous.exe" "C:\Program Files\Vigix\vigix.exe"
    vigix service start
    ```

## Réinstaller par-dessus

Le paquet d'une version publiée s'installe par-dessus l'ancienne, **configuration gardée** : `./install.sh --yes` sous Linux, `.\install.ps1 -Yes` sous Windows. C'est aussi la solution quand un agent refuse de se mettre à jour.

## Messages d'erreur

| Message | Cause et solution |
|---|---|
| « installé sans clé de vérification » | L'agent a été compilé depuis le code source. Réinstalle-le une fois depuis le paquet d'une version publiée. |
| « n'est pas signée » | La version publiée n'a pas de liste d'empreintes signée : elle est refusée par sécurité. Attends la version suivante. |
| « téléchargement … » ou « liste des versions … » | L'agent n'arrive pas à joindre `github.com` ou `api.github.com` (proxy, filtrage). Voir [Réseau et ports](../reseau.md). |
| « La mise à jour se lance quand le hub est maître » | Un agent de secours a pris le relais. Attends le retour du hub, ou mets à jour en ligne de commande. |

## L'appli

Menu ☰ → **Mises à jour de l'appli** → **Installer**. Android demande une confirmation. L'appli vérifie elle aussi la signature et l'empreinte du fichier.
