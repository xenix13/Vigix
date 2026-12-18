package geo

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

// Seen retient quand chaque adresse publique a été vue pour la première fois,
// pour signaler les nouvelles (gardé 90 jours, fichier seen.json).
type Seen struct {
	path  string
	mu    sync.Mutex
	first map[string]int64
	since int64 // début du suivi : rien n'est « nouveau » le premier jour
	dirty time.Time
	now   func() time.Time
}

func OpenSeen(path string) *Seen {
	s := &Seen{path: path, first: map[string]int64{}, now: time.Now}
	var f struct {
		Since int64            `json:"since"`
		First map[string]int64 `json:"first"`
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &f) == nil && f.First != nil {
		s.first, s.since = f.First, f.Since
	}
	if s.since == 0 {
		s.since = s.now().Unix()
	}
	return s
}

// Mark note l'adresse et dit si elle est nouvelle (vue pour la première fois il y a moins de 24 h).
func (s *Seen) Mark(ip string) bool {
	now := s.now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.first[ip]
	if !ok {
		t = now
		s.first[ip] = t
		s.saveLater()
	}
	return now-s.since > 86400 && now-t < 86400
}

func (s *Seen) saveLater() {
	if !s.dirty.IsZero() {
		return
	}
	s.dirty = s.now()
	go func() {
		time.Sleep(30 * time.Second)
		s.mu.Lock()
		old := s.now().Add(-90 * 24 * time.Hour).Unix()
		for ip, t := range s.first {
			if t < old {
				delete(s.first, ip)
			}
		}
		// Plafond : au-delà de 50 000 adresses, on oublie les plus anciennes.
		if n := len(s.first) - maxSeen; n > 0 {
			ips := make([]string, 0, len(s.first))
			for ip := range s.first {
				ips = append(ips, ip)
			}
			sort.Slice(ips, func(i, j int) bool { return s.first[ips[i]] < s.first[ips[j]] })
			for _, ip := range ips[:n] {
				delete(s.first, ip)
			}
		}
		b, _ := json.Marshal(map[string]any{"since": s.since, "first": s.first})
		s.dirty = time.Time{}
		s.mu.Unlock()
		_ = os.WriteFile(s.path, b, 0o600)
	}()
}

const maxSeen = 50000
