# Serveur de comptes Vigix

Petit serveur (Cloudflare Worker + base D1), gratuit dans les limites de Cloudflare
(100 000 requêtes par jour, 5 Go de base). Il gère :

- les **comptes** (e-mail + mot de passe) ;
- la **synchronisation des sites** entre les applis d'un même compte, chiffrés de bout en bout ;
- l'**abonnement** au nombre d'agents : essai de 15 jours, puis mois ou années renouvelés jusqu'à résiliation ;
- la **licence signée** (Ed25519) que les agents vérifient hors ligne et renouvellent seuls.

## Sécurité du compte et mot de passe oublié

Le mot de passe ne quitte jamais l'appli. Elle en tire une clé (PBKDF2-SHA256,
300 000 tours, sel = e-mail), puis deux sous-clés :

- une **empreinte d'accès**, la seule envoyée au serveur, qui la hache encore avec son propre sel ;
- une **clé de chiffrement**, qui chiffre la clé du coffre.

Les sites, jetons d'accès aux agents compris, sont chiffrés dans l'appli (AES-256-GCM)
avant l'envoi. Comme une console cloud (Nebula, UniFi Site Manager…), le serveur garde en
plus une **copie de la clé du coffre**, chiffrée avec sa propre clé `ESCROW_KEY` : après
un mot de passe oublié, une fois l'adresse e-mail prouvée par un code, il rend cette clé
à l'appli et **les sites sont conservés**, même sur un téléphone neuf.

Contrepartie, à connaître : quelqu'un qui obtiendrait à la fois la base et la clé
`ESCROW_KEY` (donc ton compte Cloudflare) pourrait lire les sites de tes clients. Protège
ce compte (double authentification).

La clé n'est jamais rendue en mode test (code affiché dans l'appli, pas d'e-mail) : là, le
coffre repart de zéro et l'appli y renvoie les sites qu'elle a encore.

## Abonnement

| État | Ce qui se passe |
|---|---|
| `trial` | 15 jours de l'offre Pro (5 agents) à la création du compte, une seule fois, sans renouvellement |
| `active` | période payée (mois ou année chez Stripe, 31 jours en activation manuelle) |
| `canceled` | résilié : l'offre reste jusqu'à la fin de la période payée, puis passe en gratuit, sans délai de grâce |
| `free` | aucune période en cours |

Les agents reçoivent de l'appli une **clé de site** (elle ne donne accès qu'à la licence)
et redemandent leur licence chaque jour. Si l'abonnement se renouvelle mais que le serveur
est injoignable, ils gardent l'offre 14 jours ; s'il est résilié, ils passent en gratuit
à la date exacte de fin.

Le prélèvement automatique passe par **Stripe** (voir « Paiement par carte » plus bas) :
l'appli ouvre la page de paiement Stripe, et Stripe prévient le serveur à chaque paiement,
renouvellement, résiliation ou échec.

| Offre | Prix | Agents compris | Agent en plus | Fonctions |
|---|---|---|---|---|
| Gratuit | 0 € | 3 | — | supervision, journaux, alertes |
| Pro | 9 €/mois ou 90 €/an | 5 | 1,50 €/mois | + réseau, Protect, pile d'agents, diagnostic ; un site |
| Entreprise | 29 €/mois ou 290 €/an | 10 | 2 €/mois | + plusieurs sites, rapports PDF, contrôle des sauvegardes |

On compte les **agents installés**. Les appareils surveillés sans agent (ping, carte, VM et
conteneurs vus par Proxmox) restent illimités.

**Réserve d'agents.** La licence est propre à chaque site et porte son nombre d'agents ;
le hub du site refuse les agents en trop. Pro : toute la réserve va à un site (le premier
qui demande sa licence, puis celui choisi dans l'appli). Entreprise : la réserve se
répartit entre les sites depuis l'appli ; un nouveau site prend ce qui reste. Un site sans
agents attribués reçoit la licence gratuite (3 agents). Un site retiré rend ses agents à
la réserve. Sans Stripe configuré, `POST /v1/admin/subscribe` reste possible (voir plus bas).

## Routes

| Route | Rôle |
|---|---|
| `POST /v1/auth/register` | création du compte et de l'essai |
| `POST /v1/auth/prelogin`, `POST /v1/auth/login` | connexion (10 essais par 15 min) |
| `POST /v1/auth/password` | changement de mot de passe (coffre conservé) |
| `POST /v1/auth/reset/start`, `/verify`, `/finish` | mot de passe oublié, par code e-mail (sites conservés) |
| `POST /v1/vault/escrow` | copie de récupération de la clé du coffre |
| `GET` / `PUT /v1/vault` | coffre chiffré, écriture conditionnelle (409 si une autre appli a écrit) |
| `GET /v1/subscription`, `POST …/cancel`, `POST …/resume` | abonnement (résiliation transmise à Stripe) |
| `GET /v1/plans` | offres et prix affichés dans l'appli |
| `POST /v1/billing/checkout` | page de paiement Stripe pour une offre |
| `POST /v1/billing/portal` | espace Stripe du client : carte, factures, changement d'offre |
| `POST /v1/stripe/webhook` | événements Stripe (signature vérifiée) |
| `GET /paiement/ok`, `/annule`, `/retour` | pages de retour après Stripe |
| `GET /v1/license` | licence signée d'un site (clé du site, ou session de l'appli avec `?site=`) |
| `POST /v1/sites/key` | clé d'un site pour son agent (une par site, remplacée si redemandée) |
| `GET /v1/sites`, `POST /v1/sites/agents`, `POST /v1/sites/remove` | sites du compte, agents attribués à chacun |
| `POST /v1/billing/agents` | nombre d'agents de l'abonnement (prorata) |
| `DELETE /v1/account` | suppression du compte |
| `POST /v1/admin/subscribe` | paiement reçu (jeton `ADMIN_TOKEN`) |

