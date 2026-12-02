// Le sous-ensemble de l'API D1 utilisé ici (les tests fournissent le même avec node:sqlite).
export interface Stmt {
  bind(...values: unknown[]): Stmt;
  first<T = Record<string, unknown>>(): Promise<T | null>;
  run(): Promise<{ meta: { changes: number } }>;
}
export interface DB {
  prepare(sql: string): Stmt;
}
