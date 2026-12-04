// Package report tient le registre du mois (disponibilité, incidents, sauvegardes,
// nouveaux appareils, mises à jour en retard) et en tire le rapport mensuel en PDF
// de l'offre Entreprise, envoyé par e-mail le 1er du mois.
package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

// Avail : temps passé joignable ou non par un appareil (en secondes).
type Avail struct {
	Kind string  `json:"kind"` // appareil, agent
	Up   float64 `json:"up"`
	Down float64 `json:"down"`
}

// Percent : disponibilité en %.
func (a Avail) Percent() float64 {
	if a.Up+a.Down == 0 {
		return 100
	}
	return 100 * a.Up / (a.Up + a.Down)
}

// Incident : une période en état critique.
type Incident struct {
	Target string     `json:"target"`
	Check  string     `json:"check"`
	Start  time.Time  `json:"start"`
	End    *time.Time `json:"end,omitempty"`
	Text   string     `json:"text"` // diagnostic, ou message de la mesure
}

// Duration : durée de l'incident (jusqu'à maintenant s'il dure encore).
func (i Incident) Duration(now time.Time) time.Duration {
	if i.End != nil {
		return i.End.Sub(i.Start)
	}
	return now.Sub(i.Start)
}

// Device : appareil arrivé sur le réseau dans le mois.
type Device struct {
	Name  string    `json:"name"`
	Info  string    `json:"info"`
	First time.Time `json:"first"`
}

// Ledger : registre d'un mois.
type Ledger struct {
	Month      string                             `json:"month"` // AAAA-MM
	Site       string                             `json:"site"`
	Avail      map[string]*Avail                  `json:"avail"`
	Incidents  []Incident                         `json:"incidents"`
	Backups    map[string]map[string]check.Status `json:"backups"` // sauvegarde → jour → pire état
	BackupInfo map[string]string                  `json:"backup_info"`
	Devices    []Device                           `json:"devices"`
	Updates    map[string]string                  `json:"updates"` // hôte → message (en retard à la fin du mois)
	Sent       *time.Time                         `json:"sent,omitempty"`
	Updated    time.Time                          `json:"updated"`
}

func newLedger(month, site string) *Ledger {
	return &Ledger{Month: month, Site: site, Avail: map[string]*Avail{}, Backups: map[string]map[string]check.Status{},
		BackupInfo: map[string]string{}, Updates: map[string]string{}, Incidents: []Incident{}, Devices: []Device{}}
}

// Recorder alimente le registre à chaque collecte.
type Recorder struct {
	Dir     string                     // dossier des registres (reports/)
	Site    string                     // nom du site
	Explain func(target string) string // diagnostic d'une panne (peut être nil)
	Now     func() time.Time
	// OnClose est appelé (hors verrou) quand un mois se termine.
	OnClose func(l *Ledger)

	mu    sync.Mutex
	cur   *Ledger
	open  map[string]int // incident en cours → index
	last  time.Time
	saved time.Time
}

const (
	maxStep   = 5 * time.Minute // un trou plus long (agent arrêté) ne compte pas
	keepMonth = 13
	saveEvery = 5 * time.Minute
)

// reachChecks : mesures qui disent qu'un appareil répond.
var reachChecks = map[string]string{"cible": "appareil", "agent": "agent"}

func NewRecorder(dir, site string) *Recorder {
	r := &Recorder{Dir: dir, Site: site, Now: time.Now, open: map[string]int{}}
	return r
}

// load reprend le registre du mois sur le disque (verrou tenu).
func (r *Recorder) load(month string) *Ledger {
	l, err := Load(r.Dir, month)
	if err != nil || l == nil {
		return newLedger(month, r.Site)
	}
	// Incidents restés ouverts : repris s'ils durent encore, fermés sinon.
	for i, in := range l.Incidents {
		if in.End == nil {
			r.open[in.Check+"/"+in.Target] = i
		}
	}
	return l
}

