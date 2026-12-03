# Signature de l'appli Android

Android n'installe une mise à jour que si elle est signée par **la même clé** que
l'appli déjà installée. Les versions jusqu'à la 0.16 étaient signées avec une clé de
débogage générée à chaque release : chaque version avait une clé différente, d'où
l'obligation de désinstaller pour mettre à jour.

Désormais, la release signe avec **ta** clé, toujours la même. Tu la crées une seule
fois, sur ton PC ; elle ne passe que par toi et par les secrets GitHub.

## 1. Créer la clé (une seule fois)

Il faut Java (le `keytool` d'un JDK, par exemple Temurin 17).

```bash
keytool -genkeypair -v -keystore vigix-release.jks -alias vigix \
  -keyalg RSA -keysize 4096 -validity 36500 \
  -dname "CN=Vigix, O=Vigix, C=FR"
```

`keytool` demande un mot de passe : choisis-en un long et note-le. (Avec un keystore
PKCS12, le format par défaut, le mot de passe de la clé est le même.)

## 2. La sauvegarder — c'est important

**Si tu perds ce fichier ou son mot de passe, plus aucune mise à jour ne pourra
s'installer** sur les téléphones existants : il faudrait tout désinstaller. Garde
`vigix-release.jks` et son mot de passe dans ton gestionnaire de mots de passe (ou
deux endroits sûrs). Ne le mets jamais dans le dépôt.

## 3. Le donner à GitHub

Dans le dépôt **xenix13/Vigix** → Settings → Secrets and variables → Actions :

| Type | Nom | Valeur |
|---|---|---|
| Secret | `VIGIX_ANDROID_KEYSTORE_BASE64` | le fichier en base64 (ci-dessous) |
| Secret | `VIGIX_ANDROID_STORE_PASSWORD` | le mot de passe |
| Secret | `VIGIX_ANDROID_KEY_PASSWORD` | le même mot de passe (facultatif) |
| Variable | `VIGIX_ANDROID_KEY_ALIAS` | `vigix` (facultatif, c'est la valeur par défaut) |

Pour obtenir le base64 :

- Linux / macOS : `base64 -w0 vigix-release.jks` (macOS : `base64 -i vigix-release.jks`)
- Windows (PowerShell) : `[Convert]::ToBase64String([IO.File]::ReadAllBytes("vigix-release.jks")) | Set-Clipboard`

Sans ces secrets, la release s'arrête avec un message d'erreur plutôt que de publier
un APK impossible à mettre à jour. Elle vérifie aussi que l'APK publié n'est pas signé
avec une clé de débogage.

## 4. Le passage à la clé fixe

La version installée aujourd'hui porte encore une clé de débogage : **une dernière
désinstallation** est nécessaire pour passer à la première version signée avec ta clé.
Ensuite, les mises à jour (depuis l'appli ou en ouvrant l'APK) s'installent par-dessus.

Les sites et réglages sont dans le compte Vigix (synchronisation) : après la
réinstallation, connecte-toi pour les retrouver. Sans compte, il faudra réappairer les
sites (QR code).

## Play Protect

L'avertissement de Play Protect (« appli inconnue ») est normal pour un APK installé
hors Play Store ; il disparaîtra avec la publication sur le Play Store. Il ne bloque pas
les mises à jour : ce qui les bloquait, c'était le changement de clé.
