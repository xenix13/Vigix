#!/usr/bin/env bash
# Prépare Stripe pour Vigix : une offre = un produit, prix tous les 31 jours,
# Entreprise par paliers (10 € le premier site, 5 € les suivants), webhook.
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

flat() { # produit, prix en centimes
  stripe prices create "${MODE[@]}" --product "$1" --currency eur --unit-amount "$2" \
    -d "recurring[interval]=day" -d "recurring[interval_count]=31" -d "tax_behavior=inclusive" | id_of
}

echo "Produits et prix…"
P_NET=$(product "Vigix Réseau" "Flux réseau et globe, hôtes illimités, pile d'agents, diagnostic des pannes")
P_PRO=$(product "Vigix Protect" "Sécurité du réseau, hôtes illimités, pile d'agents, diagnostic des pannes")
P_ALL=$(product "Vigix Complète" "Réseau et Protect, hôtes illimités, pile d'agents, diagnostic des pannes")
P_ENT=$(product "Vigix Entreprise" "Complète sur plusieurs sites, rapports mensuels en PDF, contrôle approfondi des sauvegardes")

PRICE_NET=$(flat "$P_NET" 400)
PRICE_PRO=$(flat "$P_PRO" 400)
PRICE_ALL=$(flat "$P_ALL" 600)
PRICE_ENT=$(stripe prices create "${MODE[@]}" --product "$P_ENT" --currency eur \
  -d "recurring[interval]=day" -d "recurring[interval_count]=31" -d "recurring[usage_type]=licensed" \
  -d "billing_scheme=tiered" -d "tiers_mode=graduated" -d "tax_behavior=inclusive" \
  -d "tiers[0][up_to]=1" -d "tiers[0][unit_amount]=1000" \
  -d "tiers[1][up_to]=inf" -d "tiers[1][unit_amount]=500" | id_of)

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

C'est prêt. À copier dans server/wrangler.toml, section [vars] :

STRIPE_PRICE_NETWORK = "$PRICE_NET"
STRIPE_PRICE_PROTECT = "$PRICE_PRO"
STRIPE_PRICE_COMPLETE = "$PRICE_ALL"
STRIPE_PRICE_ENTERPRISE = "$PRICE_ENT"

Puis les deux secrets (la commande te demande la valeur, rien ne reste dans l'historique) :

  npx wrangler secret put STRIPE_WEBHOOK_SECRET    # colle la valeur ci-dessous
  npx wrangler secret put STRIPE_SECRET_KEY        # ta clé restreinte rk_… (voir README)

Secret du webhook $HOOK_ID (à coller une fois, il ne sera plus affiché) :
$HOOK_SECRET

Reste à activer le portail client : Tableau de bord → Paramètres → Billing → Portail client
(annulation, carte, factures, changement entre les quatre produits Vigix).
EOF
