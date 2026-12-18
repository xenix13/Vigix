// Package history garde en mémoire 24 h de valeurs chiffrées (CPU, RAM,
// disques, latence, température...), à raison d'un point par minute, pour
// les graphiques de l'appli. Il est sauvegardé sur disque (Save / Load) et
// copié sur l'agent de secours de la pile (Export / Import).
package history

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

// Retention est la durée conservée ; Step la largeur d'un point.
var (
	Retention = 24 * time.Hour
	Step      = time.Minute
)

// Point est une valeur moyenne sur un pas de temps.
type Point struct {
	T int64   `json:"t"` // horodatage Unix (secondes), début du pas
	V float64 `json:"v"`
}

// Series est l'historique d'une mesure.
type Series struct {
	Check  string  `json:"check"`
	Target string  `json:"target"`
	Agent  string  `json:"agent,omitempty"`
	Unit   string  `json:"unit"`
	Points []Point `json:"points"`

	sum   float64 // pas en cours
	count int
}

// Store contient toutes les séries.
type Store struct {
	mu     sync.RWMutex
	series map[string]*Series
}

func New() *Store { return &Store{series: map[string]*Series{}} }

// charted : seules ces unités ont un sens sur un graphique.
var charted = map[string]bool{"%": true, "ms": true, "°C": true, "Mo": true}

// Add enregistre une collecte.
func (s *Store) Add(results []check.Result, now time.Time) {
	bucket := now.Truncate(Step).Unix()
	cutoff := now.Add(-Retention).Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range results {
		if !charted[r.Unit] {
			continue
		}
		key := r.Check + "|" + r.Target
		se := s.series[key]
		if se == nil {
			se = &Series{Check: r.Check, Target: r.Target, Agent: r.Labels["agent"], Unit: r.Unit}
			s.series[key] = se
		}
		n := len(se.Points)
		if n > 0 && se.Points[n-1].T == bucket {
			se.sum += r.Value
			se.count++
			se.Points[n-1].V = round(se.sum / float64(se.count))
		} else {
			se.sum, se.count = r.Value, 1
			se.Points = append(se.Points, Point{T: bucket, V: round(r.Value)})
		}
		// purge des points trop anciens
		i := 0
		for i < len(se.Points) && se.Points[i].T < cutoff {
			i++
		}
		if i > 0 {
			se.Points = append(se.Points[:0], se.Points[i:]...)
		}
	}
}

// Query renvoie les séries filtrées, sur « since », réduites à maxPoints points.
// agent : "" = toutes ; "-" = celles du hub lui-même (sans étiquette agent).
func (s *Store) Query(agent, check string, since time.Duration, maxPoints int) []Series {
	from := time.Now().Add(-since).Unix()
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Series
	for _, se := range s.series {
		if (agent == "-" && se.Agent != "") || (agent != "" && agent != "-" && se.Agent != agent) {
			continue
		}
		if check != "" && se.Check != check {
			continue
		}
		var pts []Point
		for _, p := range se.Points {
			if p.T >= from {
				pts = append(pts, p)
			}
		}
		if len(pts) == 0 {
			continue
		}
		out = append(out, Series{Check: se.Check, Target: se.Target, Agent: se.Agent, Unit: se.Unit, Points: downsample(pts, maxPoints)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Agent != out[j].Agent {
			return out[i].Agent < out[j].Agent
		}
		if out[i].Check != out[j].Check {
			return out[i].Check < out[j].Check
		}
		return natural(out[i].Target) < natural(out[j].Target)
	})
	return out
}

// downsample regroupe les points par moyenne pour ne pas en renvoyer plus de max.
func downsample(pts []Point, max int) []Point {
	if max <= 0 || len(pts) <= max {
		return pts
	}
	group := (len(pts) + max - 1) / max
	out := make([]Point, 0, max)
	for i := 0; i < len(pts); i += group {
		end := i + group
		if end > len(pts) {
			end = len(pts)
		}
		sum := 0.0
		for _, p := range pts[i:end] {
			sum += p.V
		}
		out = append(out, Point{T: pts[i].T, V: round(sum / float64(end-i))})
	}
	return out
}

// natural place cpu et ram avant les disques pour un affichage logique.
func natural(target string) string {
	t := target
	if i := strings.Index(t, "] "); i >= 0 && strings.HasPrefix(t, "[") {
		t = t[i+2:]
	}
	switch {
	case t == "cpu":
		return "0"
	case t == "ram":
		return "1"
	}
	return "2" + t
}

func round(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// Export copie les points postérieurs à since (Unix), pour la copie vers
// l'agent de secours de la pile.
func (s *Store) Export(since int64) []Series {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Series
	for _, se := range s.series {
		i := sort.Search(len(se.Points), func(i int) bool { return se.Points[i].T >= since })
		if i == len(se.Points) {
			continue
		}
		c := Series{Check: se.Check, Target: se.Target, Agent: se.Agent, Unit: se.Unit}
		c.Points = append([]Point(nil), se.Points[i:]...)
		out = append(out, c)
	}
	return out
}

// Import fusionne des séries reçues (points plus récents ajoutés, les autres ignorés).
func (s *Store) Import(list []Series) {
	cutoff := time.Now().Add(-Retention).Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, in := range list {
		key := in.Check + "|" + in.Target
		se := s.series[key]
		if se == nil {
			se = &Series{Check: in.Check, Target: in.Target, Agent: in.Agent, Unit: in.Unit}
			s.series[key] = se
		}
		for _, p := range in.Points {
			n := len(se.Points)
			switch {
			case p.T < cutoff:
			case n == 0 || p.T > se.Points[n-1].T:
				se.Points = append(se.Points, p)
			case p.T == se.Points[n-1].T:
				se.Points[n-1].V = p.V
			}
		}
	}
}

// Save écrit l'historique sur disque (fichier remplacé d'un coup).
func (s *Store) Save(path string) error {
	b, err := json.Marshal(s.Export(0))
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load recharge l'historique sauvegardé (fichier absent : rien à faire).
func (s *Store) Load(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var list []Series
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	s.Import(list)
	return nil
}
