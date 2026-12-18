package logs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Query décrit une recherche.
type Query struct {
	Since, Until time.Time
	Levels       [8]bool // niveaux retenus (tous à faux : aucun filtre)
	Hosts        []string
	Sources      []string
	Categories   []string // catégories retenues (Sécurité, Réseau…)
	Terms        []string // tous présents (insensible à la casse)
	Exclude      []string // aucun présent
	Limit        int
	Buckets      int // barres de l'histogramme (défaut 48)
}

var levelNames = map[string][2]int{ // nom → plage de niveaux
	"critique": {0, 2}, "crit": {0, 2}, "critical": {0, 2},
	"erreur": {3, 3}, "err": {3, 3}, "error": {3, 3},
	"avert": {4, 4}, "avertissement": {4, 4}, "warn": {4, 4}, "warning": {4, 4},
	"info":  {5, 6},
	"debug": {7, 7}, "débogage": {7, 7},
}

// Parse lit une recherche écrite dans l'appli :
//
//	niveau:erreur+ hôte:pve,NAS source:sshd "mot de passe" -cron
//
// « erreur+ » : erreur et plus grave. Les mots libres doivent tous apparaître.
func Parse(text string) Query {
	var q Query
	for _, tok := range tokens(text) {
		key, val, hasKey := strings.Cut(tok, ":")
		if !hasKey || strings.HasPrefix(tok, "\"") {
			switch {
			case strings.HasPrefix(tok, "-") && len(tok) > 1:
				q.Exclude = append(q.Exclude, strings.ToLower(strings.Trim(tok[1:], "\"")))
			case strings.Trim(tok, "\"") != "":
				q.Terms = append(q.Terms, strings.ToLower(strings.Trim(tok, "\"")))
			}
			continue
		}
		vals := splitList(val)
		switch strings.ToLower(key) {
		case "niveau", "level", "lvl":
			for _, v := range vals {
				plus := strings.HasSuffix(v, "+")
				r, ok := levelNames[strings.ToLower(strings.TrimSuffix(v, "+"))]
				if !ok {
					continue
				}
				from := r[0]
				if plus {
					from = 0
				}
				for l := from; l <= r[1]; l++ {
					q.Levels[l] = true
				}
			}
		case "hôte", "hote", "host", "h":
			q.Hosts = append(q.Hosts, vals...)
		case "source", "src", "s":
			q.Sources = append(q.Sources, vals...)
		case "catégorie", "categorie", "cat", "c":
			q.Categories = append(q.Categories, vals...)
		default: // « clé:valeur » inconnu : recherché tel quel
			q.Terms = append(q.Terms, strings.ToLower(strings.Trim(tok, "\"")))
		}
	}
	return q
}

