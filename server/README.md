# Serveur de comptes Vigix

Petit serveur (Cloudflare Worker + base D1) qui gère :

- la connexion **par code e-mail** (pas de mot de passe) ;
- l'**offre** de chaque compte (free, network, protect, complete) ;
- la **licence signée** (Ed25519) que l'appli transmet aux agents, qui la vérifient sans contacter le serveur.

Gratuit dans les limites de Cloudflare (100 000 requêtes par jour, 5 Go de base).

## Fonctionnement

| Route | Rôle |
|---|---|
| `POST /v1/auth/start {email}` | envoie un code à 6 chiffres (10 min, 5 essais, 5 codes par heure) |
| `POST /v1/auth/verify {email, code}` | crée le compte au besoin, ouvre une session de 30 jours |
| `GET /v1/license` | licence signée de 30 jours (jamais au-delà de la fin d'abonnement) |
| `GET /v1/account` | même contenu, sans signature |
| `POST /v1/auth/logout` | ferme la session |
| `GET /v1/health` | état ; `email` vaut `on`, `test` ou `off` |

L'appli renouvelle la licence à chaque ouverture (au plus une fois par jour) et la transmet à chaque site. Si le serveur ou le téléphone restent hors ligne, l'agent garde l'offre 14 jours après l'échéance, puis repasse en gratuit.

**Mode test** (`DEV_MODE = "1"`, réglage par défaut) : sans envoi d'e-mails configuré, le code s'affiche directement dans l'appli. N'importe qui peut alors se connecter avec n'importe quelle adresse : c'est sans risque tant que tous les comptes sont gratuits, mais **il faut le couper avant de vendre une offre**.

## Mise en ligne (une fois)

Il faut Node.js et, sous Windows, **Git Bash** (fourni avec Git) pour les commandes `openssl`.

1. Crée un compte gratuit sur <https://dash.cloudflare.com/sign-up>.
2. Dans le dossier `server` :
   ```bash
   npm install
   npx wrangler login
   npx wrangler d1 create vigix-accounts
   ```
   Recopie le `database_id` affiché dans `wrangler.toml` (à la place de `A_REMPLACER`).
3. Crée les tables :
   ```bash
   npx wrangler d1 execute vigix-accounts --remote --file=schema.sql
   ```
4. Crée la **clé des licences** (distincte de celle des mises à jour) :
   ```bash
   openssl genpkey -algorithm ed25519 -out vigix-license.pem
   openssl pkey -in vigix-license.pem -outform DER | tail -c 32 | base64 | npx wrangler secret put LICENSE_SIGNING_KEY
   openssl pkey -in vigix-license.pem -pubout -outform DER | tail -c 32 | base64
   ```
   La dernière commande affiche la clé publique. Range `vigix-license.pem` dans ton gestionnaire de mots de passe puis supprime-le du disque : ne le mets jamais dans le dépôt.
5. Déploie :
   ```bash
   npx wrangler deploy
   ```
   Wrangler affiche l'adresse, du type `https://vigix-accounts.<ton-sous-domaine>.workers.dev`. Vérifie avec `curl <adresse>/v1/health`.
6. Dans GitHub, dépôt Vigix → Settings → Secrets and variables → Actions → onglet **Variables**, ajoute :
   - `VIGIX_LICENSE_PUBLIC_KEY` : la clé publique de l'étape 4 ;
   - `VIGIX_ACCOUNTS_URL` : l'adresse de l'étape 5, sans `/` final.

   Les versions publiées ensuite contiennent l'écran « Mon compte » actif, et des agents qui savent vérifier les licences.

## Gérer les offres (en attendant le paiement)

```bash
# passer un compte en offre complète jusqu'à fin 2027
npx wrangler d1 execute vigix-accounts --remote --command \
  "UPDATE accounts SET plan='complete', plan_expires='2027-12-31T00:00:00Z' WHERE email='client@exemple.fr'"

# liste des comptes
npx wrangler d1 execute vigix-accounts --remote --command "SELECT email, plan, plan_expires FROM accounts"
```

`max_hosts` force un nombre d'hôtes particulier (NULL : celui de l'offre, voir `src/plans.ts`).

## Envoi des e-mails (quand tu auras un domaine)

1. Achète un domaine (environ 10 € par an) et ajoute-le sur <https://resend.com> (gratuit : 3 000 e-mails par mois, 100 par jour). Suis les instructions DNS de Resend.
2. Puis :
   ```bash
   npx wrangler secret put RESEND_API_KEY
   ```
3. Dans `wrangler.toml`, sous `[vars]` : `MAIL_FROM = "Vigix <connexion@ton-domaine.fr>"` et `DEV_MODE = "0"`, puis `npx wrangler deploy`.

## Développement

```bash
npm test                       # tests (Node 22, sans Cloudflare)
npx tsc -p .                   # vérification des types
echo 'LICENSE_SIGNING_KEY="…"' > .dev.vars   # graine de test, jamais la vraie
npx wrangler d1 execute vigix-accounts --local --file=schema.sql
npx wrangler dev               # serveur local sur http://localhost:8787
```

Pour un agent de test : `make build VIGIX_LICENSE_PUBLIC_KEY=<clé publique de test>`.
