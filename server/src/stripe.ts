// Paiement par Stripe, sans bibliothèque : API REST (formulaires) et webhooks signés.
//
// À préparer avec scripts/stripe-setup.sh (voir README) : un produit par offre, avec un
// prix mensuel et un prix annuel par paliers (agents compris, puis prix par agent) ; le
// portail client activé ; un webhook vers /v1/stripe/webhook.
import type { DB } from './db.ts';
import { agentsOf, isPaidPlan, type PaidPlan, type Period } from './plans.ts';

export type { PaidPlan };
export type PriceKey = `${PaidPlan}_${Period}`;

export interface StripeConfig {
  secret: string; // clé restreinte rk_… (conseillé) ou secrète sk_…
  webhookSecret: string; // whsec_…
  prices: Partial<Record<PriceKey, string>>; // identifiants price_… par offre et période
  fetch?: typeof fetch; // remplaçable dans les tests
}

/** Appel de l'API Stripe (corps en formulaire, clés imbriquées « a[b][0] »). */
export async function stripeApi(cfg: StripeConfig, method: 'GET' | 'POST' | 'DELETE', path: string, params: Record<string, string> = {}) {
  const f = cfg.fetch ?? fetch;
  const form = new URLSearchParams(params).toString();
  const url = `https://api.stripe.com/v1/${path}${method === 'GET' && form ? `?${form}` : ''}`;
  const r = await f(url, {
    method,
    headers: { authorization: `Bearer ${cfg.secret}`, 'content-type': 'application/x-www-form-urlencoded', 'stripe-version': '2025-03-31.basil' },
    body: method === 'POST' ? form : undefined,
  });
  const j = (await r.json()) as any;
  if (!r.ok) throw new Error(`Stripe ${r.status} : ${j?.error?.message ?? 'erreur'}`);
  return j;
}

const hex = (b: ArrayBuffer) => [...new Uint8Array(b)].map((x) => x.toString(16).padStart(2, '0')).join('');

/** Vérifie l'en-tête Stripe-Signature (HMAC-SHA256 de « t.corps », 5 minutes de tolérance). */
export async function verifyWebhook(raw: string, header: string, secret: string, now: number): Promise<boolean> {
  const parts = header.split(',').map((p) => p.split('=') as [string, string]);
  const t = Number(parts.find(([k]) => k === 't')?.[1]);
  const sigs = parts.filter(([k]) => k === 'v1').map(([, v]) => v);
  if (!Number.isFinite(t) || Math.abs(now - t) > 300 || sigs.length === 0) return false;
  const key = await crypto.subtle.importKey('raw', new TextEncoder().encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  const want = hex(await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(`${t}.${raw}`)));
  return sigs.some((s) => s.length === want.length && timingSafe(s, want));
}

function timingSafe(a: string, b: string) {
  let d = 0;
  for (let i = 0; i < a.length; i++) d |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return d === 0;
}

export function planOfPrice(cfg: StripeConfig, price: string): { plan: PaidPlan; period: Period } | null {
  for (const [key, id] of Object.entries(cfg.prices)) {
    const [plan, period] = key.split('_');
    if (id === price && isPaidPlan(plan) && (period === 'month' || period === 'year')) return { plan, period };
  }
  return null;
}