func tokens(s string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			cur.WriteRune(r)
		case unicode.IsSpace(r) && !quoted:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(strings.Trim(v, "\""), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (q *Query) anyLevel() bool {
	for _, b := range q.Levels {
		if b {
			return true
		}
	}
	return false
}

// Match indique si une ligne correspond (hors période).
func (q *Query) Match(e *Entry) bool {
	if q.anyLevel() && (e.L < 0 || e.L > 7 || !q.Levels[e.L]) {
		return false
	}
	if len(q.Hosts) > 0 && !eqAny(e.H, q.Hosts) {
		return false
	}
	if len(q.Sources) > 0 && !eqAny(e.S, q.Sources) {
		return false
	}
	if len(q.Categories) > 0 && !eqAny(e.C, q.Categories) {
		return false
	}
	if len(q.Terms) == 0 && len(q.Exclude) == 0 {
		return true
	}
	hay := strings.ToLower(e.M + " " + e.S + " " + e.H)
	for _, f := range e.F {
		hay += " " + strings.ToLower(f)
	}
	for _, t := range q.Terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	for _, t := range q.Exclude {
		if strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

func eqAny(v string, list []string) bool {
	for _, x := range list {
		if strings.EqualFold(v, x) {
			return true
		}
	}
	return false
}

// Bar est une barre de l'histogramme.
type Bar struct {
	T     int64 `json:"t"`
	Crit  int   `json:"crit"`
	Err   int   `json:"err"`
	Warn  int   `json:"warn"`
	Info  int   `json:"info"`
	Debug int   `json:"debug"`
}

func (b *Bar) add(l, n int) {
	switch Class(l) {
	case "crit":
		b.Crit += n
	case "err":
		b.Err += n
	case "warn":
		b.Warn += n
	case "info":
		b.Info += n
	default:
		b.Debug += n
	}
}

// Count : nombre de lignes par nom.
type Count struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

// Result est la réponse à une recherche.
type Result struct {
	Entries []Entry           `json:"entries"` // plus récentes d'abord, lignes identiques consécutives regroupées
	Total   int               `json:"total"`   // lignes correspondantes sur la période
	Levels  map[string]int    `json:"levels"`  // crit, err, warn, info, debug
	Hosts   []Count           `json:"hosts"`
	Cats    map[string]int    `json:"categories"` // lignes par catégorie
	Hist    []Bar             `json:"hist"`
	More    bool              `json:"more"`             // d'autres lignes plus anciennes existent
	Errors  map[string]string `json:"errors,omitempty"` // agents injoignables (hub)
}

// NewResult prépare une réponse vide alignée sur la période (fusion par le hub).
func NewResult(q Query) *Result {
	r := &Result{Levels: map[string]int{"crit": 0, "err": 0, "warn": 0, "info": 0, "debug": 0}, Entries: []Entry{}, Hosts: []Count{},
		Cats: map[string]int{}}
	n := q.Buckets
	if n <= 0 {
		n = 48
	}
	span := q.Until.Sub(q.Since)
	for i := 0; i < n; i++ {
		r.Hist = append(r.Hist, Bar{T: q.Since.Add(span * time.Duration(i) / time.Duration(n)).UnixMilli()})
	}
	return r
}

func (r *Result) count(q Query, e *Entry, hosts map[string]int) {
	r.Total++
	r.Levels[Class(e.L)]++
	r.Cats[e.C]++
	hosts[e.H]++
	span := q.Until.UnixMilli() - q.Since.UnixMilli()
	if span > 0 && len(r.Hist) > 0 {
		i := int((e.T - q.Since.UnixMilli()) * int64(len(r.Hist)) / span)
		if i >= 0 && i < len(r.Hist) {
			r.Hist[i].add(e.L, 1)
		}
	}
}

// Search parcourt les journaux de la période.
func (s *Store) Search(q Query) *Result {
	s.Flush()
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 200
	}
	res := NewResult(q)
	hosts := map[string]int{}
	since, until := q.Since.UnixMilli(), q.Until.UnixMilli()
	from := q.Since.Add(-24 * time.Hour).UTC().Format("2006-01-02")
	to := q.Until.Add(24 * time.Hour).UTC().Format("2006-01-02")
	keep := q.Limit * 4
	var found []Entry
	files := s.files()
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if f.day < from || f.day > to {
			continue
		}
		scan(f.path, func(line []byte) {
			if len(q.Terms) > 0 && !bytes.Contains(bytes.ToLower(line), []byte(q.Terms[0])) {
				return // filtre rapide avant décodage
			}
			var e Entry
			if json.Unmarshal(line, &e) != nil || e.T < since || e.T >= until {
				return
			}
			e.C = s.opt.Classifier.Classify(&e)
			if !q.Match(&e) {
				return
			}
			res.count(q, &e, hosts)
			found = append(found, e)
		})
		if len(found) > keep*2 {
			sortDesc(found)
			found = found[:keep]
		}
	}
	sortDesc(found)
	res.Entries = Group(found, q.Limit)
	res.More = res.Total > countLines(res.Entries)
	res.Hosts = topCounts(hosts, 30)
	return res
}

func countLines(es []Entry) int {
	n := 0
	for _, e := range es {
		n += max(e.N, 1)
	}
	return n
}

func scan(path string, fn func([]byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		fn(sc.Bytes())
	}
}

func sortDesc(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool { return es[i].T > es[j].T })
}

// Group regroupe les lignes identiques consécutives (même hôte, source et message).
func Group(es []Entry, limit int) []Entry {
	out := make([]Entry, 0, min(len(es), limit))
	for _, e := range es {
		n := max(e.N, 1)
		first := e.First
		if first == 0 {
			first = e.T
		}
		if k := len(out) - 1; k >= 0 && out[k].H == e.H && out[k].S == e.S && out[k].M == e.M {
			out[k].N += n
			out[k].First = min(out[k].First, first)
			continue
		}
		if len(out) == limit {
			break
		}
		e.N, e.First = n, first
		out = append(out, e)
	}
	return out
}

func topCounts(m map[string]int, n int) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Pattern est un message fréquent, ses parties variables remplacées par « * ».
type Pattern struct {
	Host     string `json:"h"`
	Source   string `json:"s"`
	Text     string `json:"text"`
	N        int    `json:"n"`
	Level    int    `json:"l"`
	Last     int64  `json:"last"`
	First    int64  `json:"first,omitempty"`
	Example  string `json:"example"`
	Category string `json:"c,omitempty"`
}

var (
	reQuoted = regexp.MustCompile(`«[^»]*»|"[^"]*"|'[^']*'`)
	reIP     = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}(:\d+)?\b|\b[0-9a-fA-F]{0,4}(:[0-9a-fA-F]{0,4}){2,7}\b`)
	reHex    = regexp.MustCompile(`\b(0x)?[0-9a-fA-F]{8,}\b|\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reNum    = regexp.MustCompile(`\d+([.,]\d+)?`)
	reStars  = regexp.MustCompile(`\*(\s*[*,:/.-]?\s*\*)+`)
)

