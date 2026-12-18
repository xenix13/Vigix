// Package logs collecte, garde et interroge les journaux des hôtes :
// journald (Linux), journaux d'événements (Windows) et syslog reçu des
// équipements réseau. Chaque agent garde les siens sur disque (un fichier
// JSON par jour) ; le hub interroge les agents du site et fusionne.
package logs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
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
	C     string            `json:"c,omitempty"`     // catégorie (réponses seulement : calculée à la lecture)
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
	MaxBytes  int64         // défaut 256 Mo, tous jours confondus
	// Garde-fous du disque : sous MinFree octets libres (défaut 1 Go) ou MinFreePct %
	// du volume (défaut 5 %), plus rien n'est écrit tant que la place ne revient pas.
	MinFree    uint64
	MinFreePct float64

	// Pour les tests : horloge et place libre (défaut : réelles).
	now        func() time.Time
	free       func(string) (uint64, uint64, error)
	MinLevel   int         // niveau le moins grave gardé (défaut Info : le débogage est ignoré)
	Classifier *Classifier // classement des lignes (règles de l'utilisateur + automatique)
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

	today   int64 // octets du fichier du jour
	dropped int64 // lignes ignorées aujourd'hui (budget ou disque)
	noted   int   // 0 : rien ; 1 : budget dépassé noté ; 2 : plafond noté
	full    bool  // disque presque plein : on n'écrit plus
	free    func(string) (uint64, uint64, error)
}

// Budget du jour : au-delà de la moitié de MaxBytes, seuls les avertissements et
// erreurs sont gardés ; au-delà de MaxBytes, plus rien (une ligne le signale).
// Un équipement qui inonde de messages ne remplit donc jamais le disque.

// defaultDiskFree : place libre du disque (remplacée dans les tests, pour ne pas dépendre de la machine).
var defaultDiskFree = diskFree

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
	if opt.Classifier == nil {
		opt.Classifier = &Classifier{}
	}
	if opt.MinFree == 0 {
		opt.MinFree = 1 << 30
	}
	if opt.MinFreePct == 0 {
		opt.MinFreePct = 5
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if opt.now == nil {
		opt.now = time.Now
	}
	if opt.free == nil {
		opt.free = defaultDiskFree
	}
	s := &Store{dir: dir, opt: opt, stop: make(chan struct{}), subs: map[chan Entry]struct{}{}, now: opt.now, free: opt.free}
	s.checkDisk()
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

// checkDisk coupe l'écriture quand le disque est presque plein, et la reprend ensuite.
func (s *Store) checkDisk() {
	if s.free == nil {
		return
	}
	free, total, err := s.free(s.dir)
	if err != nil || total == 0 {
		return
	}
	low := free < s.opt.MinFree || float64(free)*100/float64(total) < s.opt.MinFreePct
	s.mu.Lock()
	was := s.full
	s.full = low
	s.mu.Unlock()
	switch {
	case low && !was:
		log.Printf(i18n.T("journaux : disque presque plein (%d Mo libres), écriture suspendue"), free>>20)
		s.prune()
	case !low && was:
		log.Print(i18n.T("journaux : place revenue sur le disque, écriture reprise"))
	}
}

// Stats : taille du fichier du jour et lignes ignorées (budget dépassé ou disque plein).
func (s *Store) Stats() (today, dropped int64, full bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.today, s.dropped, s.full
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
	e.N, e.First, e.C = 0, 0, ""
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
		path := filepath.Join(s.dir, day+".jsonl")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		s.f, s.w, s.day = f, bufio.NewWriterSize(f, 64<<10), day
		s.today, s.dropped, s.noted = 0, 0, 0
		if fi, err := f.Stat(); err == nil {
			s.today = fi.Size()
		}
	}
	keep := !s.full
	switch {
	case s.today >= s.opt.MaxBytes:
		keep = false
		if s.noted < 2 {
			s.noted = 2
			s.marker(now, i18n.T("Vigix : plafond des journaux du jour atteint, plus rien n'est enregistré jusqu'à minuit (UTC)."))
		}
	case s.today >= s.opt.MaxBytes/2 && e.L > Warning:
		keep = false
		if s.noted < 1 {
			s.noted = 1
			s.marker(now, i18n.T("Vigix : beaucoup de journaux aujourd'hui, seuls les avertissements et erreurs sont gardés jusqu'à minuit (UTC)."))
		}
	}
	if keep {
		_, _ = s.w.Write(append(b, '\n'))
		s.today += int64(len(b) + 1)
	} else {
		s.dropped++
	}
	for c := range s.subs {
		select {
		case c <- e:
		default:
		}
	}
}

// marker écrit une ligne de Vigix lui-même (verrou tenu).
func (s *Store) marker(now time.Time, msg string) {
	log.Print(i18n.T("journaux : ") + msg)
	b, err := json.Marshal(Entry{T: now.UnixMilli(), L: Warning, H: "vigix", S: "vigix", M: msg})
	if err != nil || s.w == nil || s.full {
		return
	}
	_, _ = s.w.Write(append(b, '\n'))
	s.today += int64(len(b) + 1)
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
	clean := time.NewTicker(10 * time.Minute)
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
			s.checkDisk()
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
