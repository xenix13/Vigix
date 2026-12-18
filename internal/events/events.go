// Package events garde l'historique des incidents : chaque alerte ouvre un
// incident (avec l'heure où le problème a vraiment commencé), le retour à la
// normale le ferme. Gardé 90 jours sur le disque, dans toutes les offres.
package events

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/check"
)

const (
	keep = 90 * 24 * time.Hour
	max  = 5000
)

// Event : un incident, en cours (End vide) ou terminé.
type Event struct {
	ID      int64        `json:"id"`
	Check   string       `json:"check"`
	Target  string       `json:"target"`
	Status  check.Status `json:"status"` // le pire état atteint
	Message string       `json:"message"`
	Start   time.Time    `json:"start"`
	End     *time.Time   `json:"end,omitempty"`
}

// Log : l'historique d'un agent.
type Log struct {
	Path string
	Now  func() time.Time

	mu     sync.Mutex
	events []Event
	next   int64
}

func New(path string) *Log {
	l := &Log{Path: path, Now: time.Now}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &l.events)
	}
	for _, e := range l.events {
		if e.ID >= l.next {
			l.next = e.ID + 1
		}
	}
	return l
}

func rank(s check.Status) int {
	switch s {
	case check.Critical:
		return 2
	case check.Warning:
		return 1
	}
	return 0
}

// Record ouvre, aggrave ou ferme un incident d'après une notification.
func (l *Log) Record(n alert.Notification) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	when := n.Since
	if when.IsZero() || when.After(now) {
		when = now
	}
	open := -1
	for i := len(l.events) - 1; i >= 0; i-- {
		if e := l.events[i]; e.End == nil && e.Check == n.Check && e.Target == n.Target {
			open = i
			break
		}
	}
	switch {
	case n.Recovery && open >= 0:
		l.events[open].End = &when
	case n.Recovery:
		return // incident d'avant l'historique
	case open >= 0:
		e := &l.events[open]
		if rank(n.Status) >= rank(e.Status) {
			e.Status, e.Message = n.Status, n.Message
		}
	default:
		l.events = append(l.events, Event{ID: l.next, Check: n.Check, Target: n.Target, Status: n.Status,
			Message: n.Message, Start: when})
		l.next++
	}
	l.prune(now)
	l.save()
}

func (l *Log) prune(now time.Time) {
	cut := now.Add(-keep)
	out := l.events[:0]
	for _, e := range l.events {
		if e.End == nil || e.End.After(cut) {
			out = append(out, e)
		}
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	l.events = out
}

func (l *Log) save() {
	if l.Path == "" {
		return
	}
	b, err := json.Marshal(l.events)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(l.Path), 0o755)
	tmp := l.Path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, l.Path)
	}
}

// List : les incidents des derniers jours (0 : tous), du plus récent au plus ancien,
// éventuellement pour un seul élément (cible ou « agent nas »…).
func (l *Log) List(days int, target string) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var cut time.Time
	if days > 0 {
		cut = l.Now().Add(-time.Duration(days) * 24 * time.Hour)
	}
	out := []Event{}
	for _, e := range l.events {
		if target != "" && !strings.EqualFold(e.Target, target) {
			continue
		}
		if e.End != nil && e.End.Before(cut) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}
