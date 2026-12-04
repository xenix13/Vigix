-- Base du serveur de comptes Vigix (Cloudflare D1, SQLite).
-- Création : npx wrangler d1 execute vigix-accounts --remote --file=schema.sql

-- Comptes. Le mot de passe ne quitte jamais l'appli : elle en tire une clé
-- (PBKDF2, kdf_iter itérations, sel = e-mail) puis une empreinte d'accès
-- (auth_hash), que le serveur hache encore une fois avec son propre sel.
CREATE TABLE IF NOT EXISTS accounts (
  id         TEXT PRIMARY KEY,
  email      TEXT NOT NULL UNIQUE,      -- en minuscules
  auth_hash  TEXT NOT NULL,             -- "pbkdf2$itérations$sel$empreinte"
  kdf_iter   INTEGER NOT NULL,          -- itérations côté appli
  trial_used INTEGER NOT NULL DEFAULT 0,
  escrow     TEXT,                      -- clé du coffre chiffrée avec ESCROW_KEY (récupération après oubli)
  stripe_customer TEXT,                 -- client Stripe (paiement)
  created    TEXT NOT NULL
);

-- Coffre : sites de l'utilisateur, chiffrés par l'appli (le serveur ne peut pas les lire).
CREATE TABLE IF NOT EXISTS vaults (
  account_id  TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  version     INTEGER NOT NULL,         -- augmente à chaque écriture (écritures concurrentes)
  wrapped_key TEXT NOT NULL,            -- clé du coffre, chiffrée avec la clé tirée du mot de passe
  data        TEXT NOT NULL DEFAULT '', -- contenu chiffré
  updated     INTEGER NOT NULL
);

-- Abonnement : une période de 31 jours, renouvelée automatiquement tant qu'il n'est pas résilié.
CREATE TABLE IF NOT EXISTS subscriptions (
  account_id   TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  plan         TEXT NOT NULL,           -- pro | enterprise (anciens noms network/protect/complete : lus comme pro)
  trial        INTEGER NOT NULL DEFAULT 0,  -- 1 : essai de 15 jours
  period_start INTEGER NOT NULL,        -- secondes Unix
  period_end   INTEGER NOT NULL,
  auto_renew   INTEGER NOT NULL,        -- 0 : résilié, s'arrête à period_end
  sites        INTEGER NOT NULL DEFAULT 1, -- agents achetés (au moins ceux compris dans l'offre)
  provider     TEXT,                    -- 'stripe' (vide : essai ou activation manuelle)
  provider_ref TEXT                     -- identifiant de l'abonnement chez le prestataire
);

-- Sessions des applis (empreinte du jeton seulement).
CREATE TABLE IF NOT EXISTS sessions (
  hash       TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  expires    INTEGER NOT NULL
);

-- Sites du compte et leurs clés : une clé permet à l'agent du site de renouveler
-- sa licence, et rien d'autre. Pro : toute la réserve d'agents va à un site ; Entreprise :
-- elle se répartit entre les sites. Un site sans agents attribués reçoit la licence gratuite.
CREATE TABLE IF NOT EXISTS site_keys (
  hash       TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  site       TEXT NOT NULL,             -- identifiant du site dans l'appli (synchronisé entre appareils)
  label      TEXT NOT NULL,
  covered    INTEGER NOT NULL DEFAULT 0, -- agents de la réserve attribués à ce site (0 : licence gratuite)
  created    INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS site_keys_site ON site_keys(account_id, site);

-- Codes de réinitialisation du mot de passe (empreinte seulement).
CREATE TABLE IF NOT EXISTS codes (
  email    TEXT PRIMARY KEY,
  hash     TEXT NOT NULL,
  expires  INTEGER NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0
);

-- Réinitialisations en cours : après le code e-mail, avant le nouveau mot de passe.
CREATE TABLE IF NOT EXISTS resets (
  hash       TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  expires    INTEGER NOT NULL
);

-- Limitation des abus (connexions, créations de compte, codes).
CREATE TABLE IF NOT EXISTS hits (
  key TEXT NOT NULL,
  at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS hits_key ON hits(key, at);