**Mode test** (`DEV_MODE = "1"`, par défaut) : sans envoi d'e-mails, le code de
réinitialisation s'affiche dans l'appli. N'importe qui pourrait alors réinitialiser
le mot de passe d'un autre compte (sans récupérer ses sites, la clé n'étant jamais rendue
dans ce mode) : **à couper dès que l'envoi d'e-mails est en place, et avant de vendre une offre.**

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
   La dernière commande affiche la clé publique. Crée aussi le jeton d'administration
   (il sert à enregistrer les paiements à la main en attendant le prestataire) :
   ```bash
   openssl rand -base64 32 | tee /dev/stderr | npx wrangler secret put ADMIN_TOKEN
   ```
   Note-le dans ton gestionnaire de mots de passe. Puis la clé qui protège les copies de
   récupération (à ne jamais changer ensuite, sinon les anciennes copies deviennent illisibles) :
   ```bash
   openssl rand -base64 32 | tee /dev/stderr | npx wrangler secret put ESCROW_KEY
   ```
   Garde-la aussi dans ton gestionnaire de mots de passe. Range `vigix-license.pem` dans ton gestionnaire de mots de passe puis supprime-le du disque : ne le mets jamais dans le dépôt.
5. Déploie :
   ```bash
   npx wrangler deploy
   ```
   Wrangler affiche l'adresse, du type `https://vigix-accounts.<ton-sous-domaine>.workers.dev`. Vérifie avec `curl <adresse>/v1/health`.
6. Dans GitHub, dépôt Vigix → Settings → Secrets and variables → Actions → onglet **Variables**, ajoute :
   - `VIGIX_LICENSE_PUBLIC_KEY` : la clé publique de l'étape 4 ;
   - `VIGIX_ACCOUNTS_URL` : l'adresse de l'étape 5, sans `/` final.

   Les versions publiées ensuite contiennent l'écran « Mon compte » actif, et des agents qui savent vérifier les licences.

## Paiement par carte (Stripe)

Stripe ne coûte rien tant qu'il n'y a pas de vente (commission par paiement). Pour
encaisser pour de vrai, Stripe demande ton identité et un statut (micro-entreprise par
exemple) : en attendant, tout fonctionne en **mode test** avec de fausses cartes.

1. Crée un compte sur stripe.com, puis un **bac à sable** (Tableau de bord → menu du compte →
   Bacs à sable) : un environnement de test isolé de la production. Sur ton ordinateur :
   ```bash
   npm install -g @stripe/cli
   stripe login                      # choisis le bac à sable
   ```
