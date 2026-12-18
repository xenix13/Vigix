// Package backups fait le contrôle approfondi des sauvegardes (offre Entreprise) :
// pour chaque VM ou tâche, l'âge du dernier point de restauration valide, le nombre
// de points gardés, les tailles et durées anormales, et un historique de 90 jours.
//
// La simple remontée des échecs de sauvegarde reste dans les modules Proxmox et
// Synology (toutes les offres).
package backups

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Point : un point de restauration (ou une exécution, réussie ou non).
type Point struct {
	Target   string        // « VM srv-web (100) », « Sauvegarde « Photos » »
	Source   string        // « Proxmox · nas », « Hyper Backup »
	Time     time.Time     // fin de la sauvegarde
	OK       bool          // false : exécution en échec (pas un point utilisable)
	Size     int64         // octets (0 : inconnue)
	Duration time.Duration // 0 : inconnue
	Verified string        // « ok », « failed » ou vide (non vérifié)
}

// Source : d'où viennent les points (Proxmox, Hyper Backup…).
type Source interface {
	Points(ctx context.Context) ([]Point, error)
}

// SourceFunc adapte une fonction.
type SourceFunc func(ctx context.Context) ([]Point, error)

func (f SourceFunc) Points(ctx context.Context) ([]Point, error) { return f(ctx) }

// Day : état d'une sauvegarde un jour donné (le dernier relevé du jour).
type Day struct {
	Date   string       `json:"date"` // AAAA-MM-JJ
	Status check.Status `json:"status"`
	AgeH   float64      `json:"age_h"`  // âge du dernier point valide, en heures (-1 : aucun)
	Points int          `json:"points"` // points valides gardés
	Size   int64        `json:"size,omitempty"`
}

// Item : la vue d'une sauvegarde.
type Item struct {
	Target         string       `json:"target"`
	Source         string       `json:"source"`
	Status         check.Status `json:"status"`
	Message        string       `json:"message"`
	Last           *time.Time   `json:"last,omitempty"` // dernier point valide
	AgeH           float64      `json:"age_h"`
	Points         int          `json:"points"`
	Oldest         *time.Time   `json:"oldest,omitempty"`
	Size           int64        `json:"size,omitempty"`
	MedianSize     int64        `json:"median_size,omitempty"`
	Duration       float64      `json:"duration_s,omitempty"`
	MedianDuration float64      `json:"median_duration_s,omitempty"`
	Failures       int          `json:"failures"` // échecs depuis le dernier point valide
	Anomalies      []string     `json:"anomalies,omitempty"`
	History        []Day        `json:"history"`
}

const (
	keepDays = 90
	refresh  = 15 * time.Minute // les stockages ne sont relus que tous les quarts d'heure
)

// Audit est le module « sauvegardes ».
type Audit struct {
	Sources []Source
	MaxAge  time.Duration // au-delà : avertissement ; 3× : critique (défaut 26 h)
	Path    string        // historique sur disque (vide : en mémoire)
	Now     func() time.Time

	mu      sync.Mutex
	items   []Item
	errs    []string
	fetched time.Time
	saved   time.Time
	hist    map[string][]Day
}

func New(path string, maxAge time.Duration, sources ...Source) *Audit {
	if maxAge <= 0 {
		maxAge = 26 * time.Hour
	}
	a := &Audit{Sources: sources, MaxAge: maxAge, Path: path, Now: time.Now, hist: map[string][]Day{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &a.hist)
		}
	}
	return a
}

func (a *Audit) Name() string { return "sauvegardes" }
func (a *Audit) Detect() bool { return len(a.Sources) > 0 }

