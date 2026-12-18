# Vigix : notes pour Claude Code

Outil de supervision **payant et fermé** (dépôt privé). Seuls les binaires compilés sont publics, dans `xenix13/vigix-releases`. La version 1.0.0 est réservée à la sortie officielle : on reste en 0.x.

## Structure

| Dossier | Contenu |
|---|---|
| `cmd/vigix` | Le binaire unique : agent, hub, commandes (`setup`, `pair`, `hub`, `update`, `center`…) |
| `internal/` | Modules de surveillance (`checks/`), API (`api/`), fédération et pile, journaux, alertes, licence, `center/` (Vigix Center), `i18n/` |
| `app/` | Appli Flutter : Android et Windows (`vigix-app.exe`) |
| `server/` | Serveur de comptes : Cloudflare Worker + D1 (TypeScript) |
| `docs-site/` | Documentation en ligne MkDocs Material, français (`page.md`) et anglais (`page.en.md`) |
| `.github/workflows/release.yml` | Release lancée à la main par l'utilisateur (jamais par Claude) |

## Règles

- **Secrets** : clés de signature, jetons, keystore Android, clés Stripe et Cloudflare sont créés et gardés par l'utilisateur. Ne jamais en demander, en écrire ni en committer. Les fichiers qui contiennent des jetons sont en `0600`.
- **Releases** : l'utilisateur lance le workflow de release ; Claude ne pousse rien dans `vigix-releases`.
- **Langues** : textes source en français, tutoiement dans l'appli. Tout texte affiché passe par la traduction :
  - Go : `i18n.T("…")`, `i18n.Sprintf`, `i18n.Err`, traductions dans `internal/i18n/en.go` ;
  - Flutter : `tr('…', [args])` avec `{0}`, traductions dans `app/lib/i18n_en.dart` ;
  - un test échoue si un texte n'a pas sa traduction (`internal/i18n/i18n_test.go`, `app/test/i18n_test.dart`).
- **Identifiants en français** : noms des éléments (« disque / », « hôte pve »), modules (« mises à jour », « cible »), catégories de journaux, rôles des appareils restent en français dans les données (alertes coupées, épingles, historique). Ils sont traduits seulement à l'affichage (`i18n.Target`, `trTarget`, `tr(role)`).
- **Ne rien affirmer sans l'avoir vérifié dans le code** : la documentation et les présentations ne décrivent que ce qui existe.

## Vérifications avant un commit

```bash
gofmt -l cmd internal          # rien ne doit sortir
go vet ./... && GOOS=windows go vet ./...
go test ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
cd app && dart format -l 120 lib test && flutter analyze && flutter test
cd docs-site && mkdocs build --strict
```

## Vigix Center

Conception : document « Vigix Center : conception » (claude.ai). Option payante de l'offre Entreprise, paliers 29 / 79 / 149 €/mois selon le nombre de sites, techniciens illimités.

Sécurité, dans les deux sens :

- Center lit les sites dans le coffre du compte Vigix, demande à chaque hub un jeton propre à Center (`POST /api/center/enroll`), ne garde que ce jeton, chiffré ;
- côté hub (`internal/api/center.go`), ce jeton n'a que les routes de la liste blanche ; interdits : canaux d'alerte, transfert des journaux, cibles, SNMP, agents, licence, état complet de la pile ; débit limité ; `center.read_only` ; `vigix hub revoke-center` ;
- côté Center (`internal/center/`), les réponses des hubs sont bornées (taille, délai), sans redirection, certificat épinglé, textes nettoyés et échappés ; un accès révoqué n'est jamais repris seul.

## Fait / à faire

Fait : étape 1 de Center (`vigix center login|run|sites|service`, page des sites), appli Windows (job « Appli Windows » de la release), langues FR/EN partout, webhooks Teams et Google Chat.

À faire, dans l'ordre :

1. **Vérifier la première release avec l'appli Windows** (jamais compilée ici, faute de Windows).
2. **Finir l'étape 1 de Center** : accès pair-à-pair aux hubs (client WebRTC en Go, même protocole que `app/lib/net/p2p.dart` côté appli et `internal/p2p/server.go` côté hub) ; service Windows de Center.
3. **Étape 2** : interface web = l'appli Flutter compilée pour le web, servie par Center, qui relaie vers les hubs ; grand écran ; liste unique des alertes ; webhooks de Center par client.
4. **Étape 3** : plusieurs personnes par compte, rôles, sites par personne, double authentification, journal d'audit, puis SSO (Entra ID, Google). L'interface pourra alors écouter ailleurs que sur `127.0.0.1`.
5. **Étape 4** : actions sur plusieurs sites (mises à jour, langue, règles), rapports par client.
6. **Étape 5** : paliers Center dans la licence, Stripe et le Worker, documentation.

Autres pistes en attente : lecture d'Hyper-V par WMI au lieu de PowerShell (≈ 2 % d'un cœur de gagné sur un hôte), notifications Windows appli fermée (icône dans la zone de notification).
