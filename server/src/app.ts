// Logique HTTP du serveur de comptes, indépendante de Cloudflare (testable sous Node).
import { b64url, checkSecret, escrowOpen, escrowSeal, fromB64, hashSecret, randomCode, randomToken, sha256, same, signLicense } from './crypto.ts';
import type { DB } from './db.ts';
import { DAY, MAX_AGENTS, MAX_SITES, PAID_PLANS, PERIOD, PLANS, TRIAL, TRIAL_PLAN, YEAR_MONTHS, agentsOf, isPaidPlan, isPeriod, paidPlan, priceEur, type PaidPlan, type Plan } from './plans.ts';
import { riskEvent, stripeApi, subscriptionOf, syncSubscription, verifyWebhook, type StripeConfig } from './stripe.ts';

export interface Deps {
  db: DB;
  signingKey: () => Promise<CryptoKey>;
  sendCode: ((email: string, code: string) => Promise<void>) | null; // null : pas d'envoi d'e-mails
  devMode: boolean; // sans envoi d'e-mails, renvoie le code de réinitialisation dans la réponse
  adminToken?: string; // active /v1/admin/* (en attendant le prestataire de paiement)
  escrowKey?: string; // ESCROW_KEY : garde une copie chiffrée de la clé de chaque coffre
  stripe?: StripeConfig; // paiement ; absent : abonnement activé à la main (admin)
  now?: () => number; // millisecondes
}

const SESSION_TTL = 90 * DAY;
const LICENSE_TTL = 31 * DAY;
const CODE_TTL = 15 * 60;
const DEFAULT_KDF = 300_000;
const EMAIL_RE = /^[^\s@]{1,64}@[^\s@]{1,190}\.[^\s@]{2,}$/;
const MAX_VAULT = 256 * 1024;

class HttpError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json', 'access-control-allow-origin': '*' },
  });

interface Account {
  id: string;
  email: string;
  auth_hash: string;
  kdf_iter: number;
  trial_used: number;
  escrow: string | null;
  stripe_customer?: string | null;
}
interface Sub {
  plan: string;
  trial: number;
  period_start: number;
  period_end: number;
  auto_renew: number;
  provider?: string | null;
  provider_ref?: string | null;
  sites?: number;
}

export async function handle(req: Request, d: Deps): Promise<Response> {
  if (req.method === 'OPTIONS') {
    return new Response(null, {
      status: 204,
      headers: {
        'access-control-allow-origin': '*',
        'access-control-allow-methods': 'GET, POST, PUT, DELETE, OPTIONS',
        'access-control-allow-headers': 'authorization, content-type',
      },
    });
  }
  try {
    return await route(req, d);
  } catch (e) {
    if (e instanceof HttpError) return json(e.status, { error: e.message });
    throw e;
  }
}