// Run relit les points (au plus tous les quarts d'heure) et renvoie une mesure par sauvegarde.
func (a *Audit) Run(ctx context.Context) ([]check.Result, error) {
	now := a.Now()
	a.mu.Lock()
	stale := a.fetched.IsZero() || now.Sub(a.fetched) >= refresh
	a.mu.Unlock()
	if stale {
		var all []Point
		var errs []string
		for _, s := range a.Sources {
			p, err := s.Points(ctx)
			if err != nil {
				errs = append(errs, err.Error())
			}
			all = append(all, p...)
		}
		items := Analyze(all, now, a.MaxAge)
		a.mu.Lock()
		a.items, a.errs, a.fetched = items, errs, now
		a.record(now)
		a.mu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []check.Result
	for _, it := range a.items {
		out = append(out, check.Result{Check: a.Name(), Target: it.Target, Time: now, Status: it.Status,
			Value: round(it.AgeH), Unit: "h", Message: it.Message,
			Labels: map[string]string{"kind": "sauvegarde", "source": it.Source}})
	}
	for _, e := range a.errs {
		out = append(out, check.Result{Check: a.Name(), Target: "lecture des sauvegardes", Time: now,
			Status: check.Unknown, Message: e})
	}
	return out, nil
}

// Items : la vue détaillée, avec l'historique.
func (a *Audit) Items() []Item {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Item, len(a.items))
	for i, it := range a.items {
		it.History = append([]Day(nil), a.hist[it.Target]...)
		out[i] = it
	}
	return out
}

// record met à jour le relevé du jour et l'enregistre (verrou tenu).
func (a *Audit) record(now time.Time) {
	date := now.Format("2006-01-02")
	limit := now.AddDate(0, 0, -keepDays).Format("2006-01-02")
	live := map[string]bool{}
	for _, it := range a.items {
		live[it.Target] = true
		d := Day{Date: date, Status: it.Status, AgeH: round(it.AgeH), Points: it.Points, Size: it.Size}
		h := a.hist[it.Target]
		if n := len(h); n > 0 && h[n-1].Date == date {
			// Le pire état du jour reste : un échec à 3 h ne s'efface pas à 10 h.
			if rank(h[n-1].Status) > rank(d.Status) {
				d.Status = h[n-1].Status
			}
			h[n-1] = d
		} else {
			h = append(h, d)
		}
		for len(h) > 0 && h[0].Date < limit {
			h = h[1:]
		}
		a.hist[it.Target] = h
	}
	for t, h := range a.hist { // sauvegardes disparues : gardées jusqu'à la fin de leur historique
		if !live[t] && (len(h) == 0 || h[len(h)-1].Date < limit) {
			delete(a.hist, t)
		}
	}
	if a.Path == "" || now.Sub(a.saved) < refresh {
		return
	}
	if b, err := json.Marshal(a.hist); err == nil {
		tmp := a.Path + ".tmp"
		if os.MkdirAll(filepath.Dir(a.Path), 0o755) == nil && os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, a.Path) == nil {
			a.saved = now
		}
	}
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

// Analyze regroupe les points par sauvegarde et juge chacune.
func Analyze(points []Point, now time.Time, maxAge time.Duration) []Item {
	by := map[string][]Point{}
	for _, p := range points {
		by[p.Target] = append(by[p.Target], p)
	}
	var out []Item
	for target, ps := range by {
		sort.Slice(ps, func(i, j int) bool { return ps[i].Time.Before(ps[j].Time) })
		out = append(out, judge(target, ps, now, maxAge))
	}
	sort.Slice(out, func(i, j int) bool {
		if rank(out[i].Status) != rank(out[j].Status) {
			return rank(out[i].Status) > rank(out[j].Status)
		}
		return out[i].Target < out[j].Target
	})
	return out
}

