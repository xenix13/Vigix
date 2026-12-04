package main

import (
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/license"
)

// planChecks : modules réservés à une fonction payante (les journaux et leurs
// alertes restent dans l'offre gratuite).
var planChecks = map[string]string{"protect": "protect", "sauvegardes": "backups"}

// applyPlan retire les mesures des modules que l'offre en vigueur n'inclut pas.
// Sans licence chargée (API désactivée), rien n'est bridé : pas d'appli, rien à vendre.
func applyPlan(results []check.Result, lic *license.Store) []check.Result {
	if lic == nil {
		return results
	}
	st := lic.Status(time.Now())
	out := results[:0]
	for _, r := range results {
		if f, ok := planChecks[r.Check]; ok && !st.Has(f) {
			if r.Check != "protect" || r.Labels["locked"] != "true" { // le résumé « non inclus » reste visible
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// memberLimit : agents que le hub interroge en plus de lui-même (-1 : illimité).
// La licence du site porte son nombre d'agents, hub compris.
func memberLimit(lic *license.Store) int {
	n := lic.Status(time.Now()).MaxHosts
	if n <= 0 {
		return -1
	}
	return n - 1
}
