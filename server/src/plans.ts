// Offres Vigix : ce que chaque niveau débloque.
export type Plan = 'free' | 'network' | 'protect' | 'complete';

export const PLANS: Record<Plan, { features: string[]; maxHosts: number }> = {
  free: { features: [], maxHosts: 3 },
  network: { features: ['network', 'stack'], maxHosts: 0 }, // 0 : illimité
  protect: { features: ['protect', 'stack'], maxHosts: 0 },
  complete: { features: ['network', 'protect', 'stack'], maxHosts: 0 },
};

export const isPlan = (p: string): p is Plan => p in PLANS;
