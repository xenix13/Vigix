# Désinstaller

=== "Linux"

    Depuis le dossier du paquet :

    ```bash
    ./install.sh --uninstall
    ```

    Le service et le binaire sont retirés. La configuration et les données restent dans `/etc/vigix` : supprime ce dossier pour tout effacer.

=== "Windows"

    Dans PowerShell en administrateur, depuis le dossier du paquet :

    ```powershell
    .\install.ps1 -Uninstall
    ```

    Le service, le binaire et les règles du pare-feu sont retirés. Supprime `C:\ProgramData\Vigix` pour effacer la configuration et les données.

## Retirer un agent d'un site

Avant de désinstaller un agent qui n'est pas le hub, retire-le du site, sur le hub :

```bash
vigix hub remove <machine>
```

Sinon, le hub signalera « Agent injoignable ».

## Ce que tu gardes

Vigix n'enferme rien :

- tes journaux ont pu être copiés en continu vers ton propre serveur syslog ou Graylog ([Transférer](../journaux/transfert.md)) ;
- la configuration est un fichier texte, réutilisable tel quel ;
- aucun compte ni aucune donnée ne reste chez Vigix.
