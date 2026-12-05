import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handle, type Deps } from '../src/app.ts';
import { b64url, fromB64, importSigningKey } from '../src/crypto.ts';
import { memoryDB } from './d1.ts';

const seed = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));
const AUTH = 'a'.repeat(43);
const AUTH2 = 'b'.repeat(43);
const DAY = 86400;
const ESCROW = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));

function setup(extra: Partial<Deps> = {}) {
  const db = memoryDB();
  let t = Date.parse('2026-12-02T10:00:00Z');
  const d: Deps = { db, signingKey: () => importSigningKey(seed), sendCode: null, devMode: true, adminToken: 'admin-secret', now: () => t, ...extra };
  const call = async (method: string, path: string, body?: unknown, token?: string, ip = '1.2.3.4') => {
    const headers: Record<string, string> = { 'content-type': 'application/json', 'cf-connecting-ip': ip };
    if (token) headers.authorization = `Bearer ${token}`;
    const r = await handle(new Request(`https://x${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) }), d);
    return { status: r.status, body: (await r.json()) as any };
  };
  const register = async (email = 'Moi@Exemple.fr') => {
    const r = await call('POST', '/v1/auth/register', { email, auth_hash: AUTH, wrapped_key: 'clé-chiffrée', kdf_iter: 300000 });
    assert.equal(r.status, 200, JSON.stringify(r.body));
    return r.body.token as string;
  };
  return { db, call, register, advance: (s: number) => (t += s * 1000), now: () => Math.floor(t / 1000) };
}

async function verifyLicense(license: string) {
  const [body, sig] = license.split('.');
  const priv = await crypto.subtle.importKey('pkcs8', new Uint8Array([0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20, ...fromB64(seed)]), { name: 'Ed25519' }, true, ['sign']);
  const jwk = await crypto.subtle.exportKey('jwk', priv);
  const pub = await crypto.subtle.importKey('jwk', { kty: 'OKP', crv: 'Ed25519', x: jwk.x }, { name: 'Ed25519' }, false, ['verify']);
  assert.ok(await crypto.subtle.verify({ name: 'Ed25519' }, pub, fromB64(sig), new TextEncoder().encode(body)));
  return JSON.parse(new TextDecoder().decode(fromB64(body)));
}

test('création de compte : essai de 15 jours sur l’offre Pro, puis gratuit', async () => {
  const { call, register, advance, now } = setup();
  const token = await register();
  let s = await call('GET', '/v1/subscription', undefined, token);
  assert.equal(s.body.status, 'trial');
  assert.equal(s.body.plan, 'pro');
  assert.equal(s.body.agents, 5);
  assert.equal(s.body.period_end, now() + 15 * DAY);

  await call('POST', '/v1/sites/key', { label: 'Maison', site: 'maison' }, token);
  const l = await call('GET', '/v1/license?site=maison', undefined, token);
  const p = await verifyLicense(l.body.license);
  assert.equal(p.v, 2);
  assert.equal(p.plan, 'pro');
  assert.equal(p.max_hosts, 5);
  assert.equal(p.trial, true);
  assert.equal(p.renews, false); // l'essai ne se renouvelle pas
  assert.equal(p.expires, now() + 15 * DAY);

  advance(16 * DAY);
  s = await call('GET', '/v1/subscription', undefined, token);
  assert.equal(s.body.plan, 'free');
  // Pas de second essai : l'adresse est déjà prise.
  assert.equal((await call('POST', '/v1/auth/register', { email: 'moi@exemple.fr', auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 })).status, 409);
});

test('connexion par mot de passe', async () => {
  const { call, register } = setup();
  await register();
  assert.equal((await call('POST', '/v1/auth/prelogin', { email: 'moi@exemple.fr' })).body.kdf_iter, 300000);
  assert.equal((await call('POST', '/v1/auth/prelogin', { email: 'inconnu@exemple.fr' })).body.kdf_iter, 300000);
  assert.equal((await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH2 })).status, 401);
  assert.equal((await call('POST', '/v1/auth/login', { email: 'inconnu@exemple.fr', auth_hash: AUTH })).status, 401);
  const ok = await call('POST', '/v1/auth/login', { email: ' MOI@exemple.fr', auth_hash: AUTH });
  assert.equal(ok.status, 200);
  assert.equal(ok.body.wrapped_key, 'clé-chiffrée');
  assert.equal((await call('GET', '/v1/vault', undefined, ok.body.token)).status, 200);
});

test('tentatives de connexion limitées', async () => {
  const { call, register } = setup();
  await register();
  for (let i = 0; i < 10; i++) await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH2 });
  assert.equal((await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH })).status, 429);
});

test('coffre : écriture conditionnelle entre deux applis', async () => {
  const { call, register } = setup();
  const phone = await register();
  const pc = (await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH })).body.token;
  let v = await call('GET', '/v1/vault', undefined, pc);
  assert.equal(v.body.version, 1);
  assert.equal((await call('PUT', '/v1/vault', { base_version: 1, data: 'chiffré-téléphone' }, phone)).body.version, 2);
  const conflict = await call('PUT', '/v1/vault', { base_version: 1, data: 'chiffré-pc' }, pc);
  assert.equal(conflict.status, 409);
  assert.equal(conflict.body.data, 'chiffré-téléphone'); // le PC fusionne puis réessaie
  assert.equal((await call('PUT', '/v1/vault', { base_version: 2, data: 'fusion' }, pc)).body.version, 3);
  v = await call('GET', '/v1/vault', undefined, phone);
  assert.equal(v.body.data, 'fusion');
});

test('abonnement : 31 jours, renouvellement, résiliation puis gratuit sans grâce', async () => {
  const { call, register, advance, now } = setup();
  const token = await register();
  const admin = (body: unknown) => call('POST', '/v1/admin/subscribe', body, 'admin-secret');
  assert.equal((await call('POST', '/v1/admin/subscribe', { email: 'moi@exemple.fr', plan: 'pro' }, 'mauvais')).status, 404);

  advance(3 * DAY); // souscrit pendant l'essai : la période part d'aujourd'hui
  let s = await admin({ email: 'moi@exemple.fr', plan: 'pro' });
  assert.equal(s.body.status, 'active');
  assert.equal(s.body.period_end, now() + 31 * DAY);
  const end1 = s.body.period_end;

  // Paiement suivant : la période s'ajoute à la précédente.
  advance(30 * DAY);
  s = await admin({ email: 'moi@exemple.fr', plan: 'pro' });
  assert.equal(s.body.period_end, end1 + 31 * DAY);

  await call('POST', '/v1/sites/key', { label: 'Maison', site: 'maison' }, token);
  let p = await verifyLicense((await call('GET', '/v1/license?site=maison', undefined, token)).body.license);
  assert.equal(p.plan, 'pro');
  assert.equal(p.renews, true);
  assert.equal(p.trial, false);

  s = await call('POST', '/v1/subscription/cancel', undefined, token);
  assert.equal(s.body.status, 'canceled');
  assert.equal(s.body.plan, 'pro'); // reste actif jusqu'au bout de la période
  p = await verifyLicense((await call('GET', '/v1/license?site=maison', undefined, token)).body.license);
  assert.equal(p.renews, false);
  assert.equal(p.expires, Math.min(end1 + 31 * DAY, now() + 31 * DAY)); // jamais au-delà de la période payée

  s = await call('POST', '/v1/subscription/resume', undefined, token);
  assert.equal(s.body.status, 'active');
  await call('POST', '/v1/subscription/cancel', undefined, token);
  advance(40 * DAY);
  assert.equal((await call('GET', '/v1/subscription', undefined, token)).body.plan, 'free');
  assert.equal((await call('POST', '/v1/subscription/resume', undefined, token)).status, 400);
});

test("clé de site : l'agent renouvelle sa licence, et ne peut rien d'autre", async () => {
  const { call, register } = setup();
  const token = await register();
  const key = (await call('POST', '/v1/sites/key', { label: 'Maison', site: 'maison' }, token)).body.key;
  const l = await call('GET', '/v1/license', undefined, key);
  assert.equal(l.status, 200);
  assert.equal(l.body.plan, 'pro');
  assert.equal((await call('GET', '/v1/vault', undefined, key)).status, 401);
  assert.equal((await call('GET', '/v1/subscription', undefined, key)).status, 401);
});

test('mot de passe oublié en mode test : nouveau mot de passe, coffre vidé, sessions fermées', async () => {
  const { call, register } = setup({ escrowKey: ESCROW });
  const old = await register();
  await call('PUT', '/v1/vault', { base_version: 1, data: 'sites' }, old);
  const start = await call('POST', '/v1/auth/reset/start', { email: 'moi@exemple.fr' });
  assert.match(start.body.test_code, /^\d{6}$/);
  assert.equal((await call('POST', '/v1/auth/reset/start', { email: 'x@y.fr' })).body.test_code, undefined);
  assert.equal((await call('POST', '/v1/auth/reset/verify', { email: 'moi@exemple.fr', code: '999999x' })).status, 400);
  const v = await call('POST', '/v1/auth/reset/verify', { email: 'moi@exemple.fr', code: start.body.test_code });
  assert.equal(v.status, 200);
  assert.equal(v.body.vault_key, null, 'mode test : la clé du coffre n\'est jamais rendue');
  const fin = await call('POST', '/v1/auth/reset/finish', { reset_token: v.body.reset_token, keep: true, auth_hash: AUTH2, wrapped_key: 'k2', kdf_iter: 300000 });
  assert.equal(fin.status, 200);
  assert.equal(fin.body.kept, false);
  assert.equal((await call('GET', '/v1/vault', undefined, old)).status, 401);
  const vault = await call('GET', '/v1/vault', undefined, fin.body.token);
  assert.equal(vault.body.data, '');
  assert.equal(vault.body.wrapped_key, 'k2');
  assert.equal((await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH2 })).status, 200);
  assert.equal((await call('GET', '/v1/subscription', undefined, fin.body.token)).body.status, 'trial');
  // Jeton de réinitialisation à usage unique.
  assert.equal((await call('POST', '/v1/auth/reset/finish', { reset_token: v.body.reset_token, auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 })).status, 400);
  const { call: c2 } = setup({ devMode: false });
  assert.equal((await c2('POST', '/v1/auth/reset/start', { email: 'moi@exemple.fr' })).status, 503);
});

test('mot de passe oublié avec e-mail : les sites sont conservés', async () => {
  const sent: string[] = [];
  const { call } = setup({ escrowKey: ESCROW, devMode: false, sendCode: async (_e, c) => void sent.push(c) });
  const vaultKey = b64url(crypto.getRandomValues(new Uint8Array(32)));
  const r = await call('POST', '/v1/auth/register', { email: 'moi@exemple.fr', auth_hash: AUTH, wrapped_key: 'k1', kdf_iter: 300000, vault_key: vaultKey });
  assert.equal(r.body.escrow, true);
  await call('PUT', '/v1/vault', { base_version: 1, data: 'sites chiffrés' }, r.body.token);
  await call('POST', '/v1/auth/reset/start', { email: 'moi@exemple.fr' });
  const v = await call('POST', '/v1/auth/reset/verify', { email: 'moi@exemple.fr', code: sent[0] });
  assert.equal(v.body.keeps_sites, true);
  assert.equal(v.body.vault_key, vaultKey, 'la même clé de coffre est rendue');
  const fin = await call('POST', '/v1/auth/reset/finish', { reset_token: v.body.reset_token, keep: true, auth_hash: AUTH2, wrapped_key: 'k-rechiffrée', kdf_iter: 300000 });
  assert.equal(fin.body.kept, true);
  const vault = await call('GET', '/v1/vault', undefined, fin.body.token);
  assert.equal(vault.body.data, 'sites chiffrés');
  assert.equal(vault.body.wrapped_key, 'k-rechiffrée');
});

test('copie de récupération ajoutée à un compte existant', async () => {
  const { call, db } = setup({ escrowKey: ESCROW });
  const r = await call('POST', '/v1/auth/register', { email: 'a@b.fr', auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 });
  assert.equal(r.body.escrow, false);
  const l = await call('POST', '/v1/auth/login', { email: 'a@b.fr', auth_hash: AUTH });
  assert.equal(l.body.escrow, false, 'l\'appli doit l\'envoyer');
  assert.equal((await call('POST', '/v1/vault/escrow', { vault_key: 'court' }, l.body.token)).status, 400);
  assert.equal((await call('POST', '/v1/vault/escrow', { vault_key: b64url(new Uint8Array(32)) }, l.body.token)).status, 200);
  assert.equal((await call('POST', '/v1/auth/login', { email: 'a@b.fr', auth_hash: AUTH })).body.escrow, true);
  const row = db.raw.prepare('SELECT escrow FROM accounts').get() as any;
  assert.ok(row.escrow && !row.escrow.includes('AAAAAAAA'), 'stockée chiffrée');
});

test('changement de mot de passe : coffre conservé', async () => {
  const { call, register } = setup();
  const token = await register();
  await call('PUT', '/v1/vault', { base_version: 1, data: 'sites' }, token);
  assert.equal((await call('POST', '/v1/auth/password', { old_auth_hash: AUTH2, auth_hash: AUTH2, wrapped_key: 'k2', kdf_iter: 300000 }, token)).status, 403);
  assert.equal((await call('POST', '/v1/auth/password', { old_auth_hash: AUTH, auth_hash: AUTH2, wrapped_key: 'k2', kdf_iter: 300000 }, token)).status, 200);
  const l = await call('POST', '/v1/auth/login', { email: 'moi@exemple.fr', auth_hash: AUTH2 });
  assert.equal(l.body.wrapped_key, 'k2');
  assert.equal((await call('GET', '/v1/vault', undefined, l.body.token)).body.data, 'sites');
});

test('suppression du compte', async () => {
  const { call, register, db } = setup();
  const token = await register();
  assert.equal((await call('DELETE', '/v1/account', { auth_hash: AUTH2 }, token)).status, 403);
  assert.equal((await call('DELETE', '/v1/account', { auth_hash: AUTH }, token)).status, 200);
  for (const t of ['accounts', 'vaults', 'subscriptions', 'sessions']) assert.equal((db.raw.prepare(`SELECT COUNT(*) AS n FROM ${t}`).get() as any).n, 0);
});

test('entrées invalides et créations de compte limitées', async () => {
  const { call } = setup();
  assert.equal((await call('POST', '/v1/auth/register', { email: 'pas-un-mail', auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 })).status, 400);
  assert.equal((await call('POST', '/v1/auth/register', { email: 'a@b.fr', auth_hash: 'court', wrapped_key: 'k', kdf_iter: 300000 })).status, 400);
  assert.equal((await call('POST', '/v1/auth/register', { email: 'a@b.fr', auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 10 })).status, 400);
  for (let i = 0; i < 5; i++) await call('POST', '/v1/auth/register', { email: `u${i}@b.fr`, auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 }, undefined, '9.9.9.9');
  assert.equal((await call('POST', '/v1/auth/register', { email: 'u9@b.fr', auth_hash: AUTH, wrapped_key: 'k', kdf_iter: 300000 }, undefined, '9.9.9.9')).status, 429);
});

test('agents : Pro sur un seul site, Entreprise répartit sa réserve entre les sites', async () => {
  const { call, register } = setup();
  const token = await register();
  const keys: Record<string, string> = {};
  for (const s of ['maison', 'bureau', 'parents']) {
    keys[s] = (await call('POST', '/v1/sites/key', { label: s, site: s }, token)).body.key;
  }
  const lic = async (s: string) => (await call('GET', '/v1/license', undefined, keys[s])).body;
  // Essai (Pro, 5 agents) : un site, le premier qui demande ; les autres en gratuit (3 agents).
  assert.deepEqual([(await lic('bureau')).plan, (await lic('bureau')).max_hosts], ['pro', 5]);
  assert.deepEqual([(await lic('maison')).plan, (await lic('maison')).max_hosts], ['free', 3]);
  assert.equal((await call('GET', '/v1/license', undefined, token)).body.plan, 'free', 'sans site : gratuit');
  let v = await call('GET', '/v1/sites', undefined, token);
  assert.deepEqual([v.body.agents, v.body.given, v.body.multi_site], [5, 5, false]);

  // Pro : choisir un autre site y déplace toute la réserve.
  assert.equal((await call('POST', '/v1/sites/cover', { site: 'maison', covered: true }, token)).status, 200);
  assert.equal((await lic('maison')).plan, 'pro');
  assert.equal((await lic('bureau')).plan, 'free');

  // Clé redemandée par un autre appareil : remplace l'ancienne, même site.
  const again = (await call('POST', '/v1/sites/key', { label: 'Maison', site: 'maison' }, token)).body.key;
  assert.equal((await call('GET', '/v1/license', undefined, keys.maison)).status, 401);
  keys.maison = again;
  assert.equal((await lic('maison')).plan, 'pro');

  // Pro à 8 agents : prix 9 + 3 × 2,50.
  let s = await call('POST', '/v1/admin/subscribe', { email: 'moi@exemple.fr', plan: 'pro', agents: 8 }, 'admin-secret');
  assert.deepEqual([s.body.agents, s.body.monthly_eur], [8, 16.5]);
  assert.equal((await lic('maison')).max_hosts, 8);
  assert.equal((await call('POST', '/v1/admin/subscribe', { email: 'moi@exemple.fr', plan: 'pro', agents: 4 }, 'admin-secret')).status, 400);

  // Entreprise, 20 agents : répartis entre les sites.
  s = await call('POST', '/v1/admin/subscribe', { email: 'moi@exemple.fr', plan: 'enterprise', agents: 20 }, 'admin-secret');
  assert.deepEqual([s.body.plan, s.body.agents, s.body.monthly_eur], ['enterprise', 20, 59]);
  assert.equal((await call('POST', '/v1/sites/agents', { site: 'maison', agents: 12 }, token)).status, 200);
  assert.equal((await call('POST', '/v1/sites/agents', { site: 'bureau', agents: 10 }, token)).status, 409, 'dépasse la réserve');
  v = await call('POST', '/v1/sites/agents', { site: 'bureau', agents: 6 }, token);
  assert.deepEqual([v.body.given, v.body.multi_site], [18, true]);
  assert.deepEqual([(await lic('maison')).max_hosts, (await lic('bureau')).max_hosts], [12, 6]);
  assert.equal((await lic('bureau')).features.includes('reports'), true);
  // Un nouveau site qui demande sa licence prend ce qui reste.
  assert.deepEqual([(await lic('parents')).plan, (await lic('parents')).max_hosts], ['enterprise', 2]);
  // Retirer un site rend ses agents à la réserve ; sa clé ne sert plus.
  await call('POST', '/v1/sites/remove', { site: 'maison' }, token);
  assert.equal((await call('GET', '/v1/license', undefined, keys.maison)).status, 401);
  v = await call('GET', '/v1/sites', undefined, token);
  assert.deepEqual([v.body.agents, v.body.given], [20, 8]);
  // Réserve réduite : les derniers sites perdent des agents.
  await call('POST', '/v1/billing/agents', { agents: 10 }, token);
  v = await call('GET', '/v1/sites', undefined, token);
  assert.deepEqual(v.body.sites.map((x: any) => x.agents), [6, 2]);
  assert.equal((await call('POST', '/v1/billing/agents', { agents: 9 }, token)).status, 400, 'moins que les 10 compris');
});
