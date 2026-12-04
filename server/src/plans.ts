// Offres Vigix, au nombre d'agents installés. Les appareils surveillés sans agent
// (ping, carte, VM vues par Proxmox, conteneurs) restent illimités dans toutes les offres.
export type Plan = 'free' | 'pro' | 'enterprise';
export type PaidPlan = Exclude<Plan, 'free'>;
export type Period = 'month' | 'year';

export interface PlanDef {
  features: string[];
  included: number; // agents compris dans le prix de base
  priceEur: number; // prix de base par mois
  extraEur: number; // par agent en plus, par mois
  multiSite: boolean; // la réserve d'agents se répartit entre plusieurs sites
}

export const PLANS: Record<Plan, PlanDef> = {
  free: { features: [], included: 3, priceEur: 0, extraEur: 0, multiSite: false },
  // diagnostic : la cause probable d'une panne, en une phrase
  pro: { features: ['network', 'protect', 'stack', 'diagnostic'], included: 5, priceEur: 9, extraEur: 1.5, multiSite: false },
  // Entreprise : plusieurs sites, rapports mensuels, contrôle approfondi des sauvegardes
  enterprise: {
    features: ['network', 'protect', 'stack', 'diagnostic', 'reports', 'backups'],
    included: 10,
    priceEur: 29,
    extraEur: 2,
    multiSite: true,
  },
};

export const PAID_PLANS: PaidPlan[] = ['pro', 'enterprise'];
export const YEAR_MONTHS = 10; // à l'année : 12 mois pour le prix de 10
export const MAX_AGENTS = 5000;
export const MAX_SITES = 500;

// Anciennes offres (avant le passage au nombre d'agents) : lues comme Pro.
const LEGACY: Record<string, PaidPlan> = { network: 'pro', protect: 'pro', complete: 'pro' };

/** Offre payante d'un nom stocké (anciens noms compris), sinon null. */
export function paidPlan(p: string): PaidPlan | null {
  if (p === 'pro' || p === 'enterprise') return p;
  return LEGACY[p] ?? null;
}

export const isPaidPlan = (p: string): p is PaidPlan => p === 'pro' || p === 'enterprise';
export const isPeriod = (p: unknown): p is Period => p === 'month' || p === 'year';

export const DAY = 24 * 3600;
export const PERIOD = 31 * DAY; // un mois (activation manuelle)
export const TRIAL = 15 * DAY; // essai à la création du compte
export const TRIAL_PLAN: PaidPlan = 'pro';

/** Agents réellement couverts : au moins ceux compris dans l'offre. */
export const agentsOf = (plan: PaidPlan, n: number) => Math.min(MAX_AGENTS, Math.max(PLANS[plan].included, Math.floor(n) || 0));

/** Prix affiché (euros) pour un nombre d'agents. Les vrais prix sont ceux de Stripe (paliers). */
export function priceEur(plan: PaidPlan, agents: number, period: Period = 'month'): number {
  const d = PLANS[plan];
  const month = d.priceEur + d.extraEur * (agentsOf(plan, agents) - d.included);
  return Math.round(month * (period === 'year' ? YEAR_MONTHS : 1) * 100) / 100;
}