async function route(req: Request, d: Deps): Promise<Response> {
  const now = Math.floor((d.now?.() ?? Date.now()) / 1000);
  const db = d.db;
  const path = new URL(req.url).pathname;
  const ip = req.headers.get('cf-connecting-ip') ?? 'local';
  if (req.method === 'POST' && path === '/v1/stripe/webhook') return stripeWebhook(req, d, now);
  if (req.method === 'GET' && path.startsWith('/paiement/')) return paymentPage(path);
  const b = req.method === 'GET' ? {} : await body(req);

  const limit = async (key: string, window: number, max: number, msg: string) => {
    const r = await db.prepare('SELECT COUNT(*) AS n FROM hits WHERE key = ? AND at >= ?').bind(key, now - window).first<{ n: number }>();
    if ((r?.n ?? 0) >= max) throw new HttpError(429, msg);
    await db.prepare('INSERT INTO hits (key, at) VALUES (?, ?)').bind(key, now).run();
    if (Math.random() < 0.02) await db.prepare('DELETE FROM hits WHERE at < ?').bind(now - DAY).run();
  };
  const accountByEmail = (email: string) => db.prepare('SELECT * FROM accounts WHERE email = ?').bind(email).first<Account>();
  const newSession = async (accountId: string) => {
    const token = randomToken();
    await db.prepare('INSERT INTO sessions (hash, account_id, expires) VALUES (?, ?, ?)').bind(await sha256(token), accountId, now + SESSION_TTL).run();
    return token;
  };
  /** Compte de la session (ou, si siteKey, d'une clé de site). */
  const authed = async (siteKey = false): Promise<Account> => {
    const h = req.headers.get('authorization') ?? '';
    const tok = h.startsWith('Bearer ') ? h.slice(7).trim() : '';
    if (tok) {
      const hash = await sha256(tok);
      const s = await db.prepare('SELECT account_id, expires FROM sessions WHERE hash = ?').bind(hash).first<{ account_id: string; expires: number }>();
      let id = s && s.expires >= now ? s.account_id : null;
      if (!id && siteKey) id = (await db.prepare('SELECT account_id FROM site_keys WHERE hash = ?').bind(hash).first<{ account_id: string }>())?.account_id ?? null;
      if (id) {
        const a = await db.prepare('SELECT * FROM accounts WHERE id = ?').bind(id).first<Account>();
        if (a) return a;
      }
    }
    throw new HttpError(401, 'Session expirée. Reconnecte-toi.');
  };
  const sub = (id: string) => db.prepare('SELECT * FROM subscriptions WHERE account_id = ?').bind(id).first<Sub>();

  switch (`${req.method} ${path}`) {
    case 'GET /v1/health':
      return json(200, { ok: true, email: d.sendCode ? 'on' : d.devMode ? 'test' : 'off', escrow: !!d.escrowKey });

    case 'POST /v1/auth/prelogin': {
      // Itérations côté appli ; valeur par défaut pour une adresse inconnue (rien n'est révélé).
      const a = await accountByEmail(email(b.email));
      return json(200, { kdf_iter: a?.kdf_iter ?? DEFAULT_KDF });
    }

    case 'POST /v1/auth/register': {
      const mail = email(b.email);
      const auth = secret(b.auth_hash);
      const wrapped = str(b.wrapped_key, 512, 'Clé du coffre invalide.');
      const kdf = kdfIter(b.kdf_iter);
      await limit(`register:${ip}`, 3600, 5, 'Trop de créations de compte. Réessaie dans une heure.');
      if (await accountByEmail(mail)) throw new HttpError(409, 'Un compte existe déjà avec cette adresse.');
      const id = randomToken(12);
      await db
        .prepare('INSERT INTO accounts (id, email, auth_hash, kdf_iter, trial_used, created) VALUES (?, ?, ?, ?, 1, ?)')
        .bind(id, mail, await hashSecret(auth), kdf, new Date(now * 1000).toISOString())
        .run();
      await db.prepare('INSERT INTO vaults (account_id, version, wrapped_key, data, updated) VALUES (?, 1, ?, \'\', ?)').bind(id, wrapped, now).run();
      if (d.escrowKey && b.vault_key) {
        await db.prepare('UPDATE accounts SET escrow = ? WHERE id = ?').bind(await escrowSeal(d.escrowKey, id, vaultKey(b.vault_key)), id).run();
      }
      // Essai de 15 jours, sans renouvellement : ensuite, offre gratuite sauf souscription.
      await db
        .prepare('INSERT INTO subscriptions (account_id, plan, trial, period_start, period_end, auto_renew, sites) VALUES (?, ?, 1, ?, ?, 0, ?)')
        .bind(id, TRIAL_PLAN, now, now + TRIAL, PLANS[TRIAL_PLAN].included)
        .run();
      return json(200, { token: await newSession(id), email: mail, wrapped_key: wrapped, vault_version: 1, escrow: !!(d.escrowKey && b.vault_key) });
    }

    case 'POST /v1/auth/login': {
      const mail = email(b.email);
      const auth = secret(b.auth_hash);
      await limit(`login:${mail}`, 900, 10, 'Trop de tentatives. Réessaie dans 15 minutes.');
      await limit(`loginip:${ip}`, 900, 50, 'Trop de tentatives. Réessaie dans 15 minutes.');
      const a = await accountByEmail(mail);
      if (!a || !(await checkSecret(auth, a.auth_hash))) throw new HttpError(401, 'Adresse ou mot de passe incorrect.');
      const v = await db.prepare('SELECT version, wrapped_key FROM vaults WHERE account_id = ?').bind(a.id).first<{ version: number; wrapped_key: string }>();
      return json(200, { token: await newSession(a.id), email: a.email, wrapped_key: v?.wrapped_key, vault_version: v?.version, escrow: !d.escrowKey || !!a.escrow });
    }

    case 'POST /v1/vault/escrow': {
      // Copie de récupération de la clé du coffre (comptes créés avant, ou après une réinitialisation).
      const a = await authed();
      if (!d.escrowKey) throw new HttpError(404, 'Introuvable.');
      await db.prepare('UPDATE accounts SET escrow = ? WHERE id = ?').bind(await escrowSeal(d.escrowKey, a.id, vaultKey(b.vault_key)), a.id).run();
      return json(200, { ok: true });
    }

    case 'POST /v1/auth/logout': {
      const h = req.headers.get('authorization') ?? '';
      if (h.startsWith('Bearer ')) await db.prepare('DELETE FROM sessions WHERE hash = ?').bind(await sha256(h.slice(7).trim())).run();
      return json(200, { ok: true });
    }

    case 'POST /v1/auth/password': {
      // Changement de mot de passe : la clé du coffre est rechiffrée par l'appli, le contenu reste.
      const a = await authed();
      if (!(await checkSecret(secret(b.old_auth_hash), a.auth_hash))) throw new HttpError(403, 'Mot de passe actuel incorrect.');
      await db
        .prepare('UPDATE accounts SET auth_hash = ?, kdf_iter = ? WHERE id = ?')
        .bind(await hashSecret(secret(b.auth_hash)), kdfIter(b.kdf_iter), a.id)
        .run();
      await db.prepare('UPDATE vaults SET wrapped_key = ? WHERE account_id = ?').bind(str(b.wrapped_key, 512, 'Clé du coffre invalide.'), a.id).run();
      return json(200, { ok: true });
    }

    case 'POST /v1/auth/reset/start': {
      const mail = email(b.email);
      await limit(`reset:${mail}`, 3600, 5, 'Trop de demandes. Réessaie dans une heure.');
      if (!d.sendCode && !d.devMode) throw new HttpError(503, "La réinitialisation par e-mail n'est pas encore disponible.");
      if (!(await accountByEmail(mail))) return json(200, { sent: !!d.sendCode }); // rien n'est révélé
      const code = randomCode();
      await db
        .prepare('INSERT OR REPLACE INTO codes (email, hash, expires, attempts) VALUES (?, ?, ?, 0)')
        .bind(mail, await sha256(`${mail}:${code}`), now + CODE_TTL)
        .run();
      if (d.sendCode) {
        await d.sendCode(mail, code);
        return json(200, { sent: true });
      }
      return json(200, { sent: false, test_code: code });
    }

    case 'POST /v1/auth/reset/verify': {
      // Code reçu par e-mail : ouvre une réinitialisation de 15 min. Si l'adresse est
      // vraiment prouvée (e-mail envoyé, pas le mode test) et qu'une copie existe,
      // la clé du coffre est rendue : les sites sont conservés.
      const mail = email(b.email);
      const c = await db.prepare('SELECT hash, expires, attempts FROM codes WHERE email = ?').bind(mail).first<{ hash: string; expires: number; attempts: number }>();
      if (!c || c.expires < now || c.attempts >= 5) throw new HttpError(400, 'Code expiré. Demande un nouveau code.');
      if (!same(c.hash, await sha256(`${mail}:${String(b.code ?? '').trim()}`))) {
        await db.prepare('UPDATE codes SET attempts = attempts + 1 WHERE email = ?').bind(mail).run();
        throw new HttpError(400, 'Code incorrect.');
      }
      const a = await accountByEmail(mail);
      if (!a) throw new HttpError(400, 'Code expiré. Demande un nouveau code.');
      await db.prepare('DELETE FROM codes WHERE email = ?').bind(mail).run();
      const tok = randomToken();
      await db.prepare('INSERT INTO resets (hash, account_id, expires) VALUES (?, ?, ?)').bind(await sha256(tok), a.id, now + CODE_TTL).run();
      let vault: string | null = null;
      if (a.escrow && d.escrowKey && d.sendCode) {
        try {
          vault = b64url(await escrowOpen(d.escrowKey, a.id, a.escrow));
        } catch {
          vault = null;
        }
      }
      return json(200, { reset_token: tok, vault_key: vault, keeps_sites: vault !== null });
    }

    case 'POST /v1/auth/reset/finish': {
      // Nouveau mot de passe. keep : la clé du coffre a été rendue et rechiffrée par
      // l'appli, le contenu reste ; sinon le coffre repart de zéro.
      const r = await db.prepare('SELECT account_id, expires FROM resets WHERE hash = ?').bind(await sha256(str(b.reset_token, 200, 'Requête invalide.'))).first<{ account_id: string; expires: number }>();
      if (!r || r.expires < now) throw new HttpError(400, 'Réinitialisation expirée. Recommence.');
      const a = await db.prepare('SELECT * FROM accounts WHERE id = ?').bind(r.account_id).first<Account>();
      if (!a) throw new HttpError(400, 'Réinitialisation expirée. Recommence.');
      await db.prepare('DELETE FROM resets WHERE account_id = ?').bind(a.id).run();
      const keep = b.keep === true && !!a.escrow && !!d.escrowKey && !!d.sendCode;
      await db.prepare('UPDATE accounts SET auth_hash = ?, kdf_iter = ? WHERE id = ?').bind(await hashSecret(secret(b.auth_hash)), kdfIter(b.kdf_iter), a.id).run();
      const wrapped = str(b.wrapped_key, 512, 'Clé du coffre invalide.');
      if (keep) {
        await db.prepare('UPDATE vaults SET wrapped_key = ? WHERE account_id = ?').bind(wrapped, a.id).run();
      } else {
        await db.prepare("UPDATE vaults SET wrapped_key = ?, data = '', version = version + 1, updated = ? WHERE account_id = ?").bind(wrapped, now, a.id).run();
        await db.prepare('UPDATE accounts SET escrow = NULL WHERE id = ?').bind(a.id).run(); // l'appli renverra la nouvelle
      }
      await db.prepare('DELETE FROM sessions WHERE account_id = ?').bind(a.id).run();
      const v = await db.prepare('SELECT version FROM vaults WHERE account_id = ?').bind(a.id).first<{ version: number }>();
      return json(200, { token: await newSession(a.id), email: a.email, wrapped_key: wrapped, vault_version: v?.version, kept: keep, escrow: keep || !d.escrowKey });
    }

    case 'GET /v1/vault': {
      const a = await authed();
      const v = await db.prepare('SELECT version, wrapped_key, data FROM vaults WHERE account_id = ?').bind(a.id).first();
      return json(200, v);
    }

    case 'PUT /v1/vault': {
      // Écriture conditionnelle : refusée si une autre appli a écrit entre-temps (l'appli fusionne et réessaie).
      const a = await authed();
      const data = str(b.data, MAX_VAULT, 'Coffre trop volumineux.');
      const base = Number(b.base_version);
      const r = await db
        .prepare('UPDATE vaults SET data = ?, version = version + 1, updated = ? WHERE account_id = ? AND version = ?')
        .bind(data, now, a.id, base)
        .run();
      const v = await db.prepare('SELECT version, data FROM vaults WHERE account_id = ?').bind(a.id).first<{ version: number; data: string }>();
      if (r.meta.changes === 0) return json(409, { error: 'Coffre modifié ailleurs.', ...v });
      return json(200, { version: v?.version });
    }

    case 'GET /v1/subscription':
      return json(200, view(await sub((await authed()).id), now));

    case 'GET /v1/plans':
      return json(200, {
        payment: !!d.stripe,
        year_months: YEAR_MONTHS,
        free: { included: PLANS.free.included },
        plans: PAID_PLANS.map((p) => ({
          plan: p,
          price_eur: PLANS[p].priceEur,
          included: PLANS[p].included,
          extra_eur: PLANS[p].extraEur,
          multi_site: PLANS[p].multiSite,
          max_agents: MAX_AGENTS,
          features: PLANS[p].features,
          available: !!d.stripe?.prices[`${p}_month`],
          available_year: !!d.stripe?.prices[`${p}_year`],
        })),
      });

    case 'POST /v1/subscription/cancel':
    case 'POST /v1/subscription/resume': {
      const a = await authed();
      const s = await sub(a.id);
      if (!s || s.trial || s.period_end <= now) throw new HttpError(400, "Aucun abonnement en cours.");
      const resume = path.endsWith('resume');
      if (s.provider === 'stripe' && s.provider_ref && d.stripe) {
        // Prélèvements arrêtés (ou repris) chez Stripe ; l'offre reste active jusqu'à la fin de la période.
        await stripeApi(d.stripe, 'POST', `subscriptions/${encodeURIComponent(s.provider_ref)}`, { cancel_at_period_end: resume ? 'false' : 'true' });
        await syncSubscription(d.stripe, db, s.provider_ref, now);
      } else {
        await db.prepare('UPDATE subscriptions SET auto_renew = ? WHERE account_id = ?').bind(resume ? 1 : 0, a.id).run();
      }
      return json(200, view(await sub(a.id), now));
    }

    case 'POST /v1/billing/checkout': {
      const a = await authed();
      if (!d.stripe) throw new HttpError(503, 'Le paiement en ligne n\'est pas encore ouvert.');
      const plan = String(b.plan);
      const period = isPeriod(b.period) ? b.period : 'month';
      const price = isPaidPlan(plan) ? d.stripe.prices[`${plan}_${period}`] : undefined;
      if (!isPaidPlan(plan) || !price) throw new HttpError(400, 'Offre inconnue.');
      const s = await sub(a.id);
      if (s?.provider === 'stripe' && s.auto_renew && s.period_end > now) {
        throw new HttpError(409, 'Tu as déjà un abonnement : change d\'offre ou de carte depuis « Gérer le paiement ».');
      }
      const agents = agentCount(plan, b.agents);
      await limit(`checkout:${a.id}`, 3600, 20, 'Trop de tentatives, réessaie plus tard.');
      const origin = new URL(req.url).origin;
      const session = await stripeApi(d.stripe, 'POST', 'checkout/sessions', {
        mode: 'subscription',
        'line_items[0][price]': price,
        'line_items[0][quantity]': String(agents),
        client_reference_id: a.id,
        'subscription_data[metadata][account_id]': a.id,
        'metadata[account_id]': a.id,
        ...(a.stripe_customer
          ? { customer: a.stripe_customer, 'customer_update[name]': 'auto', 'customer_update[address]': 'auto' }
          : { customer_email: a.email }),
        // Entreprises : raison sociale et numéro de TVA sur la facture.
        'tax_id_collection[enabled]': 'true',
        allow_promotion_codes: 'true',
        locale: 'fr',
        success_url: `${origin}/paiement/ok`,
        cancel_url: `${origin}/paiement/annule`,
      });
      return json(200, { url: session.url });
    }

    case 'POST /v1/billing/agents': {
      // Nombre d'agents de l'abonnement, facturé au prorata dès maintenant.
      const a = await authed();
      const s = await sub(a.id);
      const plan = s ? paidPlan(s.plan) : null;
      if (!s || !plan || s.trial || s.period_end <= now) throw new HttpError(400, 'Aucun abonnement en cours.');
      const agents = agentCount(plan, b.agents);
      if (s.provider === 'stripe' && s.provider_ref && d.stripe) {
        const cur = await stripeApi(d.stripe, 'GET', `subscriptions/${encodeURIComponent(s.provider_ref)}`);
        const item = cur.items?.data?.[0]?.id;
        if (!item) throw new HttpError(500, 'Abonnement Stripe illisible.');
        await stripeApi(d.stripe, 'POST', `subscriptions/${encodeURIComponent(s.provider_ref)}`, {
          'items[0][id]': String(item),
          'items[0][quantity]': String(agents),
          proration_behavior: 'always_invoice',
        });
        await syncSubscription(d.stripe, db, s.provider_ref, now);
      } else {
        await db.prepare('UPDATE subscriptions SET sites = ? WHERE account_id = ?').bind(agents, a.id).run();
      }
      return json(200, view(await sub(a.id), now));
    }

    case 'POST /v1/billing/portal': {
      const a = await authed();
      if (!d.stripe || !a.stripe_customer) throw new HttpError(400, 'Aucun paiement enregistré pour ce compte.');
      const p = await stripeApi(d.stripe, 'POST', 'billing_portal/sessions', {
        customer: a.stripe_customer,
        locale: 'fr',
        return_url: `${new URL(req.url).origin}/paiement/retour`,
      });
      return json(200, { url: p.url });
    }

    case 'GET /v1/license': {
      // Session de l'appli (?site=…), ou clé de site (l'agent renouvelle seul sa licence).
      const a = await authed(true);
      const tok = (req.headers.get('authorization') ?? '').slice(7).trim();
      const byKey = await db.prepare('SELECT site FROM site_keys WHERE hash = ?').bind(await sha256(tok)).first<{ site: string }>();
      const site = byKey?.site ?? new URL(req.url).searchParams.get('site') ?? '';
      const v = view(await sub(a.id), now);
      // Agents attribués à ce site ; aucun (ou site non précisé) : licence gratuite.
      const given = site === '' || v.plan === 'free' ? 0 : ((await allocation(db, a.id, v, site)).get(site) ?? 0);
      const plan: Plan = given > 0 ? v.plan : 'free';
      const info = {
        v: 2,
        account_id: a.id,
        email: a.email,
        site,
        plan,
        trial: given > 0 && v.trial,
        renews: given > 0 && v.auto_renew,
        max_hosts: given > 0 ? given : PLANS.free.included,
        features: PLANS[plan].features,
        issued: now,
        expires: plan === 'free' ? now + LICENSE_TTL : Math.min(v.period_end, now + LICENSE_TTL),
      };
      return json(200, { license: await signLicense(await d.signingKey(), info), ...info, covered: given > 0 });
    }

    case 'POST /v1/sites/key': {
      // Une clé par site : redemandée (autre appareil, réappairage), elle remplace la précédente.
      const a = await authed();
      const site = str(b.site, 100, 'Site invalide.');
      const n = await db.prepare('SELECT COUNT(*) AS n FROM site_keys WHERE account_id = ?').bind(a.id).first<{ n: number }>();
      const exists = await db.prepare('SELECT 1 AS x FROM site_keys WHERE account_id = ? AND site = ?').bind(a.id, site).first();
      if (!exists && (n?.n ?? 0) >= MAX_SITES) throw new HttpError(400, 'Trop de sites sur ce compte.');
      const key = randomToken();
      const label = str(b.label ?? 'site', 100, 'Nom invalide.');
      if (exists) {
        await db.prepare('UPDATE site_keys SET hash = ?, label = ? WHERE account_id = ? AND site = ?').bind(await sha256(key), label, a.id, site).run();
      } else {
        await db.prepare('INSERT INTO site_keys (hash, account_id, site, label, covered, created) VALUES (?, ?, ?, ?, 0, ?)').bind(await sha256(key), a.id, site, label, now).run();
      }
      return json(200, { key });
    }

    case 'GET /v1/sites': {
      const a = await authed();
      return json(200, await sitesView(db, a.id, view(await sub(a.id), now)));
    }

    case 'POST /v1/sites/agents':
    case 'POST /v1/sites/cover': {
      // Répartir la réserve d'agents entre les sites (Entreprise), ou choisir le site couvert (Pro).
      // « cover » : ancien nom (covered: true → ce qui reste de la réserve, false → rien).
      const a = await authed();
      const site = str(b.site, 100, 'Site invalide.');
      const v = view(await sub(a.id), now);
      const row = await db.prepare('SELECT covered FROM site_keys WHERE account_id = ? AND site = ?').bind(a.id, site).first<{ covered: number }>();
      if (!row) throw new HttpError(404, 'Site inconnu : transmets-lui d\'abord la licence.');
      if (v.plan === 'free' || v.agents === 0) throw new HttpError(409, 'Aucun abonnement en cours.');
      const cur = await allocation(db, a.id, v, '');
      const others = [...cur].filter(([k]) => k !== site).reduce((n, [, x]) => n + x, 0);
      let want: number;
      if (path.endsWith('/cover')) want = b.covered === true ? (PLANS[v.plan].multiSite ? v.agents - others : v.agents) : 0;
      else {
        want = Number(b.agents);
        if (!Number.isInteger(want) || want < 0 || want > v.agents) throw new HttpError(400, `Nombre d'agents invalide (0 à ${v.agents}).`);
      }
      if (!PLANS[v.plan].multiSite) {
        // Pro : un seul site, qui prend toute la réserve.
        if (want > 0) {
          await db.prepare('UPDATE site_keys SET covered = 0 WHERE account_id = ?').bind(a.id).run();
          want = v.agents;
        }
      } else if (want + others > v.agents) {
        const free = v.agents - others;
        throw new HttpError(409, free > 0
          ? `Il reste ${free} agent${free > 1 ? 's' : ''} à répartir : réduis un autre site, ou ajoute des agents à l'abonnement.`
          : 'Toute la réserve d\'agents est répartie : réduis un autre site, ou ajoute des agents à l\'abonnement.');
      }
      await db.prepare('UPDATE site_keys SET covered = ? WHERE account_id = ? AND site = ?').bind(want, a.id, site).run();
      return json(200, await sitesView(db, a.id, v));
    }

    case 'POST /v1/sites/remove': {
      // Site retiré de l'appli : sa clé ne sert plus, ses agents reviennent dans la réserve.
      const a = await authed();
      await db.prepare('DELETE FROM site_keys WHERE account_id = ? AND site = ?').bind(a.id, str(b.site, 100, 'Site invalide.')).run();
      return json(200, await sitesView(db, a.id, view(await sub(a.id), now)));
    }

    case 'DELETE /v1/account': {
      const a = await authed();
      if (!(await checkSecret(secret(b.auth_hash), a.auth_hash))) throw new HttpError(403, 'Mot de passe incorrect.');
      for (const t of ['sessions', 'site_keys', 'vaults', 'subscriptions', 'resets']) await db.prepare(`DELETE FROM ${t} WHERE account_id = ?`).bind(a.id).run();
      await db.prepare('DELETE FROM accounts WHERE id = ?').bind(a.id).run();
      return json(200, { ok: true });
    }

    case 'POST /v1/admin/subscribe': {
      // Paiement reçu (manuel, sans Stripe) : 31 jours de plus, renouvellement actif.
      if (!d.adminToken || !same(req.headers.get('authorization') ?? '', `Bearer ${d.adminToken}`)) throw new HttpError(404, 'Introuvable.');
      const a = await accountByEmail(email(b.email));
      if (!a) throw new HttpError(404, 'Compte introuvable.');
      const plan = String(b.plan);
      if (!isPaidPlan(plan)) throw new HttpError(400, 'Offre inconnue (pro ou enterprise).');
      await extend(db, a.id, plan, now, agentCount(plan, b.agents ?? PLANS[plan].included));
      return json(200, view(await sub(a.id), now));
    }
  }
  throw new HttpError(404, 'Introuvable.');
}

