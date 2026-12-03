// Base D1 simulée avec node:sqlite et le vrai schema.sql.
import { readFileSync } from 'node:fs';
import { DatabaseSync } from 'node:sqlite';
import type { DB, Stmt } from '../src/db.ts';

export function memoryDB(): DB & { raw: DatabaseSync } {
  const raw = new DatabaseSync(':memory:');
  raw.exec(readFileSync(new URL('../schema.sql', import.meta.url), 'utf8'));
  const stmt = (sql: string, values: unknown[] = []): Stmt => ({
    bind: (...v) => stmt(sql, v),
    first: async <T>() => ((raw.prepare(sql).get(...(values as never[])) as T) ?? null),
    all: async <T>() => ({ results: raw.prepare(sql).all(...(values as never[])) as T[] }),
    run: async () => ({ meta: { changes: Number(raw.prepare(sql).run(...(values as never[])).changes) } }),
  });
  return { raw, prepare: (sql) => stmt(sql) };
}
