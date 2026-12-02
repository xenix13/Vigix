// Logique HTTP du serveur de comptes, indépendante de Cloudflare (testable sous Node).
import { randomCode, randomToken, sha256, same, signLicense } from './crypto.ts';
import { PLANS, isPlan } from './plans.ts';
import type { Store } from './store.ts';

export interface Deps {
  store: Store;
  signingKey: () => Promise<CryptoKey>;
  sendCode: ((email: string, code: string) => Promise<void>) | null; // null : pas d'envoi configuré
  devMode: boolean; // renvoie le code dans la réponse quand aucun envoi n'est configuré
  now?: () => number; // millisecondes
}

const CODE_TTL = 10 * 60; // 10 min
const MAX_ATTEMPTS = 5;
const MAX_CODES_PER_HOUR = 5;
const SESSION_TTL = 30 * 24 * 3600; // 30 j
const LICENSE_TTL = 30 * 24 * 3600; // 30 j
const EMAIL_RE = /^[^\s@]{1,64}@[^\s@]{1,190}\.[^\s@]{2,}$/;

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json', 'access-control-allow-origin': '*' },
  });
const fail = (status: number, error: string) => json(status, { error });

async function body(req: Request): Promise<Record<string, unknown>> {
  try {
    const b = await req.json();
    return b && typeof b === 'object' ? (b as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

const normEmail = (v: unknown) => (typeof v === 'string' ? v.trim().toLowerCase() : '');

export async function handle(req: Request, d: Deps): Promise<Response> {
  const now = Math.floor((d.now?.() ?? Date.now()) / 1000);
  const url = new URL(req.url);
  const route = `${req.method} ${url.pathname}`;

  if (req.method === 'OPTIONS') {
    return new Response(null, {
      status: 204,
      headers: {
        'access-control-allow-origin': '*',
        'access-control-allow-methods': 'GET, POST, OPTIONS',
        'access-control-allow-headers': 'authorization, content-type',
      },
    });
  }

  switch (route) {
    case 'GET /v1/health':
      return json(200, { ok: true, email: d.sendCode ? 'on' : d.devMode ? 'test' : 'off' });

    case 'POST /v1/auth/start': {
      const email = normEmail((await body(req)).email);
      if (!EMAIL_RE.test(email)) return fail(400, 'Adresse e-mail invalide.');
      if ((await d.store.codesSince(email, now - 3600)) >= MAX_CODES_PER_HOUR)
        return fail(429, 'Trop de demandes de code. Réessaie dans une heure.');
      if (!d.sendCode && !d.devMode) return fail(503, "L'envoi d'e-mails n'est pas configuré.");
      const code = randomCode();
      await d.store.putCode(email, await sha256(`${email}:${code}`), now + CODE_TTL);
      await d.store.logCode(email, now);
      if (d.sendCode) {
        await d.sendCode(email, code);
        return json(200, { sent: true, expires_in: CODE_TTL });
      }
      return json(200, { sent: false, test_code: code, expires_in: CODE_TTL });
    }

    case 'POST /v1/auth/verify': {
      const b = await body(req);
      const email = normEmail(b.email);
      const code = typeof b.code === 'string' ? b.code.trim() : '';
      const row = await d.store.code(email);
      if (!row || row.expires < now) return fail(400, 'Code expiré. Demande un nouveau code.');
      if (row.attempts >= MAX_ATTEMPTS) {
        await d.store.deleteCode(email);
        return fail(400, 'Trop d’essais. Demande un nouveau code.');
      }
      if (!same(row.hash, await sha256(`${email}:${code}`))) {
        await d.store.bumpAttempts(email);
        return fail(400, 'Code incorrect.');
      }
      await d.store.deleteCode(email);
      let account = await d.store.accountByEmail(email);
      if (!account) {
        account = {
          id: randomToken(12),
          email,
          plan: 'free',
          max_hosts: null,
          plan_expires: null,
          created: new Date(now * 1000).toISOString(),
        };
        await d.store.createAccount(account);
      }
      const token = randomToken();
      await d.store.putSession(await sha256(token), account.id, now + SESSION_TTL);
      return json(200, { token, expires: now + SESSION_TTL, email: account.email, plan: account.plan });
    }

    case 'POST /v1/auth/logout': {
      const tok = bearer(req);
      if (tok) await d.store.deleteSession(await sha256(tok));
      return json(200, { ok: true });
    }

    case 'GET /v1/account':
    case 'GET /v1/license': {
      const tok = bearer(req);
      const s = tok ? await d.store.session(await sha256(tok)) : null;
      if (!s || s.expires < now) return fail(401, 'Session expirée. Reconnecte-toi.');
      const a = await d.store.account(s.account_id);
      if (!a) return fail(401, 'Compte introuvable.');

      // Abonnement échu : retour au niveau gratuit.
      let plan = isPlan(a.plan) ? a.plan : 'free';
      let until = now + LICENSE_TTL;
      if (a.plan_expires) {
        const end = Math.floor(Date.parse(a.plan_expires) / 1000);
        if (end < now) plan = 'free';
        else if (plan !== 'free') until = Math.min(until, end);
      }
      const def = PLANS[plan];
      const info = {
        v: 1,
        account_id: a.id,
        email: a.email,
        plan,
        max_hosts: a.max_hosts ?? def.maxHosts,
        features: def.features,
        issued: now,
        expires: until,
      };
      if (route === 'GET /v1/account') return json(200, info);
      const license = await signLicense(await d.signingKey(), info);
      return json(200, { license, ...info });
    }
  }
  return fail(404, 'Introuvable.');
}

function bearer(req: Request): string | null {
  const h = req.headers.get('authorization') ?? '';
  return h.startsWith('Bearer ') ? h.slice(7).trim() || null : null;
}
