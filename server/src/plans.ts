// Offres Vigix : ce que chaque niveau débloque.
export type Plan = 'free' | 'network' | 'protect' | 'complete';

export const PLANS: Record<Plan, { features: string[]; maxHosts: number }> = {
  free: { features: [], maxHosts: 3 },
  network: { features: ['network', 'stack'], maxHosts: 0 }, // 0 : illimité
  protect: { features: ['protect', 'stack'], maxHosts: 0 },
  complete: { features: ['network', 'protect', 'stack'], maxHosts: 0 },
};

export const isPaidPlan = (p: string): p is Exclude<Plan, 'free'> => p in PLANS && p !== 'free';

export const DAY = 24 * 3600;
export const PERIOD = 31 * DAY; // un mois d'abonnement
export const TRIAL = 15 * DAY; // essai à la création du compte
export const TRIAL_PLAN: Plan = 'complete';

// Prix affichés (en euros, par période de 31 jours). Les vrais prix sont ceux de Stripe.
export const PRICES_EUR: Record<Exclude<Plan, 'free'>, number> = { network: 4, protect: 4, complete: 6 };
