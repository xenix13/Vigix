// Package alert détecte les changements d'état et envoie les notifications.
package alert

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Notifier envoie une notification.
type Notifier interface {
	Notify(ctx context.Context, n Notification) error
}

// Notification est un message à envoyer.
type Notification struct {
	Site     string
	Check    string
	Target   string
	Since    time.Time // début du problème (première collecte dans cet état) ou heure du retour
	Title    string
	Message  string
	Status   check.Status
	Recovery bool
}

// Tracker suit l'état de chaque mesure et décide quand alerter.
//
//   - La première collecte sert de référence : rien n'est envoyé.
//   - Un passage en warning/critical n'est notifié qu'après `After` collectes
//     consécutives dans ce nouvel état (évite les fausses alertes).
//   - Le retour à la normale est notifié dès la première collecte OK.
type Tracker struct {
	After int
	Site  string // préfixe des titres, ex. « [Boulangerie Martin] »
	Now   func() time.Time

	mu    sync.Mutex
	seen  bool
	state map[string]*entry
}

type entry struct {
	notified check.Status // dernier état annoncé (ou de référence)
	pending  check.Status // état candidat
	count    int          // collectes consécutives dans pending
	since    time.Time    // première collecte dans pending
}

func NewTracker(after int) *Tracker {
	if after < 1 {
		after = 1
	}
	return &Tracker{After: after, Now: time.Now, state: map[string]*entry{}}
}

// Update traite une collecte et renvoie les notifications à envoyer.
func (t *Tracker) Update(results []check.Result) []Notification {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Notification
	now := time.Now()
	if t.Now != nil {
		now = t.Now()
	}
	first := !t.seen
	t.seen = true

	for _, r := range results {
		if r.Status == check.Unknown || r.Labels[check.LabelNoAlert] == "true" {
			continue
		}
		key := r.Check + "/" + r.Target
		e := t.state[key]
		if e == nil {
			e = &entry{notified: check.OK}
			if first {
				e.notified = r.Status // référence de départ
			}
			t.state[key] = e
		}
		if r.Status == e.notified {
			e.pending, e.count = "", 0
			continue
		}
		if r.Status != e.pending {
			e.pending, e.count, e.since = r.Status, 0, now
		}
		e.count++

		recovery := r.Status == check.OK
		if !recovery && e.count < t.After {
			continue
		}
		since := e.since
		e.notified, e.pending, e.count = r.Status, "", 0
		n := build(r, recovery, t.Site)
		n.Since = since
		out = append(out, n)
	}
	return out
}

func build(r check.Result, recovery bool, site string) (n Notification) {
	n = Notification{Site: site, Check: r.Check, Target: r.Target, Status: r.Status, Recovery: recovery, Message: r.Message}
	defer func() {
		if site != "" {
			n.Title = "[" + site + "] " + n.Title
		}
	}()
	switch {
	case recovery:
		n.Title = "✅ " + i18n.Target(r.Target) + i18n.T(" est revenu à la normale")
	case r.Status == check.Critical:
		n.Title = "🔴 " + i18n.Target(r.Target) + i18n.T(" : problème critique")
	default:
		n.Title = "🟠 " + i18n.Target(r.Target) + i18n.T(" : attention")
	}
	return n
}

// Ntfy envoie les notifications à un sujet ntfy (ntfy.sh ou serveur perso).
type Ntfy struct {
	URL    string
	Token  string
	Client *http.Client
}

func (n *Ntfy) Notify(ctx context.Context, msg Notification) error {
	c := n.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, strings.NewReader(msg.Message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", msg.Title)
	switch {
	case msg.Recovery:
		req.Header.Set("Priority", "3")
		req.Header.Set("Tags", "white_check_mark,vigix")
	case msg.Status == check.Critical:
		req.Header.Set("Priority", "5")
		req.Header.Set("Tags", "rotating_light,vigix")
	default:
		req.Header.Set("Priority", "4")
		req.Header.Set("Tags", "warning,vigix")
	}
	if n.Token != "" {
		req.Header.Set("Authorization", "Bearer "+n.Token)
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("ntfy : HTTP %d", resp.StatusCode)
	}
	return nil
}
