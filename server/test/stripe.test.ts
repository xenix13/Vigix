import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handle, type Deps } from '../src/app.ts';
import { importSigningKey } from '../src/crypto.ts';
import { subscriptionOf, verifyWebhook } from '../src/stripe.ts';
import { memoryDB } from './d1.ts';

const seed = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));
const DAY = 86400;
const WHSEC = 'whsec_test';

/** Stripe simulé : abonnements en mémoire, appels enregistrés. */
function fakeStripe(now: () => number) {
  const subs: Record<string, any> = {};
  const calls: { method: string; path: string; params: URLSearchParams }[] = [];
  const fetch = (async (url: string, init: RequestInit) => {
    const u = new URL(url);
    const path = u.pathname.replace('/v1/', '');
    const params = new URLSearchParams(init.method === 'POST' ? String(init.body) : u.search);
    calls.push({ method: init.method!, path, params });
    const ok = (j: unknown) => new Response(JSON.stringify(j), { status: 200 });
    if (path === 'checkout/sessions') return ok({ id: 'cs_1', url: 'https://checkout.stripe.com/c/cs_1' });
    if (path === 'billing_portal/sessions') return ok({ url: 'https://billing.stripe.com/p/1' });
    const ch = path.match(/^charges\/(.+)$/);
    if (ch) return ok({ id: ch[1], customer: 'cus_1', refunded: false });
    const m = path.match(/^subscriptions\/(.+)$/);
    if (m && subs[m[1]] && init.method === 'DELETE') {
      Object.assign(subs[m[1]], { status: 'canceled', ended_at: now() });
      return ok(subs[m[1]]);
    }
    if (m && subs[m[1]]) {
      if (init.method === 'POST' && params.has('cancel_at_period_end')) subs[m[1]].cancel_at_period_end = params.get('cancel_at_period_end') === 'true';
      return ok(subs[m[1]]);
    }
    return new Response(JSON.stringify({ error: { message: 'No such resource' } }), { status: 404 });
  }) as typeof globalThis.fetch;
  const newSub = (id: string, accountId: string, price: string, days = 31) => {
    subs[id] = {
      id,
      status: 'active',
      customer: 'cus_1',
      cancel_at_period_end: false,
      metadata: { account_id: accountId },
      items: { data: [{ price: { id: price }, current_period_start: now(), current_period_end: now() + days * DAY }] },
    };
    return subs[id];
  };
  return { fetch, subs, calls, newSub };
}

async function sign(body: string, t: number, secret = WHSEC) {
  const key = await crypto.subtle.importKey('raw', new TextEncoder().encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  const sig = await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(`${t}.${body}`));
  return `t=${t},v1=${[...new Uint8Array(sig)].map((x) => x.toString(16).padStart(2, '0')).join('')}`;
}