/**
 * Ajoute une période payée de 31 jours. Même offre déjà en cours : la période
 * s'ajoute à la fin de la précédente ; sinon (essai, autre offre, échue) elle part d'aujourd'hui.
 */
export async function extend(db: DB, accountId: string, plan: PaidPlan, now: number, agents = PLANS[plan].included) {
  const s = await db.prepare('SELECT * FROM subscriptions WHERE account_id = ?').bind(accountId).first<Sub>();
  const chain = s && !s.trial && paidPlan(s.plan) === plan && s.period_end > now;
  const start = chain ? s.period_start : now;
  const end = chain ? s.period_end + PERIOD : now + PERIOD;
  await db
    .prepare('INSERT OR REPLACE INTO subscriptions (account_id, plan, trial, period_start, period_end, auto_renew, sites) VALUES (?, ?, 0, ?, ?, 1, ?)')
    .bind(accountId, plan, start, end, agentsOf(plan, agents))
    .run();
}

/** Abonnement tel que l'appli l'affiche (offre gratuite une fois la période passée). */
function view(s: Sub | null, now: number) {
  const billing = s?.provider === 'stripe'; // « Gérer le paiement » disponible
  const plan = s ? paidPlan(s.plan) : null;
  if (!s || !plan || s.period_end <= now) {
    return { plan: 'free' as Plan, status: 'free', trial: false, auto_renew: false, period_end: 0, billing, agents: 0, monthly_eur: 0 };
  }
  const status = s.trial ? 'trial' : s.auto_renew ? 'active' : 'canceled';
  const agents = agentsOf(plan, s.sites ?? 0); // colonne « sites » : agents achetés
  return { plan: plan as Plan, status, trial: !!s.trial, auto_renew: !!s.auto_renew, period_end: s.period_end, billing, agents, monthly_eur: priceEur(plan, agents) };
}