func judge(target string, ps []Point, now time.Time, maxAge time.Duration) Item {
	it := Item{Target: target, Source: ps[len(ps)-1].Source, Status: check.OK, AgeH: -1}
	var valid []Point
	for _, p := range ps {
		if p.OK && p.Verified != "failed" {
			valid = append(valid, p)
		}
	}
	// Échecs depuis le dernier point valide.
	for i := len(ps) - 1; i >= 0 && !(ps[i].OK && ps[i].Verified != "failed"); i-- {
		it.Failures++
	}
	worse := func(s check.Status, msg string) {
		if rank(s) > rank(it.Status) {
			it.Status = s
		}
		it.Anomalies = append(it.Anomalies, msg)
	}

	if len(valid) == 0 {
		it.Status = check.Critical
		it.Message = i18n.T("Aucun point de restauration valide")
		if it.Failures > 0 {
			it.Message += fmt.Sprintf(i18n.T(" (%d échec(s))"), it.Failures)
		}
		return it
	}
	last := valid[len(valid)-1]
	t, first := last.Time, valid[0].Time
	it.Last, it.Oldest, it.Points = &t, &first, len(valid)
	it.AgeH = now.Sub(last.Time).Hours()
	it.Size, it.Duration = last.Size, last.Duration.Seconds()

	switch age := now.Sub(last.Time); {
	case age > 3*maxAge:
		worse(check.Critical, i18n.T("dernier point valide trop ancien (")+ago(age)+")")
	case age > maxAge:
		worse(check.Warning, i18n.T("dernier point valide en retard (")+ago(age)+")")
	}
	if it.Failures > 0 {
		worse(check.Warning, fmt.Sprintf(i18n.T("%d échec(s) depuis le dernier point valide"), it.Failures))
	}
	if ps[len(ps)-1].Verified == "failed" {
		worse(check.Warning, i18n.T("la vérification du dernier point a échoué"))
	}

	// Taille et durée comparées aux précédentes (au moins 3 pour juger).
	prev := valid[:len(valid)-1]
	if sizes := collect(prev, func(p Point) float64 { return float64(p.Size) }); len(sizes) >= 3 && last.Size > 0 {
		m := median(sizes)
		it.MedianSize = int64(m)
		switch r := float64(last.Size) / m; {
		case r < 0.5:
			worse(check.Warning, fmt.Sprintf(i18n.T("taille anormalement faible (%s, habituellement %s)"), Bytes(last.Size), Bytes(int64(m))))
		case r > 2:
			worse(check.Warning, fmt.Sprintf(i18n.T("taille anormalement élevée (%s, habituellement %s)"), Bytes(last.Size), Bytes(int64(m))))
		}
	}
	if durs := collect(prev, func(p Point) float64 { return p.Duration.Seconds() }); len(durs) >= 3 && last.Duration > 0 {
		m := median(durs)
		it.MedianDuration = m
		if last.Duration.Seconds() > 3*m && last.Duration > 5*time.Minute {
			worse(check.Warning, fmt.Sprintf(i18n.T("durée anormale (%s, habituellement %s)"),
				dur(last.Duration), dur(time.Duration(m)*time.Second)))
		}
	}

	parts := []string{fmt.Sprintf(i18n.T("Dernier point il y a %s · %d point(s) depuis le %s"), ago(now.Sub(last.Time)),
		len(valid), first.Format("02/01"))}
	if last.Size > 0 {
		parts = append(parts, Bytes(last.Size))
	}
	if len(it.Anomalies) > 0 {
		parts = append(parts, strings.Join(it.Anomalies, " ; "))
	}
	it.Message = strings.Join(parts, " · ")
	return it
}

func collect(ps []Point, f func(Point) float64) []float64 {
	var out []float64
	for _, p := range ps {
		if v := f(p); v > 0 {
			out = append(out, v)
		}
	}
	return out
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if n := len(s); n%2 == 1 {
		return s[n/2]
	} else {
		return (s[n/2-1] + s[n/2]) / 2
	}
}

func round(v float64) float64 {
	if v < 0 {
		return v
	}
	return float64(int64(v*10+0.5)) / 10
}

func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf(i18n.T("%d jours"), int(d.Hours()/24))
}

func dur(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Minutes()+0.5))
	}
	return fmt.Sprintf("%d h %02d", int(d.Hours()), int(d.Minutes())%60)
}

// Bytes : taille lisible (Go, Mo…).
func Bytes(b int64) string {
	f := float64(b)
	for _, u := range []string{"o", "Ko", "Mo", "Go", "To"} {
		if f < 1000 || u == "To" {
			if u == "o" {
				return fmt.Sprintf("%d %s", b, i18n.Unit(u))
			}
			return i18n.Decimal(fmt.Sprintf("%.1f", f)) + " " + i18n.Unit(u)
		}
		f /= 1000
	}
	return ""
}
