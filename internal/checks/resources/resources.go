// Package resources mesure CPU, RAM, disques et charge de l'hôte.
// Les lectures dépendent du système : resources_linux.go et resources_windows.go.
package resources

import (
	"context"
	"fmt"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Resources est le module de ressources système.
type Resources struct {
	DiskPaths []string // Linux : points de montage surveillés ; Windows : tous les disques fixes
}

// New crée le module ; sous Linux, "/" est surveillé par défaut.
func New(paths ...string) *Resources {
	if len(paths) == 0 {
		paths = []string{"/"}
	}
	return &Resources{DiskPaths: paths}
}

func (r *Resources) Name() string { return "resources" }

func (r *Resources) Detect() bool { return supported() }

// disk est l'occupation d'un disque ou d'un point de montage.
type disk struct {
	Name string
	Used float64 // %
	Err  error
}

func (r *Resources) Run(ctx context.Context) ([]check.Result, error) {
	now := time.Now()
	var out []check.Result

	if cpu, err := cpuPercent(ctx); err == nil {
		out = append(out, check.Result{Check: r.Name(), Target: "cpu", Value: round(cpu), Unit: "%",
			Status: check.Thresholds(cpu, 85, 95), Message: fmt.Sprintf(i18n.T("CPU à %.0f %%"), cpu), Time: now})
	}

	if mem, err := memPercent(); err == nil {
		out = append(out, check.Result{Check: r.Name(), Target: "ram", Value: round(mem), Unit: "%",
			Status: check.Thresholds(mem, 85, 95), Message: fmt.Sprintf(i18n.T("RAM utilisée à %.0f %%"), mem), Time: now})
	}

	for _, d := range disks(r.DiskPaths) {
		if d.Err != nil {
			out = append(out, check.Result{Check: r.Name(), Target: "disque " + d.Name, Status: check.Unknown,
				Message: i18n.T("Impossible de lire ") + d.Name + " : " + d.Err.Error(), Time: now})
			continue
		}
		out = append(out, check.Result{Check: r.Name(), Target: "disque " + d.Name, Value: round(d.Used), Unit: "%",
			Status: check.Thresholds(d.Used, 85, 95), Message: fmt.Sprintf(i18n.T("Disque %s rempli à %.0f %%"), d.Name, d.Used), Time: now})
	}

	if res, ok := load(now); ok {
		out = append(out, res)
	}
	return out, nil
}

func round(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