/**
 * Agents attribués à chaque site (colonne site_keys.covered). Pro : un seul site prend
 * toute la réserve. Entreprise : les attributions, dans l'ordre des sites, sans dépasser
 * la réserve (si elle a baissé, les derniers sites perdent des agents). Un site qui
 * demande sa licence et n'a rien reçoit ce qui reste, si la réserve n'est pas encore entamée
 * (Pro) ou s'il en reste (Entreprise).
 */
async function allocation(db: DB, accountId: string, v: ReturnType<typeof view>, want: string): Promise<Map<string, number>> {
  const rows = (await db.prepare('SELECT site, covered FROM site_keys WHERE account_id = ? ORDER BY created, site').bind(accountId).all<{ site: string; covered: number }>()).results ?? [];
  const out = new Map<string, number>();
  if (v.plan === 'free' || v.agents === 0) return out;
  const set = async (site: string, n: number) => {
    await db.prepare('UPDATE site_keys SET covered = ? WHERE account_id = ? AND site = ?').bind(n, accountId, site).run();
  };
  if (!PLANS[v.plan].multiSite) {
    let chosen = rows.find((r) => r.covered > 0)?.site;
    if (!chosen && want && rows.some((r) => r.site === want)) chosen = want;
    if (chosen) {
      out.set(chosen, v.agents);
      if (rows.find((r) => r.site === chosen)?.covered !== v.agents) await set(chosen, v.agents);
    }
    return out;
  }
  let left = v.agents;
  for (const r of rows) {
    if (r.covered <= 0) continue;
    const n = Math.min(r.covered, left);
    if (n > 0) out.set(r.site, n);
    left -= n;
  }
  if (want && !out.has(want) && left > 0 && rows.some((r) => r.site === want)) {
    out.set(want, left);
    await set(want, left);
  }
  return out;
}