/** Abonnement Stripe → ligne locale. L'état est toujours relu chez Stripe : l'ordre des événements n'importe pas. */
export async function syncSubscription(cfg: StripeConfig, db: DB, subId: string, now: number): Promise<string | null> {
  const s = await stripeApi(cfg, 'GET', `subscriptions/${encodeURIComponent(subId)}`);
  const accountId = String(s.metadata?.account_id ?? '');
  if (!accountId) return null;
  const acc = await db.prepare('SELECT id FROM accounts WHERE id = ?').bind(accountId).first<{ id: string }>();
  if (!acc) return null;
  const item = s.items?.data?.[0];
  const found = planOfPrice(cfg, String(item?.price?.id ?? ''));
  if (!found) return null;
  const plan = found.plan;
  const start = Number(s.current_period_start ?? item?.current_period_start ?? now);
  const end = Number(s.current_period_end ?? item?.current_period_end ?? now);
  const cur = await db.prepare('SELECT period_end, provider_ref FROM subscriptions WHERE account_id = ?').bind(accountId).first<{ period_end: number; provider_ref: string | null }>();
  // Un ancien abonnement Stripe ne remplace pas le nouveau.
  if (cur?.provider_ref && cur.provider_ref !== s.id && ['canceled', 'incomplete_expired'].includes(s.status)) return accountId;

  let periodEnd: number;
  let renew = s.cancel_at_period_end ? 0 : 1;
  switch (s.status) {
    case 'active':
    case 'trialing':
      periodEnd = end; // payé jusqu'à la fin de la période
      break;
    case 'past_due': // renouvellement impayé, Stripe réessaie : pas de nouvelle période offerte
      periodEnd = Math.min(end, Math.max(cur?.period_end ?? start, start));
      break;
    case 'canceled':
    case 'unpaid':
    case 'incomplete_expired':
      periodEnd = Math.min(cur?.period_end ?? now, Number(s.ended_at ?? now) || now);
      renew = 0;
      break;
    default: // incomplete : premier paiement en attente
      return accountId;
  }
  await db
    .prepare(
      "INSERT OR REPLACE INTO subscriptions (account_id, plan, trial, period_start, period_end, auto_renew, provider, provider_ref, sites) VALUES (?, ?, 0, ?, ?, ?, 'stripe', ?, ?)",
    )
    .bind(accountId, plan, start, periodEnd, renew, s.id, agentsOf(plan, Number(item?.quantity ?? 0))) // sites : agents achetés
    .run();
  if (s.customer) await db.prepare('UPDATE accounts SET stripe_customer = ? WHERE id = ?').bind(String(s.customer), accountId).run();
  return accountId;
}

/** Abonnement concerné par un événement Stripe (selon la version de l'API, il n'est pas au même endroit). */
export function subscriptionOf(event: any): string | null {
  const o = event?.data?.object ?? {};
  switch (event?.type) {
    case 'checkout.session.completed':
      return typeof o.subscription === 'string' ? o.subscription : null;
    case 'customer.subscription.created':
    case 'customer.subscription.updated':
    case 'customer.subscription.deleted':
      return typeof o.id === 'string' ? o.id : null;
    case 'invoice.paid':
    case 'invoice.payment_succeeded':
    case 'invoice.payment_failed': {
      const s = o.subscription ?? o.parent?.subscription_details?.subscription;
      return typeof s === 'string' ? s : typeof s?.id === 'string' ? s.id : null;
    }
  }
  return null;
}

/**
 * Événements de risque : litige, remboursement complet, alerte de fraude. On remonte du
 * paiement au client Stripe, puis à son abonnement, qu'on arrête tout de suite (plus de
 * prélèvement, licence repassée en gratuit). Renvoie l'abonnement arrêté.
 */
export async function riskEvent(cfg: StripeConfig, db: DB, event: any): Promise<string | null> {
  const o = event?.data?.object ?? {};
  let charge: any;
  switch (event?.type) {
    case 'charge.dispute.created':
    case 'radar.early_fraud_warning.created':
      charge = typeof o.charge === 'string' ? await stripeApi(cfg, 'GET', `charges/${encodeURIComponent(o.charge)}`) : o.charge;
      break;
    case 'charge.refunded':
      if (!o.refunded) return null; // remboursement partiel : l'abonnement continue
      charge = o;
      break;
    default:
      return null;
  }
  const customer = typeof charge?.customer === 'string' ? charge.customer : charge?.customer?.id;
  if (!customer) return null;
  const row = await db
    .prepare("SELECT s.provider_ref AS ref FROM accounts a JOIN subscriptions s ON s.account_id = a.id WHERE a.stripe_customer = ? AND s.provider = 'stripe'")
    .bind(customer)
    .first<{ ref: string | null }>();
  if (!row?.ref) return null;
  const sub = await stripeApi(cfg, 'GET', `subscriptions/${encodeURIComponent(row.ref)}`);
  if (!['canceled', 'incomplete_expired'].includes(sub.status)) {
    await stripeApi(cfg, 'DELETE', `subscriptions/${encodeURIComponent(row.ref)}`);
  }
  return row.ref;
}
