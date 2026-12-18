package api

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/logs"
)

// Journaux :
//
//	GET /api/logs?q=…&since=…&until=…&limit=…   lignes, histogramme, compteurs
//	GET /api/logs/patterns?q=…&since=…&until=…  messages fréquents
//
// since/until en millisecondes Unix (défaut : les dernières 24 h). Le hub
// interroge aussi les agents du site et fusionne ; local=1 s'en tient à l'agent.
func logRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	st := opt.Logs
	if st == nil {
		return
	}
	mux.Handle("GET /api/logs", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, raw := logQuery(r)
		res := st.Search(q)
		if r.URL.Query().Get("local") != "1" {
			fanOut(r.Context(), opt, "/api/logs?"+raw, func() any { return &logs.Result{} }, func(host string, v any, err error) {
				if err != nil {
					if res.Errors == nil {
						res.Errors = map[string]string{}
					}
					res.Errors[host] = err.Error()
					return
				}
				mergeLogs(res, v.(*logs.Result), q.Limit)
			})
		}
		writeJSON(w, res)
	})))
	mux.Handle("GET /api/logs/patterns", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, raw := logQuery(r)
		acc := map[string]*logs.Pattern{}
		n := 50
		if r.URL.Query().Get("all") == "1" {
			n = 200
		}
		for _, p := range st.PatternsMin(q, n, map[bool]int{true: 1, false: 2}[r.URL.Query().Get("all") == "1"]) {
			logs.AddPattern(acc, p)
		}
		if r.URL.Query().Get("local") != "1" {
			path := "/api/logs/patterns?" + raw
			if r.URL.Query().Get("all") == "1" {
				path += "&all=1"
			}
			fanOut(r.Context(), opt, path, func() any { return &struct{ Patterns []logs.Pattern }{} }, func(_ string, v any, err error) {
				if err == nil {
					for _, p := range v.(*struct{ Patterns []logs.Pattern }).Patterns {
						logs.AddPattern(acc, p)
					}
				}
			})
		}
		// all=1 : résumé (aussi les messages vus une seule fois), jusqu'à 60 entrées.
		if r.URL.Query().Get("all") == "1" {
			writeJSON(w, map[string]any{"patterns": logs.TopPatternsMin(acc, 60, 1)})
			return
		}
		writeJSON(w, map[string]any{"patterns": logs.TopPatterns(acc, 12)})
	})))
}

// logQuery lit la recherche et renvoie aussi la requête à transmettre aux agents
// (période figée, pour que les histogrammes s'alignent).
func logQuery(r *http.Request) (logs.Query, string) {
	v := r.URL.Query()
	q := logs.Parse(v.Get("q"))
	q.Until = time.Now()
	if ms, err := strconv.ParseInt(v.Get("until"), 10, 64); err == nil && ms > 0 {
		q.Until = time.UnixMilli(ms)
	}
	q.Since = q.Until.Add(-24 * time.Hour)
	if ms, err := strconv.ParseInt(v.Get("since"), 10, 64); err == nil && ms > 0 && ms < q.Until.UnixMilli() {
		q.Since = time.UnixMilli(ms)
	}
	if q.Until.Sub(q.Since) > 31*24*time.Hour {
		q.Since = q.Until.Add(-31 * 24 * time.Hour)
	}
	q.Limit, _ = strconv.Atoi(v.Get("limit"))
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 200
	}
	q.Buckets, _ = strconv.Atoi(v.Get("buckets"))
	if q.Buckets <= 0 || q.Buckets > 200 {
		q.Buckets = 48
	}
	out := url.Values{}
	out.Set("q", v.Get("q"))
	out.Set("since", strconv.FormatInt(q.Since.UnixMilli(), 10))
	out.Set("until", strconv.FormatInt(q.Until.UnixMilli(), 10))
	out.Set("limit", strconv.Itoa(q.Limit))
	out.Set("buckets", strconv.Itoa(q.Buckets))
	out.Set("local", "1")
	return q, out.Encode()
}

// fanOut interroge en parallèle les agents du site (hub seulement) ; done est appelé un par un.
func fanOut(ctx context.Context, opt Options, path string, mk func() any, done func(host string, v any, err error)) {
	if opt.LogPeers == nil {
		return
	}
	hub, peers := opt.LogPeers()
	if hub == nil || len(peers) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, m := range peers {
		wg.Add(1)
		go func(m federation.Member) {
			defer wg.Done()
			v := mk()
			err := hub.GetJSON(ctx, m, path, v)
			mu.Lock()
			done(m.Host, v, err)
			mu.Unlock()
		}(m)
	}
	wg.Wait()
}

// mergeLogs ajoute la réponse d'un agent à celle du hub.
func mergeLogs(dst, src *logs.Result, limit int) {
	dst.Total += src.Total
	for k, n := range src.Levels {
		dst.Levels[k] += n
	}
	if dst.Cats == nil {
		dst.Cats = map[string]int{}
	}
	for k, n := range src.Cats {
		dst.Cats[k] += n
	}
	for i := range dst.Hist {
		if i < len(src.Hist) {
			b, o := &dst.Hist[i], src.Hist[i]
			b.Crit, b.Err, b.Warn, b.Info, b.Debug = b.Crit+o.Crit, b.Err+o.Err, b.Warn+o.Warn, b.Info+o.Info, b.Debug+o.Debug
		}
	}
	hosts := map[string]int{}
	for _, c := range append(dst.Hosts, src.Hosts...) {
		hosts[c.Name] += c.N
	}
	dst.Hosts = dst.Hosts[:0]
	for k, n := range hosts {
		dst.Hosts = append(dst.Hosts, logs.Count{Name: k, N: n})
	}
	sortCounts(dst.Hosts)
	all := append(dst.Entries, src.Entries...)
	sortEntries(all)
	dst.Entries = logs.Group(all, limit)
	shown := 0
	for _, e := range dst.Entries {
		shown += max(e.N, 1)
	}
	dst.More = dst.More || src.More || dst.Total > shown
	for k, v := range src.Errors {
		if dst.Errors == nil {
			dst.Errors = map[string]string{}
		}
		dst.Errors[k] = v
	}
}

func sortCounts(c []logs.Count) {
	sort.Slice(c, func(i, j int) bool {
		if c[i].N != c[j].N {
			return c[i].N > c[j].N
		}
		return c[i].Name < c[j].Name
	})
}

func sortEntries(e []logs.Entry) {
	sort.SliceStable(e, func(i, j int) bool { return e[i].T > e[j].T })
}
