// Point d'entrée Cloudflare Worker.
import { handle } from './app.ts';
import { importSigningKey } from './crypto.ts';

export interface Env {
  DB: D1Database;
  LICENSE_SIGNING_KEY: string; // secret : graine Ed25519 en base64 (32 octets)
  ADMIN_TOKEN?: string; // secret : active /v1/admin/subscribe
  ESCROW_KEY?: string; // secret : 32 octets en base64, garde de quoi rendre les sites après un oubli du mot de passe
  RESEND_API_KEY?: string; // secret : quand un domaine est prêt
  MAIL_FROM?: string; // ex. "Vigix <compte@vigix.fr>"
  STRIPE_SECRET_KEY?: string; // secret : clé restreinte rk_… (conseillé) ou sk_…, jamais dans le code
  STRIPE_WEBHOOK_SECRET?: string; // secret : whsec_… du webhook
  STRIPE_PRICE_NETWORK?: string; // variables : identifiants price_… (31 jours)
  STRIPE_PRICE_PROTECT?: string;
  STRIPE_PRICE_COMPLETE?: string;
  STRIPE_PRICE_ENTERPRISE?: string; // prix par paliers : 10 € le premier site, 5 € les suivants
  DEV_MODE?: string; // "1" : code de réinitialisation renvoyé dans la réponse si aucun envoi n'est configuré
}

let keyCache: Promise<CryptoKey> | null = null;

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const sendCode =
      env.RESEND_API_KEY && env.MAIL_FROM
        ? async (email: string, code: string) => {
            const r = await fetch('https://api.resend.com/emails', {
              method: 'POST',
              headers: { authorization: `Bearer ${env.RESEND_API_KEY}`, 'content-type': 'application/json' },
              body: JSON.stringify({
                from: env.MAIL_FROM,
                to: [email],
                subject: `Vigix : code de réinitialisation ${code}`,
                text: `Ton code pour choisir un nouveau mot de passe Vigix est ${code}.\nIl est valable 15 minutes.\n\nSi tu n'as rien demandé, ignore ce message : ton mot de passe ne change pas.`,
              }),
            });
            if (!r.ok) throw new Error(`Resend ${r.status}`);
          }
        : null;
    try {
      return await handle(req, {
        db: env.DB,
        signingKey: () => (keyCache ??= importSigningKey(env.LICENSE_SIGNING_KEY)),
        sendCode,
        devMode: env.DEV_MODE === '1',
        adminToken: env.ADMIN_TOKEN,
        escrowKey: env.ESCROW_KEY,
        stripe:
          env.STRIPE_SECRET_KEY && env.STRIPE_WEBHOOK_SECRET
            ? {
                secret: env.STRIPE_SECRET_KEY,
                webhookSecret: env.STRIPE_WEBHOOK_SECRET,
                prices: { network: env.STRIPE_PRICE_NETWORK, protect: env.STRIPE_PRICE_PROTECT, complete: env.STRIPE_PRICE_COMPLETE, enterprise: env.STRIPE_PRICE_ENTERPRISE },
              }
            : undefined,
      });
    } catch (e) {
      console.error(e);
      return new Response(JSON.stringify({ error: 'Erreur interne.' }), {
        status: 500,
        headers: { 'content-type': 'application/json' },
      });
    }
  },
};
