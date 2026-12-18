// Package diagnose explique une panne en une phrase : depuis quand l'appareil
// ne répond plus, l'équipement dont il dépend s'il est tombé avant lui, le
// dernier journal utile et le nombre d'appareils touchés.
//
//	« NAS ne répond plus depuis 14 h 02 ; cause probable : Switch bureau, dont il
//	  dépend, est tombé à 14 h 01 ; 6 appareils derrière Switch bureau sont touchés. »
package diagnose

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/logs"
)

// Vérifications qui disent qu'un appareil « ne répond plus ».
var reachChecks = map[string]bool{"cible": true, "agent": true}

const (
	logWindow = 10 * time.Minute // journaux retenus avant une panne
	logKeep   = 30 * time.Minute
	logMax    = 2000
)

// Mots qui rendent une ligne de journal utile même sans niveau d'erreur.
var clues = []string{"reboot", "restart", "redémarr", "shutdown", "arrêt", "link down", "link is down",
	"power", "panic", "oom", "out of memory", "kernel", "watchdog", "stp", "loop", "boucle"}

// Incident : un appareil qui ne répond plus, avec son explication.
type Incident struct {
	Target string    `json:"target"`
	Since  time.Time `json:"since"`
	Cause  string    `json:"cause,omitempty"` // équipement en amont tombé avant lui
	Impact int       `json:"impact"`          // appareils en aval qui ne répondent plus
	Text   string    `json:"text"`
}

// Engine suit les pannes et les journaux récents.
type Engine struct {
	Uplinks func() map[string]string // appareil → équipement sur lequel il est branché
	Now     func() time.Time
	Loc     *time.Location

	mu     sync.Mutex
	since  map[string]time.Time // nœud → début de la panne
	recent []logs.Entry
}

func New(uplinks func() map[string]string) *Engine {
	return &Engine{Uplinks: uplinks, Now: time.Now, Loc: time.Local,
		since: map[string]time.Time{}}
}

// node : nom de l'appareil sur la carte (« agent nas » → « nas »).
func node(r check.Result) string { return strings.TrimPrefix(r.Target, "agent ") }

// Observe enregistre une collecte.
func (e *Engine) Observe(results []check.Result) {
	now := e.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	down := map[string]bool{}
	for _, r := range results {
		// Seulement les éléments surveillés : un poste ou un téléphone éteint n'est pas une panne.
		if !reachChecks[r.Check] || r.Labels[check.LabelNoAlert] == "true" {
			continue
		}
		n := node(r)
		if r.Status == check.Critical {
			down[n] = true
			if _, ok := e.since[n]; !ok {
				e.since[n] = now
			}
		}
	}
	for n := range e.since {
		if !down[n] {
			delete(e.since, n)
		}
	}
}

// AddLog retient une ligne de journal (erreurs et indices de redémarrage).
func (e *Engine) AddLog(l logs.Entry) {
	if l.L > 3 && !hasClue(l.M) {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recent = append(e.recent, l)
	cut := e.Now().Add(-logKeep).UnixMilli()
	i := 0
	for i < len(e.recent) && (e.recent[i].T < cut || len(e.recent)-i > logMax) {
		i++
	}
	e.recent = e.recent[i:]
}

// Follow lit les journaux en continu (jusqu'à la fermeture du canal).
func (e *Engine) Follow(ch <-chan logs.Entry) {
	for l := range ch {
		e.AddLog(l)
	}
}

func hasClue(m string) bool {
	m = strings.ToLower(m)
	for _, c := range clues {
		if strings.Contains(m, c) {
			return true
		}
	}
	return false
}

// Explain renvoie la phrase pour un appareil (vide s'il répond).
func (e *Engine) Explain(target string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := strings.TrimPrefix(target, "agent ")
	if _, ok := e.since[n]; !ok {
		return ""
	}
	return e.incident(n, e.uplinks()).Text
}

// Incidents : toutes les pannes en cours, causes d'abord.
func (e *Engine) Incidents() []Incident {
	e.mu.Lock()
	defer e.mu.Unlock()
	up := e.uplinks()
	var out []Incident
	for n := range e.since {
		out = append(out, e.incident(n, up))
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Cause == "") != (out[j].Cause == "") {
			return out[i].Cause == ""
		}
		if out[i].Impact != out[j].Impact {
			return out[i].Impact > out[j].Impact
		}
		return out[i].Since.Before(out[j].Since)
	})
	return out
}