2. Le catalogue et le webhook en une commande (Pro et Entreprise, prix mensuels et annuels
   par paliers au nombre d'agents, webhook avec ses neuf événements) :
   ```bash
   ./scripts/stripe-setup.sh https://<adresse du serveur de comptes>
   ```
   Le script affiche les quatre `price_…` (`STRIPE_PRICE_PRO`, `…_PRO_YEAR`, `…_ENTERPRISE`,
   `…_ENTERPRISE_YEAR`) à mettre en variables du Worker ou dans `wrangler.toml` (section `[vars]`)
   et le secret du webhook. Les prix sont TTC (`tax_behavior=inclusive`).
3. **Une clé restreinte**, pas la clé secrète : Développeurs → Clés API → Créer une clé
   restreinte « Vigix comptes », avec seulement :
   - Checkout Sessions : écriture
   - Subscriptions : écriture (résiliation, nombre de sites, arrêt en cas de litige)
   - Customer portal : écriture
   - Charges : lecture (litiges et alertes de fraude)
   - tout le reste : aucun accès

   Si une clé fuit un jour, elle ne permet ni de rembourser ni de lire tes clients.
   Ajoute aussi une restriction d'adresse IP si ton hébergeur en a de fixes.
4. **Paramètres → Billing → Portail client** : active-le (moyen de paiement, factures,
   résiliation ; changement entre Pro et Entreprise ; quantité modifiable).
5. Les deux secrets, que tu tapes toi-même (jamais dans le code ni dans un fichier suivi par git) :
   ```bash
   npx wrangler secret put STRIPE_SECRET_KEY      # rk_test_… de l'étape 3
   npx wrangler secret put STRIPE_WEBHOOK_SECRET  # whsec_… affiché à l'étape 2
   npx wrangler deploy
   ```
6. Essai : dans l'appli, Compte → Choisir → carte `4242 4242 4242 4242`, date future,
   n'importe quel code. Retourne dans l'appli : l'offre passe active et part vers tes sites.
   Pour suivre les événements en direct : `stripe logs tail`.

Pour vendre : `LIVE=1 ./scripts/stripe-setup.sh …` sur le compte en production, une nouvelle
clé restreinte `rk_live_…`, et les nouveaux `price_…` / `whsec_…`. Le serveur relit toujours
l'abonnement chez Stripe : l'ordre ou la répétition des événements n'a pas d'importance.

Ce que fait le serveur à chaque événement :
- paiement, renouvellement, changement d'offre, résiliation : l'abonnement est relu chez
  Stripe et la licence suit ;
- **litige**, **remboursement complet** ou **alerte de fraude** : l'abonnement est arrêté
  tout de suite (plus de prélèvement, licence gratuite) ; tu décides ensuite du reste
  depuis le tableau de bord (rembourser, contester) ;
- la page de paiement demande la raison sociale et le numéro de TVA aux entreprises qui le
  souhaitent, pour qu'ils figurent sur la facture.

**TVA.** En micro-entreprise sous le seuil de la franchise, tu ne factures pas de TVA : rien
à régler. Le jour où tu y es assujetti, il faudra activer Stripe Tax (Paramètres → Taxes),
déclarer ton immatriculation, puis activer le calcul automatique sur la page de paiement :
sans immatriculation active, Stripe ne collecte rien et ne prévient pas.

## Enregistrer un paiement à la main (sans Stripe)

```bash
# 31 jours d'offre Pro, 5 agents (ajoutés à la période en cours si c'est la même offre)
curl -X POST https://<adresse>/v1/admin/subscribe \
  -H "Authorization: Bearer <ADMIN_TOKEN>" \
  -d '{"email":"client@exemple.fr","plan":"pro"}'
# Entreprise, 25 agents
curl -X POST https://<adresse>/v1/admin/subscribe \
  -H "Authorization: Bearer <ADMIN_TOKEN>" \
  -d '{"email":"client@exemple.fr","plan":"enterprise","agents":25}'

# comptes et abonnements
npx wrangler d1 execute vigix-accounts --remote --command \
  "SELECT a.email, s.plan, s.trial, s.auto_renew, datetime(s.period_end,'unixepoch') AS fin FROM accounts a LEFT JOIN subscriptions s ON s.account_id = a.id"
```

## Envoi des e-mails (quand tu auras un domaine)

1. Achète un domaine (environ 10 € par an) et ajoute-le sur <https://resend.com> (gratuit : 3 000 e-mails par mois, 100 par jour). Suis les instructions DNS de Resend.
   Les e-mails servent à la réinitialisation du mot de passe.
2. Puis :
   ```bash
   npx wrangler secret put RESEND_API_KEY
   ```
3. Dans `wrangler.toml`, sous `[vars]` : `MAIL_FROM = "Vigix <connexion@ton-domaine.fr>"` et `DEV_MODE = "0"`, puis `npx wrangler deploy`.

## Développement

```bash
npm test                       # tests (Node 22 et SQLite, avec le vrai schema.sql)
npx tsc -p .                   # vérification des types
echo 'LICENSE_SIGNING_KEY="…"' > .dev.vars   # graine de test, jamais la vraie
npx wrangler d1 execute vigix-accounts --local --file=schema.sql
npx wrangler dev               # serveur local sur http://localhost:8787
```

Pour un agent de test : `make build VIGIX_LICENSE_PUBLIC_KEY=<clé publique de test>`.
Essai complet depuis l'appli (`app/test/accounts_live_test.dart`) :
`VIGIX_ACCOUNTS_LIVE=http://localhost:8787 VIGIX_AGENT="https://127.0.0.1:9100|jeton|empreinte" flutter test test/accounts_live_test.dart`.

Limite à surveiller : un Worker gratuit dispose de 10 ms de calcul par requête. Le
hachage côté serveur est volontairement léger (5 000 tours, l'appli fait le gros du
travail) pour tenir dedans ; si Cloudflare refusait des connexions pour dépassement,
l'offre Workers payante (5 $ par mois) lève cette limite.
