import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handle, type Deps } from '../src/app.ts';
import { b64url, fromB64, importSigningKey } from '../src/crypto.ts';
import { MemoryStore } from '../src/store.ts';

const seed = b64url(crypto.getRandomValues(new Uint8Array(32))).replace(/-/g, '+').replace(/_/g, '/');

function setup(extra: Partial<Deps> = {}) {
  const store = new MemoryStore();
  let t = Date.parse('2026-12-02T10:00:00Z');
  const d: Deps = { store, signingKey: () => importSigningKey(seed), sendCode: null, devMode: true, now: () => t, ...extra };
  const call = async (method: string, path: string, body?: unknown, token?: string) => {
    const r = await handle(
      new Request(`https://x${path}`, {
        method,
        headers: { 'content-type': 'application/json', ...(token ? { authorization: `Bearer ${token}` } : {}) },
        body: body === undefined ? undefined : JSON.stringify(body),
      }),
      d,
    );
    return { status: r.status, body: (await r.json()) as any };
  };
  return { store, call, advance: (s: number) => (t += s * 1000) };
}

async function login(call: ReturnType<typeof setup>['call'], email = 'Moi@Exemple.fr') {
  const s = await call('POST', '/v1/auth/start', { email });
  assert.equal(s.status, 200);
  const v = await call('POST', '/v1/auth/verify', { email, code: s.body.test_code });
  assert.equal(v.status, 200);
  return v.body.token as string;
}

test('connexion par code puis licence signée', async () => {
  const { call } = setup();
  const token = await login(call);
  const l = await call('GET', '/v1/license', undefined, token);
  assert.equal(l.status, 200);
  assert.equal(l.body.email, 'moi@exemple.fr');
  assert.equal(l.body.plan, 'free');
  assert.equal(l.body.max_hosts, 3);

  // Signature vérifiable avec la clé publique.
  const [body, sig] = l.body.license.split('.');
  const priv = await crypto.subtle.importKey(
    'pkcs8',
    new Uint8Array([0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20, ...fromB64(seed)]),
    { name: 'Ed25519' },
    true,
    ['sign'],
  );
  const jwk = await crypto.subtle.exportKey('jwk', priv);
  const pub = await crypto.subtle.importKey('jwk', { kty: 'OKP', crv: 'Ed25519', x: jwk.x }, { name: 'Ed25519' }, false, ['verify']);
  assert.ok(await crypto.subtle.verify({ name: 'Ed25519' }, pub, fromB64(sig), new TextEncoder().encode(body)));
  const payload = JSON.parse(new TextDecoder().decode(fromB64(body)));
  assert.equal(payload.account_id, l.body.account_id);
});

test('même compte à la reconnexion', async () => {
  const { call } = setup();
  const a = await call('GET', '/v1/account', undefined, await login(call));
  const b = await call('GET', '/v1/account', undefined, await login(call, 'moi@exemple.fr '));
  assert.equal(a.body.account_id, b.body.account_id);
});

test('mauvais code, essais limités', async () => {
  const { call } = setup();
  const s = await call('POST', '/v1/auth/start', { email: 'a@b.fr' });
  const wrong = s.body.test_code === '000000' ? '111111' : '000000';
  for (let i = 0; i < 5; i++) assert.equal((await call('POST', '/v1/auth/verify', { email: 'a@b.fr', code: wrong })).status, 400);
  // Même le bon code est refusé après 5 essais.
  const r = await call('POST', '/v1/auth/verify', { email: 'a@b.fr', code: s.body.test_code });
  assert.equal(r.status, 400);
  assert.match(r.body.error, /essais/);
});

test('code expiré', async () => {
  const { call, advance } = setup();
  const s = await call('POST', '/v1/auth/start', { email: 'a@b.fr' });
  advance(11 * 60);
  assert.equal((await call('POST', '/v1/auth/verify', { email: 'a@b.fr', code: s.body.test_code })).status, 400);
});

test('limite de demandes de code', async () => {
  const { call } = setup();
  for (let i = 0; i < 5; i++) assert.equal((await call('POST', '/v1/auth/start', { email: 'a@b.fr' })).status, 200);
  assert.equal((await call('POST', '/v1/auth/start', { email: 'a@b.fr' })).status, 429);
});

test('e-mail invalide et envoi non configuré', async () => {
  assert.equal((await setup().call('POST', '/v1/auth/start', { email: 'pas-un-mail' })).status, 400);
  assert.equal((await setup({ devMode: false }).call('POST', '/v1/auth/start', { email: 'a@b.fr' })).status, 503);
});

test("avec envoi d'e-mail, le code n'est pas renvoyé", async () => {
  const sent: string[] = [];
  const { call } = setup({ sendCode: async (_e, c) => void sent.push(c) });
  const s = await call('POST', '/v1/auth/start', { email: 'a@b.fr' });
  assert.equal(s.body.test_code, undefined);
  assert.equal(sent.length, 1);
  assert.equal((await call('POST', '/v1/auth/verify', { email: 'a@b.fr', code: sent[0] })).status, 200);
});

test('offre payante, échéance et retour au gratuit', async () => {
  const { call, store, advance } = setup();
  const token = await login(call);
  const acc = [...store.accounts.values()][0];
  acc.plan = 'complete';
  acc.plan_expires = '2026-12-12T10:00:00Z';
  let l = await call('GET', '/v1/license', undefined, token);
  assert.equal(l.body.plan, 'complete');
  assert.deepEqual(l.body.features, ['network', 'protect', 'stack']);
  assert.equal(l.body.expires, Date.parse('2026-12-12T10:00:00Z') / 1000); // pas au-delà de l'abonnement
  advance(11 * 24 * 3600);
  l = await call('GET', '/v1/license', undefined, token);
  assert.equal(l.body.plan, 'free');
});

test('session : absente, déconnexion, expiration', async () => {
  const { call, advance } = setup();
  assert.equal((await call('GET', '/v1/license')).status, 401);
  const t1 = await login(call);
  await call('POST', '/v1/auth/logout', undefined, t1);
  assert.equal((await call('GET', '/v1/license', undefined, t1)).status, 401);
  const t2 = await login(call);
  advance(31 * 24 * 3600);
  assert.equal((await call('GET', '/v1/license', undefined, t2)).status, 401);
});
