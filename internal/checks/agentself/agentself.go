// Package agentself publie ce que l'agent coûte à la machine : processeur
// (le sien et celui des commandes qu'il lance) et mémoire. Visible dans
// l'appli comme n'importe quel élément surveillé, avec son historique.
package agentself

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

// Name du module.
const Name = "vigix"

// Seuils : au-delà, l'agent se signale lui-même (fuite, boucle).
const (
	warnCPU = 20.0 // % d'un cœur, en moyenne sur 10 minutes (une commande longue
	// comme la recherche Windows Update est comptée d'un coup quand elle se termine)
	window  = 10 * time.Minute
	warnMem = 512 // Mo
	// startup : les premières minutes (premier inventaire du réseau, téléchargement des
	// bases, premières collectes) coûtent beaucoup sans être un problème : la moyenne
	// sur 10 min qui déclenche l'alerte ne commence qu'après.
	startup = 5 * time.Minute
)

type sample struct {
	at  time.Time
	cpu time.Duration
}

type Self struct {
	mu      sync.Mutex
	hist    []sample
	prev    selfstat.Usage
	at      time.Time
	now     func() time.Time
	read    func() selfstat.Usage
	started time.Time
}

func New() *Self {
	return &Self{now: time.Now, read: selfstat.Now, at: selfstat.Started, started: selfstat.Started}
}

func (*Self) Name() string { return Name }
func (*Self) Detect() bool { return true }

func (s *Self) Run(context.Context) ([]check.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now, u := s.now(), s.read()
	dt := now.Sub(s.at)
	if dt <= 0 {
		dt = time.Second
	}
	pct := func(d time.Duration) float64 { return float64(d) / float64(dt) * 100 }
	own, kids := pct(u.Own-s.prev.Own), pct(u.Children-s.prev.Children)
	total := own + kids
	up := now.Sub(selfstat.Started)
	avg := 0.0
	if up > 0 {
		avg = float64(u.Own+u.Children) / float64(up) * 100
	}
	// Commandes les plus coûteuses sur la période.
	type cmdCost struct {
		name string
		pct  float64
	}
	var costs []cmdCost
	for name, d := range u.ByCmd {
		if p := pct(d - s.prev.ByCmd[name]); p >= 0.05 {
			costs = append(costs, cmdCost{name, p})
		}
	}
	sort.Slice(costs, func(i, j int) bool { return costs[i].pct > costs[j].pct })
	var top []string
	for i, c := range costs {
		if i == 3 {
			break
		}
		top = append(top, c.name+" "+fr(c.pct)+" %")
	}
	s.prev, s.at = u, now

	cpu := check.Result{Check: Name, Target: "processeur", Time: now, Status: check.OK, Value: round(total), Unit: "%",
		// Pas d'étiquette « agent » : elle désigne la machine d'origine d'un résultat.
		Labels: map[string]string{"cpu_agent": fr(own), "cpu_commandes": fr(kids), "cpu_moyenne": fr(avg)}}
	cpu.Message = fmt.Sprintf(i18n.T("%s %% d'un cœur (agent %s %%, commandes %s %%)"), fr(total), fr(own), fr(kids))
	if len(top) > 0 {
		cpu.Message += " · " + strings.Join(top, ", ")
		cpu.Labels["cpu_top"] = strings.Join(top, ", ")
	}
	cpu.Message += i18n.T(" · moyenne depuis le démarrage ") + fr(avg) + " %"
	// Alerte sur la moyenne des 10 dernières minutes, pas sur un pic isolé.
	if now.Sub(s.started) >= startup {
		s.hist = append(s.hist, sample{now, u.Own + u.Children})
	}
	for len(s.hist) > 2 && now.Sub(s.hist[1].at) >= window {
		s.hist = s.hist[1:]
	}
	if len(s.hist) > 0 && now.Sub(s.hist[0].at) >= window { // rien pendant le démarrage
		old := s.hist[0]
		if w := float64(u.Own+u.Children-old.cpu) / float64(now.Sub(old.at)) * 100; w >= warnCPU {
			cpu.Status = check.Warning
			cpu.Message = i18n.T("consomme beaucoup : ") + fr(w) + i18n.T(" % d'un cœur sur 10 min · ") + cpu.Message
		}
	}

	mb := float64(u.RSS) / (1 << 20)
	mem := check.Result{Check: Name, Target: "mémoire", Time: now, Status: check.OK, Value: round(mb), Unit: "Mo",
		Message: fmt.Sprintf(i18n.T("%s Mo utilisés par l'agent"), fr(mb))}
	if mb >= warnMem {
		mem.Status = check.Warning
	}
	return []check.Result{cpu, mem}, nil
}

func round(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// fr : un chiffre après la virgule, à la française.
func fr(v float64) string {
	if v < 0 {
		v = 0
	}
	s := fmt.Sprintf("%.1f", v)
	if v >= 10 {
		s = fmt.Sprintf("%.0f", v)
	}
	return i18n.Decimal(s)
}
