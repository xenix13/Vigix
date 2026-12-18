package logs

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Rule est une règle d'alerte sur les journaux.
type Rule struct {
	Name      string
	Query     string   // recherche (niveau:, hôte:, mots)
	Any       []string // au moins un de ces textes
	Threshold int
	Window    time.Duration
	Warning   bool
}

// DefaultRules : ce qui mérite d'être prévenu sans rien régler.
func DefaultRules() []Rule {
	return []Rule{
		{Name: "Message critique", Query: "niveau:critique", Threshold: 1, Window: 15 * time.Minute},
		{Name: "Échecs de connexion répétés", Any: []string{
			"échec d'ouverture de session", "an account failed to log on", "failed password",
			"authentication failure", "invalid user", "échec de l'authentification",
		}, Threshold: 10, Window: 5 * time.Minute, Warning: true},
		{Name: "Sauvegarde échouée", Query: "niveau:erreur+", Any: []string{
			"backup", "sauvegarde", "vzdump", "hyper backup", "veeam",
		}, Threshold: 1, Window: time.Hour},
	}
}

type hit struct {
	t    int64
	host string
	msg  string
}

type ruleState struct {
	Rule
	q    Query
	any  []string
	hits []hit
}

// Watcher compte les lignes qui correspondent aux règles et les présente comme
// des mesures (module « journaux ») : alertes, coupure depuis l'appli et
// retour à la normale passent par le même chemin que les autres modules.
type Watcher struct {
	mu    sync.Mutex
	rules []*ruleState
	now   func() time.Time
}

// Watch s'abonne aux nouvelles lignes du stockage.
func Watch(ctx context.Context, s *Store, rules []Rule) *Watcher {
	w := &Watcher{now: time.Now}
	for _, r := range rules {
		if r.Threshold <= 0 {
			r.Threshold = 1
		}
		if r.Window <= 0 {
			r.Window = 15 * time.Minute
		}
		rs := &ruleState{Rule: r, q: Parse(r.Query)}
		for _, a := range r.Any {
			rs.any = append(rs.any, strings.ToLower(a))
		}
		w.rules = append(w.rules, rs)
	}
	if s != nil {
		c, stop := s.Subscribe()
		go func() {
			defer stop()
			for {
				select {
				case <-ctx.Done():
					return
				case e := <-c:
					w.Observe(e)
				}
			}
		}()
	}
	return w
}

// Observe compte une ligne.
func (w *Watcher) Observe(e Entry) {
	now := w.now().UnixMilli()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, r := range w.rules {
		if e.T < now-r.Window.Milliseconds() || !r.q.Match(&e) || !r.matchAny(&e) {
			continue
		}
		r.hits = append(r.hits, hit{e.T, e.H, e.M})
		if len(r.hits) > 5000 {
			r.hits = r.hits[len(r.hits)-5000:]
		}
	}
}

func (r *ruleState) matchAny(e *Entry) bool {
	if len(r.any) == 0 {
		return true
	}
	hay := strings.ToLower(e.M + " " + e.S)
	for _, a := range r.any {
		if strings.Contains(hay, a) {
			return true
		}
	}
	return false
}

func (w *Watcher) Name() string { return "journaux" }
func (w *Watcher) Detect() bool { return true }

// Run renvoie une mesure par règle : en alerte tant que le seuil est atteint sur la période.
func (w *Watcher) Run(context.Context) ([]check.Result, error) {
	now := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]check.Result, 0, len(w.rules))
	for _, r := range w.rules {
		from := now.Add(-r.Window).UnixMilli()
		keep := r.hits[:0]
		for _, h := range r.hits {
			if h.t >= from {
				keep = append(keep, h)
			}
		}
		r.hits = keep
		res := check.Result{Check: "journaux", Target: r.Name, Status: check.OK, Time: now,
			Value: float64(len(keep)), Message: fmt.Sprintf(i18n.T("Rien à signaler (%s)"), window(r.Window))}
		if len(keep) >= r.Threshold {
			res.Status = check.Critical
			if r.Warning {
				res.Status = check.Warning
			}
			hosts := map[string]int{}
			for _, h := range keep {
				hosts[h.host]++
			}
			names := make([]string, 0, len(hosts))
			for h := range hosts {
				names = append(names, h)
			}
			sort.Slice(names, func(i, j int) bool { return hosts[names[i]] > hosts[names[j]] })
			last := keep[len(keep)-1]
			msg := last.msg
			if len(msg) > 160 {
				msg = msg[:160] + "…"
			}
			lines := i18n.T("1 ligne")
			if len(keep) > 1 {
				lines = fmt.Sprintf(i18n.T("%d lignes"), len(keep))
			}
			res.Message = fmt.Sprintf(i18n.T("%s en %s sur %s · dernière : %s"), lines, window(r.Window), strings.Join(names, ", "), msg)
			res.Labels = map[string]string{"hosts": strings.Join(names, ","), "query": r.Query}
		}
		out = append(out, res)
	}
	return out, nil
}

func window(d time.Duration) string {
	if d >= time.Hour && d%time.Hour == 0 {
		return fmt.Sprintf("%d h", int(d/time.Hour))
	}
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d/time.Second))
	}
	return fmt.Sprintf("%d min", int(d/time.Minute))
}
