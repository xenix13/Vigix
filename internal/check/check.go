// Package check définit le contrat commun à tous les modules de supervision.
package check

import (
	"context"
	"time"
)

// Status est l'état d'une mesure.
type Status string

const (
	OK       Status = "ok"
	Warning  Status = "warning"
	Critical Status = "critical"
	Unknown  Status = "unknown"
)

// Result est une mesure remontée par un module.
type Result struct {
	Check   string            `json:"check"`            // module d'origine (ex. "docker")
	Target  string            `json:"target"`           // objet mesuré (ex. "cpu", "conteneur plex")
	Status  Status            `json:"status"`           // ok / warning / critical / unknown
	Value   float64           `json:"value,omitempty"`  // valeur numérique éventuelle
	Unit    string            `json:"unit,omitempty"`   // unité de Value (%, s...)
	Message string            `json:"message"`          // phrase lisible par un humain
	Labels  map[string]string `json:"labels,omitempty"` // infos complémentaires
	Time    time.Time         `json:"time"`
}

// LabelNoAlert, posé dans Labels avec la valeur "true", exclut un résultat des alertes.
const LabelNoAlert = "no_alert"

// Check est implémenté par chaque module (ressources, Docker, Proxmox, SMART...).
type Check interface {
	// Name renvoie le nom court du module.
	Name() string
	// Detect indique si la technologie est présente sur l'hôte.
	Detect() bool
	// Run effectue les mesures.
	Run(ctx context.Context) ([]Result, error)
}

// Thresholds convertit un pourcentage en statut selon deux seuils.
func Thresholds(pct, warn, crit float64) Status {
	switch {
	case pct >= crit:
		return Critical
	case pct >= warn:
		return Warning
	default:
		return OK
	}
}
