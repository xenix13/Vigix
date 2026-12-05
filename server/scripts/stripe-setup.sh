#!/usr/bin/env bash
# Prépare Stripe pour Vigix : deux produits (Pro, Entreprise), chacun avec un prix
# mensuel et un prix annuel par paliers (agents compris, puis prix par agent), et le webhook.
#   Pro        :  9 €/mois pour 5 agents, puis 2,50 € par agent  (annuel : 90 €, puis 25 €)
#   Entreprise : 29 €/mois pour 10 agents, puis 3 € par agent     (annuel : 290 €, puis 30 €)
#
# À lancer sur TON ordinateur, avec la CLI Stripe connectée à ton compte :
#   stripe login            (ou un bac à sable : Tableau de bord → Bacs à sable)
#   ./scripts/stripe-setup.sh https://<adresse du serveur de comptes>
#
# Par défaut tout est créé en mode test. Pour la production : LIVE=1 ./scripts/stripe-setup.sh …
# Les clés ne sont jamais affichées ni enregistrées par ce script.
set -euo pipefail

SERVER=${1:?"usage : $0 https://<adresse du serveur de comptes>"}
SERVER=${SERVER%/}
MODE=()
[ "${LIVE:-}" = 1 ] && MODE=(--live)

command -v stripe >/dev/null || { echo "CLI Stripe absente : npm install -g @stripe/cli"; exit 1; }
stripe whoami --format json >/dev/null 2>&1 || { echo "Connecte d'abord la CLI : stripe login"; exit 1; }

# Premier « "id": "…" » d'une réponse JSON (l'objet créé).
id_of() { sed -n 's/^  "id": "\([^"]*\)".*/\1/p' | head -1; }
field() { sed -n "s/^  \"$1\": \"\([^\"]*\)\".*/\1/p" | head -1; }

product() { # nom, description
  stripe products create "${MODE[@]}" --name "$1" --description "$2" -d "metadata[vigix]=1" | id_of
}

tiered() { # produit, intervalle (month|year), agents compris, prix de base (centimes), prix par agent en plus (centimes)
  stripe prices create "${MODE[@]}" --product "$1" --currency eur \
    -d "recurring[interval]=$2" -d "recurring[usage_type]=licensed" \
    -d "billing_scheme=tiered" -d "tiers_mode=graduated" -d "tax_behavior=inclusive" \
    -d "tiers[0][up_to]=$3" -d "tiers[0][flat_amount]=$4" -d "tiers[0][unit_amount]=0" \
    -d "tiers[1][up_to]=inf" -d "tiers[1][unit_amount]=$5" | id_of
}

echo "Produits et prix…"
P_PRO=$(product "Vigix Pro" "Un site : réseau, Protect, pile d'agents, diagnostic des pannes. 5 agents compris.")
P_ENT=$(product "Vigix Entreprise" "Plusieurs sites, rapports mensuels en PDF, contrôle approfondi des sauvegardes. 10 agents compris.")

PRICE_PRO=$(tiered "$P_PRO" month 5 900 250)
PRICE_PRO_YEAR=$(tiered "$P_PRO" year 5 9000 2500)
PRICE_ENT=$(tiered "$P_ENT" month 10 2900 300)
PRICE_ENT_YEAR=$(tiered "$P_ENT" year 10 29000 3000)

echo "Webhook…"
EVENTS=(checkout.session.completed customer.subscription.created customer.subscription.updated
  customer.subscription.deleted invoice.paid invoice.payment_failed
  charge.refunded charge.dispute.created radar.early_fraud_warning.created)
ARGS=()
for e in "${EVENTS[@]}"; do ARGS+=(-d "enabled_events[]=$e"); done
HOOK=$(stripe webhook_endpoints create "${MODE[@]}" --url "$SERVER/v1/stripe/webhook" \
  --description "Vigix : abonnements" "${ARGS[@]}")
HOOK_ID=$(echo "$HOOK" | id_of)
HOOK_SECRET=$(echo "$HOOK" | field secret)

cat <<EOF

C'est prêt. Variables du Worker (type Text), ou section [vars] de wrangler.toml :

STRIPE_PRICE_PRO = "$PRICE_PRO"
STRIPE_PRICE_PRO_YEAR = "$PRICE_PRO_YEAR"
STRIPE_PRICE_ENTERPRISE = "$PRICE_ENT"
STRIPE_PRICE_ENTERPRISE_YEAR = "$PRICE_ENT_YEAR"

Puis les deux secrets (la commande te demande la valeur, rien ne reste dans l'historique) :

  npx wrangler secret put STRIPE_WEBHOOK_SECRET    # colle la valeur ci-dessous
  npx wrangler secret put STRIPE_SECRET_KEY        # ta clé restreinte rk_… (voir README)

Secret du webhook $HOOK_ID (à coller une fois, il ne sera plus affiché) :
$HOOK_SECRET

Reste à activer le portail client : Tableau de bord → Paramètres → Billing → Portail client
(annulation, carte, factures, changement entre Pro et Entreprise, quantité modifiable).
EOF
