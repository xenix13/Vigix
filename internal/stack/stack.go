// Package stack fait fonctionner les agents d'un site en pile, comme un stack
// de switchs : un maître (le hub) et des agents en attente. Le maître copie en
// continu son état (appareils, canaux d'alerte, clés de l'appli, historique)
// sur les autres ; s'il ne répond plus, le mieux classé des agents restants
// prend le relais. Le classement : priorité la plus haute, puis le plus ancien
// dans la pile. Quand le maître revient, il reprend la main (préemption).
package stack

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"github.com/xenix13/vigix/internal/license"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/history"
)

// Priorités par défaut : le hub configuré est maître de préférence.
const (
	PriorityHub    = 200
	PriorityMember = 100
)

// Peer est un agent de la pile.
type Peer struct {
	ID          string    `json:"id"`
	Host        string    `json:"host"`
	URL         string    `json:"url"`
	Fingerprint string    `json:"fingerprint"`
	Token       string    `json:"token"` // jeton propre de l'agent (le maître l'interroge avec)
	Priority    int       `json:"priority"`
	Joined      time.Time `json:"joined"`
}

// State est ce que le maître copie sur les agents en attente.
type State struct {
	Version    int64             `json:"version"` // horodatage de la copie (nanosecondes)
	MasterID   string            `json:"master_id"`
	Preempt    bool              `json:"preempt"`
	Site       string            `json:"site"`
	Token      string            `json:"token"` // jeton de l'appli : accepté par tous les agents
	AppPush    config.AppPush    `json:"app_push"`
	Ntfy       config.Ntfy       `json:"ntfy"`
	Email      config.Email      `json:"email"`
	Telegram   config.Telegram   `json:"telegram"`
	Webhooks   []config.Webhook  `json:"webhooks,omitempty"`
	AlertAfter int               `json:"alert_after"`
	Targets    []config.Target   `json:"targets,omitempty"`
	Muted      []string          `json:"muted,omitempty"`
	Uplinks    map[string]string `json:"uplinks,omitempty"`
	Peers      []Peer            `json:"peers"`
	License    string            `json:"license,omitempty"` // licence du site (signée, vérifiée par chaque agent)
	// LicenseRefresh : clé de site pour renouveler la licence (le secours qui prend le relais continue).
	LicenseRefresh license.Refresh `json:"license_refresh,omitempty"`
	// Protect : appareils connus et références du réseau (passerelle, DHCP).
	Protect json.RawMessage `json:"protect,omitempty"`
	// History : points ajoutés depuis la copie précédente vers cet agent.
	History []history.Series `json:"history,omitempty"`
}

// Config reconstitue une configuration d'alertes à partir de l'état copié,
// pour l'agent qui prend le relais.
func (s *State) Config() *config.Config {
	return &config.Config{Site: s.Site, Ntfy: s.Ntfy, Email: s.Email, Telegram: s.Telegram,
		AppPush: s.AppPush, Webhooks: s.Webhooks, AlertAfter: s.AlertAfter, Targets: s.Targets,
		Muted: s.Muted, Map: config.Map{Uplinks: s.Uplinks}}
}

// Peer renvoie l'agent id de la pile.
func (s *State) Peer(id string) (Peer, bool) {
	for _, p := range s.Peers {
		if p.ID == id {
			return p, true
		}
	}
	return Peer{}, false
}

// Rank ordonne les candidats : priorité décroissante, puis le plus ancien, puis l'identifiant.
func Rank(a, b Peer) int {
	if a.Priority != b.Priority {
		return cmp.Compare(b.Priority, a.Priority)
	}
	if !a.Joined.Equal(b.Joined) {
		return a.Joined.Compare(b.Joined)
	}
	return cmp.Compare(a.ID, b.ID)
}

// File : état reçu, gardé sur disque (contient des jetons : 0600).
type File struct {
	path string
	mu   sync.RWMutex
	st   *State
}

func OpenFile(dir string) *File {
	f := &File{path: filepath.Join(dir, "stack.json")}
	if b, err := os.ReadFile(f.path); err == nil {
		var st State
		if json.Unmarshal(b, &st) == nil {
			f.st = &st
		}
	}
	return f
}

// Get renvoie le dernier état reçu (nil si aucun).
func (f *File) Get() *State {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.st
}

// Put enregistre un nouvel état (sans l'historique, gardé à part).
func (f *File) Put(st *State) error {
	c := *st
	c.History = nil
	b, err := json.MarshalIndent(&c, "", "  ")
	if err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, f.path); err != nil {
		return err
	}
	f.mu.Lock()
	f.st = &c
	f.mu.Unlock()
	return nil
}

// Remove oublie l'état (agent retiré de la pile).
func (f *File) Remove() {
	f.mu.Lock()
	f.st = nil
	f.mu.Unlock()
	_ = os.Remove(f.path)
}

// Status est ce qu'un agent répond sur /api/stack/status.
type Status struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Master   bool   `json:"master"`
	Yielding bool   `json:"yielding"` // cède volontairement sa place (bascule manuelle)
	Version  int64  `json:"version"`  // version de l'état connu
}

// Probe interroge un agent de la pile (certificat épinglé, jeton de la pile).
func Probe(ctx context.Context, p Peer, token string) (Status, error) {
	var st Status
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/api/stack/status", nil)
	if err != nil {
		return st, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := federation.PinnedClient(p.Fingerprint, 5*time.Second).Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return st, json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&st)
}

// Push envoie l'état à un agent en attente (avec son propre jeton).
func Push(ctx context.Context, p Peer, st *State) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL+"/api/stack/sync", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := federation.PinnedClient(p.Fingerprint, 30*time.Second).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// Election tient à jour qui est joignable et désigne le maître.
type Election struct {
	Self     string
	Failures int // échecs consécutifs avant de déclarer un agent hors ligne (3)

	mu    sync.Mutex
	fails map[string]int
	seen  map[string]Status
}

func NewElection(self string) *Election {
	return &Election{Self: self, Failures: 3, fails: map[string]int{}, seen: map[string]Status{}}
}

// Observe enregistre le résultat d'une interrogation.
func (e *Election) Observe(id string, st Status, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil {
		e.fails[id]++
		return
	}
	e.fails[id] = 0
	e.seen[id] = st
}

// Alive indique si un agent répond (moins de Failures échecs d'affilée).
func (e *Election) Alive(id string) bool {
	if id == e.Self {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fails[id] < e.Failures
}

// Seen renvoie la dernière réponse d'un agent.
func (e *Election) Seen(id string) (Status, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.seen[id]
	return st, ok
}

// Master désigne le maître parmi les agents joignables.
// Sans préemption, un maître en place le reste même si un mieux classé revient.
func (e *Election) Master(peers []Peer, preempt, selfYielding bool) string {
	var cands []Peer
	for _, p := range peers {
		if !e.Alive(p.ID) {
			continue
		}
		yielding := selfYielding
		if p.ID != e.Self {
			st, _ := e.Seen(p.ID)
			yielding = st.Yielding
			if !preempt && st.Master && !st.Yielding {
				return p.ID
			}
		}
		if !yielding {
			cands = append(cands, p)
		}
	}
	if len(cands) == 0 { // tout le monde cède : on ignore les demandes
		for _, p := range peers {
			if e.Alive(p.ID) {
				cands = append(cands, p)
			}
		}
	}
	if len(cands) == 0 {
		return e.Self
	}
	return slices.MinFunc(cands, Rank).ID
}
