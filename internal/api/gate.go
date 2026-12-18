package api

import (
	"encoding/json"
	"net/http"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// featureNames : offres qui incluent chaque fonction (message affiché par l'appli).
var featureNames = map[string]string{
	"network":    "Les flux réseau et la carte du monde sont inclus dans les offres Pro et Entreprise.",
	"protect":    "La sécurité du réseau est incluse dans les offres Pro et Entreprise.",
	"stack":      "La pile d'agents (relève automatique) est incluse dans les offres payantes.",
	"diagnostic": "Le diagnostic des pannes (cause probable en une phrase) est inclus dans les offres payantes.",
	"reports":    "Les rapports mensuels sont inclus dans l'offre Entreprise.",
	"backups":    "Le contrôle approfondi des sauvegardes est inclus dans l'offre Entreprise.",
}

// locked répond 402 si l'offre du site n'inclut pas la fonction. Les demandes du
// hub à ses agents passent : c'est le hub, qui porte la licence, qui décide.
func locked(opt Options, feature string, w http.ResponseWriter, r *http.Request) bool {
	if opt.Feature == nil || opt.Feature(feature) || r.Header.Get(federation.HeaderHub) != "" {
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusPaymentRequired)
	json.NewEncoder(w).Encode(map[string]string{"error": i18n.T(featureNames[feature]), "feature": feature})
	return true
}