func (e *Engine) uplinks() map[string]string {
	if e.Uplinks == nil {
		return nil
	}
	return e.Uplinks()
}

func (e *Engine) incident(n string, up map[string]string) Incident {
	in := Incident{Target: n, Since: e.since[n]}
	// Cause : l'équipement le plus haut, en amont, tombé au plus tard en même temps.
	root := n
	seen := map[string]bool{n: true}
	for p := up[n]; p != "" && !seen[p]; p = up[p] {
		seen[p] = true
		if t, ok := e.since[p]; ok && !t.After(in.Since) {
			root = p
		}
	}
	if root != n {
		in.Cause = root
	}
	in.Impact = e.below(root, up)

	parts := []string{fmt.Sprintf(i18n.T("%s ne répond plus depuis %s"), n, e.clock(in.Since))}
	if in.Cause != "" {
		parts = append(parts, fmt.Sprintf(i18n.T("cause probable : %s, dont il dépend, est tombé à %s"),
			root, e.clock(e.since[root])))
	}
	if l, ok := e.clue(root, e.since[root]); ok {
		who := ""
		switch {
		case !strings.EqualFold(strings.Split(l.H, ".")[0], root) && l.H != "":
			who = " (" + l.H + ")" // ligne d'un autre équipement qui le cite
		case in.Cause != "":
			who = " de " + root
		}
		parts = append(parts, fmt.Sprintf(i18n.T("dernier journal%s à %s : « %s »"), who,
			e.clock(time.UnixMilli(l.T)), short(l.M, 90)))
	}
	switch {
	case in.Impact == 1:
		parts = append(parts, fmt.Sprintf(i18n.T("1 appareil derrière %s est touché"), root))
	case in.Impact > 1:
		parts = append(parts, fmt.Sprintf(i18n.T("%d appareils derrière %s sont touchés"), in.Impact, root))
	}
	in.Text = strings.Join(parts, " ; ") + "."
	return in
}

// below : appareils en aval de root qui ne répondent plus.
func (e *Engine) below(root string, up map[string]string) int {
	count := 0
	for child := range e.since {
		if child == root {
			continue
		}
		seen := map[string]bool{child: true}
		for p := up[child]; p != "" && !seen[p]; p = up[p] {
			seen[p] = true
			if p == root {
				count++
				break
			}
		}
	}
	return count
}

// clue : la ligne de journal la plus récente qui concerne l'appareil, juste avant
// (ou au moment de) la panne. Les indices de redémarrage passent avant les erreurs.
func (e *Engine) clue(n string, since time.Time) (logs.Entry, bool) {
	from, to := since.Add(-logWindow).UnixMilli(), since.Add(time.Minute).UnixMilli()
	low := strings.ToLower(n)
	var best logs.Entry
	found, bestClue := false, false
	for _, l := range e.recent {
		if l.T < from || l.T > to {
			continue
		}
		host := strings.ToLower(strings.Split(l.H, ".")[0])
		if host != low && !strings.Contains(strings.ToLower(l.M), low) {
			continue
		}
		c := hasClue(l.M)
		if !found || (c && !bestClue) || (c == bestClue && l.T >= best.T) {
			best, found, bestClue = l, true, c
		}
	}
	return best, found
}

func (e *Engine) clock(t time.Time) string {
	if e.Loc != nil {
		t = t.In(e.Loc)
	}
	s := t.Format("15 h 04")
	if d := e.Now().Sub(t); d > 20*time.Hour {
		s = t.Format("02/01") + " à " + s
	}
	return s
}

func short(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
