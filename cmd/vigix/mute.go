package main

import (
	"sort"
	"strings"
	"sync"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/checks/targets"
	"github.com/xenix13/vigix/internal/config"
)

// muteSet : éléments dont les alertes sont coupées (« module|élément »).
type muteSet struct {
	mu   sync.RWMutex
	keys map[string]bool
}

func newMuteSet(keys []string) *muteSet {
	m := &muteSet{keys: map[string]bool{}}
	for _, k := range keys {
		m.keys[k] = true
	}
	return m
}

func (m *muteSet) set(key string, muted bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if muted {
		m.keys[key] = true
	} else {
		delete(m.keys, key)
	}
}

// apply marque les résultats concernés : ils restent affichés mais n'alertent plus.
func (m *muteSet) apply(results []check.Result) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.keys) == 0 {
		return
	}
	for i := range results {
		if m.keys[results[i].Check+"|"+results[i].Target] {
			if results[i].Labels == nil {
				results[i].Labels = map[string]string{}
			}
			results[i].Labels[check.LabelNoAlert] = "true"
		}
	}
}

// setAlert applique un réglage venu de l'appli : les cibles locales gardent leur
// propre clé « alert », tout le reste passe par la liste « muted ».
func setAlert(cfgPath string, tg *targets.Targets, muted *muteSet, chk, target string, alert bool) error {
	if chk == "cible" && !strings.HasPrefix(target, "[") {
		if err := config.SetTargetAlert(cfgPath, target, alert); err == nil {
			tg.SetAlert(target, alert)
			// une éventuelle entrée « muted » ne doit pas contredire le réglage
			config.SetMuted(cfgPath, chk+"|"+target, false)
			muted.set(chk+"|"+target, false)
			return nil
		}
	}
	key := chk + "|" + target
	if err := config.SetMuted(cfgPath, key, !alert); err != nil {
		return err
	}
	muted.set(key, !alert)
	return nil
}

// list renvoie les clés, triées (copie vers l'agent de secours de la pile).
func (m *muteSet) list() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, 0, len(m.keys))
	for k := range m.keys {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
