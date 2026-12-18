package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/logs"
)

// Classement des journaux :
//
//	GET /api/logs/categories  → {"categories":["Sécurité",…],"rules":[…]}
//	PUT /api/logs/categories  {"rules":[{"category":"Sauvegardes","keywords":["veeam"],"event_ids":["190"]}]}
//
// Le hub transmet les règles à tous les agents du site (chacun classe ses journaux).
func categoryRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	if opt.Logs == nil {
		return
	}
	cl := opt.Logs.Classifier()
	mux.Handle("GET /api/logs/categories", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"categories": logs.Categories, "rules": nonNil(cl.Rules())})
	})))
	mux.Handle("PUT /api/logs/categories", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if opt.ProtectGuard != nil {
			if err := opt.ProtectGuard(); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
		}
		var in struct {
			Rules []config.LogCategory `json:"rules"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("règles illisibles")))
			return
		}
		if len(in.Rules) > 200 {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("200 règles au plus")))
			return
		}
		var rules []config.LogCategory
		for _, rule := range in.Rules {
			rule.Category = strings.TrimSpace(rule.Category)
			rule.Keywords, rule.EventIDs, rule.Sources = clean(rule.Keywords), clean(rule.EventIDs), clean(rule.Sources)
			if !logs.ValidRule(rule) {
				writeError(w, http.StatusBadRequest, errors.New(i18n.T("chaque règle demande une catégorie et au moins un mot clé, un numéro d'événement ou une source")))
				return
			}
			rules = append(rules, rule)
		}
		if opt.SaveLogCategories != nil {
			if err := opt.SaveLogCategories(rules); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
		}
		cl.Set(rules)
		out := map[string]any{"categories": logs.Categories, "rules": nonNil(cl.Rules())}
		if r.Header.Get(federation.HeaderHub) == "" {
			if errs := categoryFanOut(r.Context(), opt, rules); len(errs) > 0 {
				out["errors"] = errs
			}
		}
		writeJSON(w, out)
	})))
}

func clean(list []string) []string {
	var out []string
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" && len(v) <= 200 {
			out = append(out, v)
		}
	}
	return out
}

func nonNil(r []config.LogCategory) []config.LogCategory {
	if r == nil {
		return []config.LogCategory{}
	}
	return r
}

// categoryFanOut transmet les règles aux agents du site ; renvoie les agents en échec.
func categoryFanOut(ctx context.Context, opt Options, rules []config.LogCategory) map[string]string {
	if opt.LogPeers == nil {
		return nil
	}
	hub, peers := opt.LogPeers()
	if hub == nil || len(peers) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	errs := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, m := range peers {
		wg.Add(1)
		go func(m federation.Member) {
			defer wg.Done()
			var v any
			if err := hub.PutJSON(ctx, m, "/api/logs/categories", map[string]any{"rules": nonNil(rules)}, &v); err != nil {
				mu.Lock()
				errs[m.Host] = err.Error()
				mu.Unlock()
			}
		}(m)
	}
	wg.Wait()
	return errs
}