// Load lit le registre d'un mois (nil s'il n'existe pas).
func Load(dir, month string) (*Ledger, error) {
	b, err := os.ReadFile(filepath.Join(dir, month+".json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l := newLedger(month, "")
	if err := json.Unmarshal(b, l); err != nil {
		return nil, err
	}
	return l, nil
}

// Months : registres disponibles, du plus récent au plus ancien.
func Months(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "????-??.json"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// Observe enregistre une collecte.
func (r *Recorder) Observe(results []check.Result) {
	now := r.Now()
	month := now.Format("2006-01")
	var closed *Ledger

	r.mu.Lock()
	if r.cur == nil {
		r.cur = r.load(month)
	}
	if r.cur.Month != month {
		// Fin du mois : on ferme ce qui est ouvert au dernier instant du mois.
		end := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		for _, i := range r.open {
			e := end
			r.cur.Incidents[i].End = &e
		}
		r.open = map[string]int{}
		r.cur.Updated = now
		_ = r.saveLocked(r.cur)
		closed = r.cur
		r.cur = r.load(month)
		r.last = time.Time{}
	}
	l := r.cur
	if l.Site == "" {
		l.Site = r.Site
	}
	step := now.Sub(r.last).Seconds()
	if r.last.IsZero() || now.Sub(r.last) > maxStep || step < 0 {
		step = 0
	}
	r.last = now
	day := now.Format("2006-01-02")

	crit := map[string]bool{}
	updates := map[string]string{}
	for _, res := range results {
		noAlert := res.Labels[check.LabelNoAlert] == "true"
		if kind, ok := reachChecks[res.Check]; ok && !noAlert && res.Status != check.Unknown {
			a := l.Avail[res.Target]
			if a == nil {
				a = &Avail{Kind: kind}
				l.Avail[res.Target] = a
			}
			if res.Status == check.Critical {
				a.Down += step
			} else {
				a.Up += step
			}
		}
		if res.Labels["kind"] == "sauvegarde" || res.Check == "sauvegardes" {
			days := l.Backups[res.Target]
			if days == nil {
				days = map[string]check.Status{}
				l.Backups[res.Target] = days
			}
			if res.Status != check.Unknown && rank(res.Status) > rank(days[day]) {
				days[day] = res.Status
			}
			if res.Check == "sauvegardes" || l.BackupInfo[res.Target] == "" {
				l.BackupInfo[res.Target] = res.Message
			}
		}
		if res.Check == "protect" && strings.HasPrefix(res.Target, "Nouvel appareil ") && !r.seenDevice(res.Target) {
			l.Devices = append(l.Devices, Device{Name: strings.TrimPrefix(res.Target, "Nouvel appareil "),
				Info: res.Message, First: now})
		}
		if res.Check == "mises à jour" && (res.Status == check.Warning || res.Status == check.Critical) {
			updates[strings.TrimPrefix(res.Target, "hôte ")] = res.Message
		}
		if res.Status == check.Critical && !noAlert {
			key := res.Check + "/" + res.Target
			crit[key] = true
			if _, ok := r.open[key]; !ok {
				text := res.Message
				if r.Explain != nil && reachChecks[res.Check] != "" {
					if d := r.Explain(res.Target); d != "" {
						text = d
					}
				}
				l.Incidents = append(l.Incidents, Incident{Target: res.Target, Check: res.Check, Start: now, Text: text})
				r.open[key] = len(l.Incidents) - 1
			}
		}
	}
	for key, i := range r.open {
		if !crit[key] {
			e := now
			l.Incidents[i].End = &e
			delete(r.open, key)
		}
	}
	if len(results) > 0 {
		l.Updates = updates
	}
	l.Updated = now
	if now.Sub(r.saved) >= saveEvery {
		_ = r.saveLocked(l)
	}
	r.mu.Unlock()

	if closed != nil && r.OnClose != nil {
		r.OnClose(closed)
	}
}

func (r *Recorder) seenDevice(target string) bool {
	name := strings.TrimPrefix(target, "Nouvel appareil ")
	for _, d := range r.cur.Devices {
		if d.Name == name {
			return true
		}
	}
	return false
}

// Current : copie du registre du mois en cours.
func (r *Recorder) Current() *Ledger {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur == nil {
		return nil
	}
	b, _ := json.Marshal(r.cur)
	l := newLedger(r.cur.Month, r.cur.Site)
	_ = json.Unmarshal(b, l)
	return l
}

// Get : le registre d'un mois (en cours ou archivé).
func (r *Recorder) Get(month string) (*Ledger, error) {
	if c := r.Current(); c != nil && c.Month == month {
		return c, nil
	}
	return Load(r.Dir, month)
}

// MarkSent note l'envoi du rapport d'un mois.
func (r *Recorder) MarkSent(month string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur != nil && r.cur.Month == month {
		r.cur.Sent = &at
		return r.saveLocked(r.cur)
	}
	l, err := Load(r.Dir, month)
	if err != nil || l == nil {
		return err
	}
	l.Sent = &at
	return r.saveLocked(l)
}

// Flush enregistre le registre en cours (arrêt de l'agent).
func (r *Recorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur != nil {
		_ = r.saveLocked(r.cur)
	}
}

func (r *Recorder) saveLocked(l *Ledger) error {
	if r.Dir == "" {
		return nil
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	path := filepath.Join(r.Dir, l.Month+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	r.saved = r.Now()
	// On garde un peu plus d'un an.
	if ms := Months(r.Dir); len(ms) > keepMonth {
		for _, m := range ms[keepMonth:] {
			os.Remove(filepath.Join(r.Dir, m+".json"))
		}
	}
	return nil
}

func rank(s check.Status) int {
	switch s {
	case check.Critical:
		return 3
	case check.Warning:
		return 2
	case check.OK:
		return 1
	}
	return 0
}

// Month : un rapport disponible.
type Month struct {
	Month   string     `json:"month"`
	Title   string     `json:"title"`
	Current bool       `json:"current"`
	Sent    *time.Time `json:"sent,omitempty"`
}

// List : les rapports disponibles, du plus récent au plus ancien.
func (r *Recorder) List() []Month {
	now := r.Now()
	cur := now.Format("2006-01")
	months := Months(r.Dir)
	if c := r.Current(); c != nil && (len(months) == 0 || months[0] != c.Month) {
		months = append([]string{c.Month}, months...)
	}
	out := []Month{}
	for _, m := range months {
		l, _ := r.Get(m)
		e := Month{Month: m, Title: Title(m), Current: m == cur}
		if l != nil {
			e.Sent = l.Sent
		}
		out = append(out, e)
	}
	return out
}
