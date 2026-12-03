// Package logs collecte, garde et interroge les journaux des hôtes :
// journald (Linux), journaux d'événements (Windows) et syslog reçu des
// équipements réseau. Chaque agent garde les siens sur disque (un fichier
// JSON par jour) ; le hub interroge les agents du site et fusionne.
package logs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Niveaux syslog : 0 urgence … 7 débogage.
const (
	Emerg = iota
	Alert
	Crit
	Err
	Warning
	Notice
	Info
	Debug
)

// Entry est une ligne de journal.
type Entry struct {
	T     int64             `json:"t"`               // millisecondes Unix
	L     int               `json:"l"`               // niveau syslog (0-7)
	H     string            `json:"h"`               // hôte
	S     string            `json:"s"`               // source (programme, service, canal)
	M     string            `json:"m"`               // message
	F     map[string]string `json:"f,omitempty"`     // champs détaillés
	N     int               `json:"n,omitempty"`     // lignes identiques regroupées (réponses seulement)
	First int64             `json:"first,omitempty"` // plus ancienne des lignes regroupées
}

// Class range un niveau dans les catégories affichées.
func Class(l int) string {
	switch {
	case l <= Crit:
		return "crit"
	case l == Err:
		return "err"
	case l == Warning:
		return "warn"
	case l <= Info:
		return "info"
	}
	return "debug"
}

// Options règle le stockage.
type Options struct {
	Retention time.Duration // défaut 7 jours
	MaxBytes  int64         // défaut 256 Mo
	MinLevel  int           // niveau le moins grave gardé (défaut Info : le débogage est ignoré)
}

// Store garde les journaux d'un agent.
type Store struct {
	dir  string
	opt  Options
	mu   sync.Mutex
	day  string
	f    *os.File
	w    *bufio.Writer
	stop chan struct{}
	subs map[chan Entry]struct{}
	now  func() time.Time
}

// Open prépare le dossier des journaux et lance l'écriture et le ménage en arrière-plan.
func Open(dir string, opt Options) (*Store, error) {
	if opt.Retention <= 0 {
		opt.Retention = 7 * 24 * time.Hour
	}
	if opt.MaxBytes <= 0 {
		opt.MaxBytes = 256 << 20
	}
	if opt.MinLevel == 0 {
		opt.MinLevel = Info
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, opt: opt, stop: make(chan struct{}), subs: map[chan Entry]struct{}{}, now: time.Now}
	go s.background()
	return s, nil
}

// Close vide les tampons.
func (s *Store) Close() {
	close(s.stop)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (s *Store) closeLocked() {
	if s.w != nil {
		_ = s.w.Flush()
		_ = s.f.Close()
		s.w, s.f, s.day = nil, nil, ""
	}
}

// Add enregistre une ligne (ignorée si moins grave que MinLevel).
func (s *Store) Add(e Entry) {
	if e.L > s.opt.MinLevel || strings.TrimSpace(e.M) == "" {
		return
	}
	now := s.now()
	if e.T == 0 || e.T > now.Add(5*time.Minute).UnixMilli() {
		e.T = now.UnixMilli() // horloge de l'équipement absente ou dans le futur
	}
	if len(e.M) > 4000 {
		e.M = e.M[:4000] + "…"
	}
	e.N, e.First = 0, 0
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // « -> » reste lisible et trouvable par le filtre rapide
	if enc.Encode(e) != nil {
		return
	}
	b := bytes.TrimRight(buf.Bytes(), "\n")
	s.mu.Lock()
	defer s.mu.Unlock()
	day := now.UTC().Format("2006-01-02")
	if day != s.day {
		s.closeLocked()
		f, err := os.OpenFile(filepath.Join(s.dir, day+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		s.f, s.w, s.day = f, bufio.NewWriterSize(f, 64<<10), day
	}
	_, _ = s.w.Write(append(b, '\n'))
	for c := range s.subs {
		select {
		case c <- e:
		default:
		}
	}
}

// Flush écrit sur disque ce qui est en tampon.
func (s *Store) Flush() {
	s.mu.Lock()
	if s.w != nil {
		_ = s.w.Flush()
	}
	s.mu.Unlock()
}

// Subscribe reçoit les nouvelles lignes (alertes sur les journaux).
func (s *Store) Subscribe() (<-chan Entry, func()) {
	c := make(chan Entry, 256)
	s.mu.Lock()
	s.subs[c] = struct{}{}
	s.mu.Unlock()
	return c, func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
	}
}

func (s *Store) background() {
	flush := time.NewTicker(time.Second)
	clean := time.NewTicker(time.Hour)
	defer flush.Stop()
	defer clean.Stop()
	s.prune()
	for {
		select {
		case <-s.stop:
			return
		case <-flush.C:
			s.Flush()
		case <-clean.C:
			s.prune()
		}
	}
}

// prune supprime les jours trop anciens, puis les plus anciens tant que la taille dépasse MaxBytes.
func (s *Store) prune() {
	files := s.files()
	limit := s.now().Add(-s.opt.Retention).UTC().Format("2006-01-02")
	var total int64
	for i := len(files) - 1; i >= 0; i-- { // du plus récent au plus ancien
		f := files[i]
		fi, err := os.Stat(f.path)
		if err != nil {
			continue
		}
		total += fi.Size()
		if (f.day < limit || total > s.opt.MaxBytes) && f.day != s.now().UTC().Format("2006-01-02") {
			_ = os.Remove(f.path)
		}
	}
}

type dayFile struct{ day, path string }

// files : fichiers de journaux, du plus ancien au plus récent.
func (s *Store) files() []dayFile {
	m, _ := filepath.Glob(filepath.Join(s.dir, "????-??-??.jsonl"))
	out := make([]dayFile, 0, len(m))
	for _, p := range m {
		out = append(out, dayFile{strings.TrimSuffix(filepath.Base(p), ".jsonl"), p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].day < out[j].day })
	return out
}