async function sitesView(db: DB, accountId: string, v: ReturnType<typeof view>) {
  const alloc = await allocation(db, accountId, v, '');
  const rows = await db.prepare('SELECT site, label FROM site_keys WHERE account_id = ? ORDER BY created, site').bind(accountId).all<{ site: string; label: string }>();
  const given = [...alloc.values()].reduce((a, b) => a + b, 0);
  return {
    plan: v.plan,
    multi_site: PLANS[v.plan].multiSite,
    agents: v.agents, // réserve achetée
    given, // déjà répartis
    free_agents: PLANS.free.included, // agents d'un site sans attribution
    sites: (rows.results ?? []).map((r) => ({ site: r.site, label: r.label, agents: alloc.get(r.site) ?? 0, covered: alloc.has(r.site) })),
  };
}

function agentCount(plan: PaidPlan, v: unknown): number {
  const n = v === undefined || v === null ? PLANS[plan].included : Number(v);
  if (!Number.isInteger(n) || n < PLANS[plan].included || n > MAX_AGENTS) {
    throw new HttpError(400, `Nombre d'agents invalide (${PLANS[plan].included} à ${MAX_AGENTS}).`);
  }
  return n;
}

/** Événements Stripe : paiement, renouvellement, résiliation, changement d'offre. */
async function stripeWebhook(req: Request, d: Deps, now: number): Promise<Response> {
  if (!d.stripe) return json(404, { error: 'Introuvable.' });
  const raw = await req.text();
  if (!(await verifyWebhook(raw, req.headers.get('stripe-signature') ?? '', d.stripe.webhookSecret, now))) {
    return json(400, { error: 'Signature invalide.' });
  }
  let event: any;
  try {
    event = JSON.parse(raw);
  } catch {
    return json(400, { error: 'Événement illisible.' });
  }
  // Litige, remboursement complet ou alerte de fraude : l'abonnement s'arrête tout de suite.
  const subId = (await riskEvent(d.stripe, d.db, event)) ?? subscriptionOf(event);
  if (subId) await syncSubscription(d.stripe, d.db, subId, now); // une erreur : Stripe renverra l'événement
  return json(200, { received: true });
}