// Normalize remplace les parties variables d'un message (adresses, nombres, noms entre guillemets).
func Normalize(m string) string {
	m = reQuoted.ReplaceAllStringFunc(m, func(s string) string {
		r := []rune(s)
		return string(r[0]) + "*" + string(r[len(r)-1])
	})
	m = reIP.ReplaceAllString(m, "*")
	m = reHex.ReplaceAllString(m, "*")
	m = reNum.ReplaceAllString(m, "*")
	m = reStars.ReplaceAllString(m, "*")
	if len(m) > 300 {
		m = m[:300]
	}
	return m
}

// Patterns renvoie les messages les plus fréquents de la période.
func (s *Store) Patterns(q Query, n int) []Pattern { return s.PatternsMin(q, n, 2) }

// PatternsMin : idem, en gardant les messages vus au moins minN fois.
func (s *Store) PatternsMin(q Query, n, minN int) []Pattern {
	s.Flush()
	acc := map[string]*Pattern{}
	since, until := q.Since.UnixMilli(), q.Until.UnixMilli()
	from := q.Since.Add(-24 * time.Hour).UTC().Format("2006-01-02")
	to := q.Until.Add(24 * time.Hour).UTC().Format("2006-01-02")
	for _, f := range s.files() {
		if f.day < from || f.day > to {
			continue
		}
		scan(f.path, func(line []byte) {
			var e Entry
			if json.Unmarshal(line, &e) != nil || e.T < since || e.T >= until {
				return
			}
			e.C = s.opt.Classifier.Classify(&e)
			if !q.Match(&e) {
				return
			}
			AddPattern(acc, Pattern{Host: e.H, Source: e.S, Text: Normalize(e.M), N: 1, Level: e.L, Last: e.T, First: e.T,
				Example: e.M, Category: e.C})
		})
	}
	return TopPatternsMin(acc, n, minN)
}

// AddPattern cumule un motif (aussi pour la fusion par le hub).
func AddPattern(acc map[string]*Pattern, p Pattern) {
	key := p.Host + "\x00" + p.Source + "\x00" + p.Text
	if cur, ok := acc[key]; ok {
		cur.N += p.N
		cur.Level = min(cur.Level, p.Level)
		if p.Last > cur.Last {
			cur.Last, cur.Example = p.Last, p.Example
		}
		if p.First > 0 && (cur.First == 0 || p.First < cur.First) {
			cur.First = p.First
		}
		return
	}
	acc[key] = &p
}

// TopPatterns trie les motifs : les plus graves et les plus fréquents d'abord ;
// un message vu une seule fois n'est pas un motif.
func TopPatterns(acc map[string]*Pattern, n int) []Pattern { return TopPatternsMin(acc, n, 2) }

// TopPatternsMin : idem, en gardant les messages vus au moins minN fois (1 : résumé complet).
func TopPatternsMin(acc map[string]*Pattern, n, minN int) []Pattern {
	out := []Pattern{}
	for _, p := range acc {
		if p.N >= minN {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		wi, wj := out[i].N*weight(out[i].Level), out[j].N*weight(out[j].Level)
		if wi != wj {
			return wi > wj
		}
		return out[i].Last > out[j].Last
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func weight(l int) int {
	switch Class(l) {
	case "crit":
		return 20
	case "err":
		return 8
	case "warn":
		return 3
	}
	return 1
}