function setup() {
  const db = memoryDB();
  let t = Date.parse('2026-12-03T10:00:00Z');
  const now = () => Math.floor(t / 1000);
  const stripe = fakeStripe(now);
  const d: Deps = {
    db,
    signingKey: () => importSigningKey(seed),
    sendCode: null,
    devMode: true,
    now: () => t,
    stripe: { secret: 'sk_test', webhookSecret: WHSEC, prices: { pro_month: 'price_net', pro_year: 'price_net_y', enterprise_month: 'price_ent', enterprise_year: 'price_ent_y' }, fetch: stripe.fetch },
  };
  const call = async (method: string, path: string, body?: unknown, token?: string) => {
    const headers: Record<string, string> = { 'content-type': 'application/json' };
    if (token) headers.authorization = `Bearer ${token}`;
    const r = await handle(new Request(`https://comptes.test${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) }), d);
    const text = await r.text();
    return { status: r.status, body: (text.startsWith('{') ? JSON.parse(text) : text) as any };
  };
  const hook = async (event: unknown, sig?: string) => {
    const raw = JSON.stringify(event);
    const r = await handle(
      new Request('https://comptes.test/v1/stripe/webhook', { method: 'POST', headers: { 'stripe-signature': sig ?? (await sign(raw, now())) }, body: raw }),
      d,
    );
    return r.status;
  };
  const register = async () => {
    const r = await call('POST', '/v1/auth/register', { email: 'client@exemple.fr', auth_hash: 'a'.repeat(43), wrapped_key: 'k', kdf_iter: 300000 });
    const acc = await db.prepare('SELECT id FROM accounts').first<{ id: string }>();
    return { token: r.body.token as string, id: acc!.id };
  };
  return { call, hook, register, stripe, now, advance: (s: number) => (t += s * 1000) };
}

test('offres et prix affichés', async () => {
  const { call } = setup();
  const r = await call('GET', '/v1/plans');
  assert.equal(r.body.payment, true);
  assert.deepEqual([r.body.free.included, r.body.year_months], [3, 10]);
  assert.deepEqual(
    r.body.plans.map((p: any) => [p.plan, p.price_eur, p.included, p.extra_eur, p.multi_site, p.available, p.available_year]),
    [
      ['pro', 9, 5, 1.5, false, true, true],
      ['enterprise', 29, 10, 2, true, true, true],
    ],
  );
});

test('paiement : page Stripe, webhook signé, licence, résiliation et reprise', async () => {
  const { call, hook, register, stripe, now, advance } = setup();
  const { token, id } = await register();

  const c = await call('POST', '/v1/billing/checkout', { plan: 'pro' }, token);
  assert.equal(c.status, 200);
  assert.equal(c.body.url, 'https://checkout.stripe.com/c/cs_1');
  const p = stripe.calls.at(-1)!.params;
  assert.equal(p.get('line_items[0][price]'), 'price_net');
  assert.equal(p.get('subscription_data[metadata][account_id]'), id);
  assert.equal(p.get('customer_email'), 'client@exemple.fr');
  assert.equal(p.get('tax_id_collection[enabled]'), 'true');
  assert.equal(p.has('payment_method_types[0]'), false); // moyens de paiement réglés dans le tableau de bord
  assert.equal(p.get('success_url'), 'https://comptes.test/paiement/ok');
  assert.equal((await call('POST', '/v1/billing/checkout', { plan: 'network' }, token)).status, 400);

  // Paiement reçu : Stripe prévient le serveur.
  stripe.newSub('sub_1', id, 'price_net');
  assert.equal(await hook({ type: 'checkout.session.completed', data: { object: { subscription: 'sub_1' } } }), 200);
  let s = await call('GET', '/v1/subscription', undefined, token);
  assert.deepEqual([s.body.plan, s.body.status, s.body.period_end, s.body.billing], ['pro', 'active', now() + 31 * DAY, true]);
  await call('POST', '/v1/sites/key', { label: 'Maison', site: 'maison' }, token);
  const lic = await call('GET', '/v1/license?site=maison', undefined, token);
  assert.equal(lic.body.plan, 'pro');
  assert.equal(lic.body.renews, true);

  // Déjà abonné : on passe par le portail.
  assert.equal((await call('POST', '/v1/billing/checkout', { plan: 'pro' }, token)).status, 409);
  assert.equal((await call('POST', '/v1/billing/portal', {}, token)).body.url, 'https://billing.stripe.com/p/1');
  assert.equal(stripe.calls.at(-1)!.params.get('customer'), 'cus_1');

  // Résiliation depuis l'appli : prélèvements arrêtés chez Stripe, offre gardée jusqu'au bout.
  s = await call('POST', '/v1/subscription/cancel', {}, token);
  assert.equal(stripe.calls.find((x) => x.path === 'subscriptions/sub_1' && x.method === 'POST')!.params.get('cancel_at_period_end'), 'true');
  assert.deepEqual([s.body.status, s.body.plan], ['canceled', 'pro']);
  s = await call('POST', '/v1/subscription/resume', {}, token);
  assert.equal(s.body.status, 'active');

  // Renouvellement (format d'événement récent : abonnement dans parent).
  advance(31 * DAY);
  stripe.subs.sub_1.items.data[0].current_period_start = now();
  stripe.subs.sub_1.items.data[0].current_period_end = now() + 31 * DAY;
  await hook({ type: 'invoice.paid', data: { object: { parent: { subscription_details: { subscription: 'sub_1' } } } } });
  s = await call('GET', '/v1/subscription', undefined, token);
  assert.deepEqual([s.body.status, s.body.period_end], ['active', now() + 31 * DAY]);

  // Renouvellement suivant impayé : pas de période offerte, l'offre s'arrête à la fin de la période payée.
  const paidUntil = now() + 31 * DAY;
  advance(31 * DAY);
  stripe.subs.sub_1.status = 'past_due';
  stripe.subs.sub_1.items.data[0].current_period_start = now();
  stripe.subs.sub_1.items.data[0].current_period_end = now() + 31 * DAY;
  await hook({ type: 'invoice.payment_failed', data: { object: { subscription: 'sub_1' } } });
  s = await call('GET', '/v1/subscription', undefined, token);
  assert.equal(s.body.plan, 'free');
  assert.ok(paidUntil <= now());

  // Stripe finit par résilier : reste gratuit, « Gérer le paiement » toujours possible.
  stripe.subs.sub_1.status = 'canceled';
  stripe.subs.sub_1.ended_at = now();
  await hook({ type: 'customer.subscription.deleted', data: { object: { id: 'sub_1' } } });
  s = await call('GET', '/v1/subscription', undefined, token);
  assert.deepEqual([s.body.plan, s.body.billing], ['free', true]);
  // Nouvel abonnement possible ensuite, avec le même client Stripe.
  assert.equal((await call('POST', '/v1/billing/checkout', { plan: 'pro' }, token)).status, 200);
  assert.equal(stripe.calls.at(-1)!.params.get('customer'), 'cus_1');
});

test('webhook : signature, ancienneté et événements sans rapport', async () => {
  const { hook, register, stripe, now, call } = setup();
  const { token, id } = await register();
  stripe.newSub('sub_9', id, 'price_net');
  const ev = { type: 'customer.subscription.updated', data: { object: { id: 'sub_9' } } };
  assert.equal(await hook(ev, await sign(JSON.stringify(ev), now(), 'whsec_autre')), 400);
  assert.equal(await hook(ev, await sign(JSON.stringify(ev), now() - 600)), 400);
  assert.equal(await hook(ev, 'pas une signature'), 400);
  assert.equal((await call('GET', '/v1/subscription', undefined, token)).body.status, 'trial', 'rien appliqué');
  assert.equal(await hook({ type: 'customer.created', data: { object: { id: 'cus_1' } } }), 200);
  // Abonnement d'un compte inconnu, ou à un prix qui n'est pas une offre Vigix : ignoré.
  stripe.newSub('sub_x', 'compte-inconnu', 'price_net');
  assert.equal(await hook({ type: 'customer.subscription.created', data: { object: { id: 'sub_x' } } }), 200);
  stripe.newSub('sub_y', id, 'price_autre');
  assert.equal(await hook({ type: 'customer.subscription.created', data: { object: { id: 'sub_y' } } }), 200);
  assert.equal((await call('GET', '/v1/subscription', undefined, token)).body.status, 'trial');
  assert.equal(await hook(ev), 200);
  assert.equal((await call('GET', '/v1/subscription', undefined, token)).body.plan, 'pro');
});

test('pages de retour et paiement absent', async () => {
  const { call } = setup();
  const ok = await call('GET', '/paiement/ok');
  assert.equal(ok.status, 200);
  assert.match(ok.body, /Paiement reçu/);
  assert.equal(subscriptionOf({ type: 'invoice.paid', data: { object: { subscription: { id: 'sub_3' } } } }), 'sub_3');
  assert.equal(await verifyWebhook('{}', 't=abc,v1=00', WHSEC, 0), false);
});

test("nombre d'agents payé, mensuel ou annuel, modifiable au prorata", async () => {
  const { call, hook, register, stripe } = setup();
  const { token, id } = await register();
  assert.equal((await call('POST', '/v1/billing/checkout', { plan: 'enterprise', agents: 9 }, token)).status, 400, 'moins que les 10 compris');
  await call('POST', '/v1/billing/checkout', { plan: 'enterprise', agents: 25, period: 'year' }, token);
  let p = stripe.calls.at(-1)!.params;
  assert.deepEqual([p.get('line_items[0][price]'), p.get('line_items[0][quantity]')], ['price_ent_y', '25']);
  await call('POST', '/v1/billing/checkout', { plan: 'pro' }, token);
  p = stripe.calls.at(-1)!.params;
  assert.deepEqual([p.get('line_items[0][price]'), p.get('line_items[0][quantity]')], ['price_net', '5']);

  const sub = stripe.newSub('sub_e', id, 'price_ent_y');
  sub.items.data[0].quantity = 25;
  sub.items.data[0].id = 'si_1';
  await hook({ type: 'checkout.session.completed', data: { object: { subscription: 'sub_e' } } });
  let s = await call('GET', '/v1/subscription', undefined, token);
  assert.deepEqual([s.body.plan, s.body.agents, s.body.monthly_eur], ['enterprise', 25, 59]);

  // 30 agents : quantité changée chez Stripe, au prorata.
  stripe.subs.sub_e.items.data[0].quantity = 30; // ce que Stripe renverra après la mise à jour
  s = await call('POST', '/v1/billing/agents', { agents: 30 }, token);
  const up = stripe.calls.findLast((x) => x.method === 'POST' && x.path === 'subscriptions/sub_e')!.params;
  assert.deepEqual([up.get('items[0][id]'), up.get('items[0][quantity]'), up.get('proration_behavior')], ['si_1', '30', 'always_invoice']);
  assert.equal(s.body.agents, 30);
});

test('litige, remboursement complet et alerte de fraude : abonnement arrêté tout de suite', async () => {
  for (const event of [
    { type: 'charge.dispute.created', data: { object: { charge: 'ch_1' } } },
    { type: 'radar.early_fraud_warning.created', data: { object: { charge: 'ch_1' } } },
    { type: 'charge.refunded', data: { object: { id: 'ch_1', customer: 'cus_1', refunded: true } } },
  ]) {
    const { call, hook, register, stripe } = setup();
    const { token, id } = await register();
    stripe.newSub('sub_1', id, 'price_net');
    await hook({ type: 'checkout.session.completed', data: { object: { subscription: 'sub_1' } } });
    assert.equal((await call('GET', '/v1/subscription', undefined, token)).body.plan, 'pro');

    // Remboursement partiel : rien ne change.
    await hook({ type: 'charge.refunded', data: { object: { id: 'ch_0', customer: 'cus_1', refunded: false } } });
    assert.equal(stripe.calls.some((x) => x.method === 'DELETE'), false);

    assert.equal(await hook(event), 200);
    assert.ok(stripe.calls.some((x) => x.method === 'DELETE' && x.path === 'subscriptions/sub_1'), event.type);
    const s = await call('GET', '/v1/subscription', undefined, token);
    assert.equal(s.body.plan, 'free', event.type);
  }
});