/** Pages de retour après la page de paiement Stripe (ouverte dans le navigateur). */
function paymentPage(path: string): Response {
  const [title, text] =
    path === '/paiement/ok'
      ? ['Paiement reçu', 'Merci ! Ton abonnement est actif. Retourne dans l\'appli Vigix : tes sites passent sur la nouvelle offre dans la minute.']
      : path === '/paiement/annule'
        ? ['Paiement annulé', 'Rien n\'a été prélevé. Tu peux fermer cette page et retourner dans l\'appli Vigix.']
        : ['C\'est noté', 'Tu peux fermer cette page et retourner dans l\'appli Vigix.'];
  const html = `<!doctype html><html lang="fr"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Vigix · ${title}</title>
<body style="margin:0;min-height:100vh;display:grid;place-items:center;background:#0F0E13;color:#EEEDF2;font:16px system-ui,sans-serif">
<main style="max-width:420px;padding:32px;text-align:center"><div style="font-size:44px;color:#8B7CFF">V</div><h1 style="font-size:22px">${title}</h1><p style="color:#9A97A8;line-height:1.5">${text}</p></main></body></html>`;
  return new Response(html, { status: 200, headers: { 'content-type': 'text/html; charset=utf-8' } });
}

async function body(req: Request): Promise<Record<string, unknown>> {
  try {
    const b = await req.json();
    return b && typeof b === 'object' ? (b as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}
function email(v: unknown): string {
  const e = typeof v === 'string' ? v.trim().toLowerCase() : '';
  if (!EMAIL_RE.test(e)) throw new HttpError(400, 'Adresse e-mail invalide.');
  return e;
}
function str(v: unknown, max: number, msg: string): string {
  if (typeof v !== 'string' || v.length === 0 || v.length > max) throw new HttpError(400, msg);
  return v;
}
function vaultKey(v: unknown): Uint8Array {
  let k: Uint8Array;
  try {
    k = fromB64(String(v ?? ''));
  } catch {
    throw new HttpError(400, 'Clé du coffre invalide.');
  }
  if (k.length !== 32) throw new HttpError(400, 'Clé du coffre invalide.');
  return k;
}
const secret = (v: unknown) => {
  const s = str(v, 200, 'Requête invalide.');
  if (s.length < 32) throw new HttpError(400, 'Requête invalide.');
  return s;
};
function kdfIter(v: unknown): number {
  const n = Number(v);
  if (!Number.isInteger(n) || n < 100_000 || n > 5_000_000) throw new HttpError(400, 'Réglage de chiffrement invalide.');
  return n;
}
