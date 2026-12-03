// Outils cryptographiques (Web Crypto : identiques dans Cloudflare Workers et Node 22).

const enc = new TextEncoder();

export function b64url(bytes: Uint8Array): string {
  let s = '';
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function fromB64(s: string): Uint8Array {
  const bin = atob(s.replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

export function randomToken(bytes = 32): string {
  return b64url(crypto.getRandomValues(new Uint8Array(bytes)));
}

/** Code à 6 chiffres, tiré sans biais. */
export function randomCode(): string {
  const buf = new Uint32Array(1);
  let n: number;
  do {
    crypto.getRandomValues(buf);
    n = buf[0];
  } while (n >= 4_294_000_000);
  return String(n % 1_000_000).padStart(6, '0');
}

export async function sha256(text: string): Promise<string> {
  const d = await crypto.subtle.digest('SHA-256', enc.encode(text));
  return b64url(new Uint8Array(d));
}

/** Comparaison en temps constant de deux chaînes. */
export function same(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let r = 0;
  for (let i = 0; i < a.length; i++) r |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return r === 0;
}

// L'appli envoie déjà une empreinte coûteuse à calculer (PBKDF2, 300 000 tours) :
// le serveur n'ajoute qu'un hachage salé léger, qui tient dans le budget de
// calcul d'un Worker gratuit, pour qu'une fuite de la base ne livre pas de quoi se connecter.
const SERVER_ITER = 5_000;

async function pbkdf2(secret: string, salt: Uint8Array, iter: number): Promise<Uint8Array> {
  const k = await crypto.subtle.importKey('raw', enc.encode(secret), 'PBKDF2', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations: iter }, k, 256);
  return new Uint8Array(bits);
}

export async function hashSecret(secret: string): Promise<string> {
  const salt = crypto.getRandomValues(new Uint8Array(16));
  return `pbkdf2$${SERVER_ITER}$${b64url(salt)}$${b64url(await pbkdf2(secret, salt, SERVER_ITER))}`;
}

export async function checkSecret(secret: string, stored: string): Promise<boolean> {
  const [kind, iter, salt, hash] = stored.split('$');
  if (kind !== 'pbkdf2' || !hash) return false;
  return same(b64url(await pbkdf2(secret, fromB64(salt), Number(iter))), hash);
}

// Clé privée Ed25519 donnée comme graine de 32 octets en base64 (produite par
// openssl) : on l'enveloppe en PKCS#8.
const PKCS8_ED25519 = Uint8Array.from([0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20]);

export async function importSigningKey(seedB64: string): Promise<CryptoKey> {
  const seed = fromB64(seedB64);
  if (seed.length !== 32) throw new Error('LICENSE_SIGNING_KEY : 32 octets attendus');
  const der = new Uint8Array(PKCS8_ED25519.length + 32);
  der.set(PKCS8_ED25519);
  der.set(seed, PKCS8_ED25519.length);
  return crypto.subtle.importKey('pkcs8', der, { name: 'Ed25519' }, false, ['sign']);
}

/** Licence = base64url(JSON) "." base64url(signature Ed25519 de la première partie). */
export async function signLicense(key: CryptoKey, payload: object): Promise<string> {
  const body = b64url(enc.encode(JSON.stringify(payload)));
  const sig = await crypto.subtle.sign({ name: 'Ed25519' }, key, enc.encode(body));
  return `${body}.${b64url(new Uint8Array(sig))}`;
}

// Clé de récupération du serveur (ESCROW_KEY, 32 octets en base64) : chiffre une
// copie de la clé du coffre de chaque compte, pour rendre ses sites après un oubli
// du mot de passe (une fois l'adresse e-mail prouvée).
async function escrowKey(b64: string): Promise<CryptoKey> {
  const raw = fromB64(b64);
  if (raw.length !== 32) throw new Error('ESCROW_KEY : 32 octets attendus');
  return crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

export async function escrowSeal(keyB64: string, accountId: string, vaultKey: Uint8Array): Promise<string> {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const ct = await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: enc.encode(accountId) }, await escrowKey(keyB64), vaultKey);
  return `${b64url(iv)}.${b64url(new Uint8Array(ct))}`;
}

export async function escrowOpen(keyB64: string, accountId: string, sealed: string): Promise<Uint8Array> {
  const [iv, ct] = sealed.split('.');
  const pt = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: fromB64(iv), additionalData: enc.encode(accountId) }, await escrowKey(keyB64), fromB64(ct));
  return new Uint8Array(pt);
}
