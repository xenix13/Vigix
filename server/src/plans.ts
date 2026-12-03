// Offres Vigix : ce que chaque niveau débloque.
export type Plan = 'free' | 'network' | 'protect' | 'complete' | 'enterprise';

export const PLANS: Record<Plan, { features: string[]; maxHosts: number }> = {
  free: { features: [], maxHosts: 3 },
  network: { features: ['network', 'stack'], maxHosts: 0 }, // 0 : illimité
  protect: { features: ['protect', 'stack'], maxHosts: 0 },
  complete: { features: ['network', 'protect', 'stack'], maxHosts: 0 },
  enterprise: { features: ['network', 'protect', 'stack'], maxHosts: 0 }, // Complète, sur plusieurs sites
};

export const MAX_SITES = 500;

export const isPaidPlan = (p: string): p is Exclude<Plan, 'free'> => p in PLANS && p !== 'free';

export const DAY = 24 * 3600;
export const PERIOD = 31 * DAY; // un mois d'abonnement
export const TRIAL = 15 * DAY; // essai à la création du compte
export const TRIAL_PLAN: Plan = 'complete';

// Prix affichés (en euros, par période de 31 jours). Les vrais prix sont ceux de Stripe.
// Entreprise : prix du premier site, puis ENTERPRISE_EXTRA_EUR par site en plus (paliers Stripe).
export const PRICES_EUR: Record<Exclude<Plan, 'free'>, number> = { network: 4, protect: 4, complete: 6, enterprise: 6 };
export const ENTERPRISE_EXTRA_EUR = 4;

/** Sites couverts par un abonnement : un seul, sauf Entreprise (le nombre acheté). */
export const siteAllowance = (plan: Plan, sites: number) => (plan === 'free' ? 0 : plan === 'enterprise' ? Math.max(1, sites) : 1);
