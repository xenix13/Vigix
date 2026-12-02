-- Base du serveur de comptes Vigix (Cloudflare D1, SQLite).
-- Création : npx wrangler d1 execute vigix-accounts --remote --file=schema.sql

CREATE TABLE IF NOT EXISTS accounts (
  id           TEXT PRIMARY KEY,          -- identifiant aléatoire
  email        TEXT NOT NULL UNIQUE,      -- en minuscules
  plan         TEXT NOT NULL DEFAULT 'free',  -- free | network | protect | complete
  max_hosts    INTEGER,                   -- NULL : selon l'offre
  plan_expires TEXT,                      -- date ISO de fin d'abonnement, NULL : sans fin
  created      TEXT NOT NULL
);

-- Codes de connexion envoyés par e-mail (empreinte seulement, jamais le code).
CREATE TABLE IF NOT EXISTS codes (
  email    TEXT PRIMARY KEY,
  hash     TEXT NOT NULL,
  expires  INTEGER NOT NULL,              -- secondes Unix
  attempts INTEGER NOT NULL DEFAULT 0
);

-- Journal des envois de codes, pour limiter les abus.
CREATE TABLE IF NOT EXISTS code_log (
  email TEXT NOT NULL,
  at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS code_log_email ON code_log(email, at);

-- Sessions de l'appli (empreinte du jeton seulement).
CREATE TABLE IF NOT EXISTS sessions (
  hash       TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  expires    INTEGER NOT NULL
);
