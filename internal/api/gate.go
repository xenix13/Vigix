package api

import (
	"encoding/json"
	"net/http"

	"github.com/xenix13/vigix/internal/federation"
)

// featureNames : offres qui incluent chaque fonction (message affiché par l'appli).
var featureNames = map[string]string{
	"network": "Les flux réseau et la carte du monde sont inclus dans les offres Network, Complète et Entreprise.",
	"protect": "La sécurité du réseau est incluse dans les offres Protect, Complète et Entreprise.",
	"stack":   "La pile d'agents (relève automatique) est incluse dans les offres payantes.",
}

// locked répond 402 si l'offre du site n'inclut pas la fonction. Les demandes du
// hub à ses agents passent : c'est le hub, qui porte la licence, qui décide.
func locked(opt Options, feature string, w http.ResponseWriter, r *http.Request) bool {
	if opt.Feature == nil || opt.Feature(feature) || r.Header.Get(federation.HeaderHub) != "" {
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusPaymentRequired)
	json.NewEncoder(w).Encode(map[string]string{"error": featureNames[feature], "feature": feature})
	return true
}
