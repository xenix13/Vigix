// Accès à la base : D1 en production, mémoire dans les tests.

export interface Account {
  id: string;
  email: string;
  plan: string;
  max_hosts: number | null;
  plan_expires: string | null;
  created: string;
}

export interface Store {
  accountByEmail(email: string): Promise<Account | null>;
  account(id: string): Promise<Account | null>;
  createAccount(a: Account): Promise<void>;
  putCode(email: string, hash: string, expires: number): Promise<void>;
  code(email: string): Promise<{ hash: string; expires: number; attempts: number } | null>;
  bumpAttempts(email: string): Promise<void>;
  deleteCode(email: string): Promise<void>;
  logCode(email: string, at: number): Promise<void>;
  codesSince(email: string, since: number): Promise<number>;
  putSession(hash: string, accountId: string, expires: number): Promise<void>;
  session(hash: string): Promise<{ account_id: string; expires: number } | null>;
  deleteSession(hash: string): Promise<void>;
}

export class D1Store implements Store {
  private db: D1Database;
  constructor(db: D1Database) {
    this.db = db;
  }
  accountByEmail(email: string) {
    return this.db.prepare('SELECT * FROM accounts WHERE email = ?').bind(email).first<Account>();
  }
  account(id: string) {
    return this.db.prepare('SELECT * FROM accounts WHERE id = ?').bind(id).first<Account>();
  }
  async createAccount(a: Account) {
    await this.db
      .prepare('INSERT INTO accounts (id, email, plan, max_hosts, plan_expires, created) VALUES (?, ?, ?, ?, ?, ?)')
      .bind(a.id, a.email, a.plan, a.max_hosts, a.plan_expires, a.created)
      .run();
  }
  async putCode(email: string, hash: string, expires: number) {
    await this.db
      .prepare('INSERT OR REPLACE INTO codes (email, hash, expires, attempts) VALUES (?, ?, ?, 0)')
      .bind(email, hash, expires)
      .run();
  }
  code(email: string) {
    return this.db
      .prepare('SELECT hash, expires, attempts FROM codes WHERE email = ?')
      .bind(email)
      .first<{ hash: string; expires: number; attempts: number }>();
  }
  async bumpAttempts(email: string) {
    await this.db.prepare('UPDATE codes SET attempts = attempts + 1 WHERE email = ?').bind(email).run();
  }
  async deleteCode(email: string) {
    await this.db.prepare('DELETE FROM codes WHERE email = ?').bind(email).run();
  }
  async logCode(email: string, at: number) {
    await this.db.prepare('INSERT INTO code_log (email, at) VALUES (?, ?)').bind(email, at).run();
  }
  async codesSince(email: string, since: number) {
    const r = await this.db
      .prepare('SELECT COUNT(*) AS n FROM code_log WHERE email = ? AND at >= ?')
      .bind(email, since)
      .first<{ n: number }>();
    return r?.n ?? 0;
  }
  async putSession(hash: string, accountId: string, expires: number) {
    await this.db
      .prepare('INSERT INTO sessions (hash, account_id, expires) VALUES (?, ?, ?)')
      .bind(hash, accountId, expires)
      .run();
  }
  session(hash: string) {
    return this.db
      .prepare('SELECT account_id, expires FROM sessions WHERE hash = ?')
      .bind(hash)
      .first<{ account_id: string; expires: number }>();
  }
  async deleteSession(hash: string) {
    await this.db.prepare('DELETE FROM sessions WHERE hash = ?').bind(hash).run();
  }
}

/** Base en mémoire (tests). */
export class MemoryStore implements Store {
  accounts = new Map<string, Account>();
  codes = new Map<string, { hash: string; expires: number; attempts: number }>();
  log: { email: string; at: number }[] = [];
  sessions = new Map<string, { account_id: string; expires: number }>();
  async accountByEmail(email: string) {
    return [...this.accounts.values()].find((a) => a.email === email) ?? null;
  }
  async account(id: string) {
    return this.accounts.get(id) ?? null;
  }
  async createAccount(a: Account) {
    this.accounts.set(a.id, a);
  }
  async putCode(email: string, hash: string, expires: number) {
    this.codes.set(email, { hash, expires, attempts: 0 });
  }
  async code(email: string) {
    return this.codes.get(email) ?? null;
  }
  async bumpAttempts(email: string) {
    const c = this.codes.get(email);
    if (c) c.attempts++;
  }
  async deleteCode(email: string) {
    this.codes.delete(email);
  }
  async logCode(email: string, at: number) {
    this.log.push({ email, at });
  }
  async codesSince(email: string, since: number) {
    return this.log.filter((l) => l.email === email && l.at >= since).length;
  }
  async putSession(hash: string, accountId: string, expires: number) {
    this.sessions.set(hash, { account_id: accountId, expires });
  }
  async session(hash: string) {
    return this.sessions.get(hash) ?? null;
  }
  async deleteSession(hash: string) {
    this.sessions.delete(hash);
  }
}
