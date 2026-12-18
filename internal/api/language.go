package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// LanguageView : langue des messages, alertes et rapports, sur cet agent et sur ceux du site.
type LanguageView struct {
	Language  string          `json:"language"`
	Languages []string        `json:"languages"`
	Agents    []AgentLanguage `json:"agents,omitempty"`
}

// AgentLanguage : langue d'un agent du site (vue depuis le hub).
type AgentLanguage struct {
	Host     string `json:"host"`
	Language string `json:"language,omitempty"`
	Error    string `json:"error,omitempty"`
}

func languageRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/language", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := LanguageView{Language: i18n.Lang(), Languages: i18n.Languages}
		if r.URL.Query().Get("local") != "1" {
			v.Agents = languageFanOut(r.Context(), opt, "")
		}
		writeJSON(w, v)
	})))
	mux.Handle("PUT /api/language", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if opt.ProtectGuard != nil { // agent en attente dans une pile : réglages refusés
			if err := opt.ProtectGuard(); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
		}
		var in struct {
			Language string `json:"language"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil || in.Language == "" {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("réglage illisible")))
			return
		}
		lang := i18n.Normalize(in.Language)
		if opt.SaveLanguage != nil {
			if err := opt.SaveLanguage(lang); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
		}
		i18n.Set(lang)
		v := LanguageView{Language: lang, Languages: i18n.Languages}
		// Depuis l'appli : le hub transmet le réglage à tous les agents du site.
		if r.Header.Get(federation.HeaderHub) == "" {
			v.Agents = languageFanOut(r.Context(), opt, lang)
		}
		writeJSON(w, v)
	})))
}

// languageFanOut lit (lang vide) ou règle la langue des agents du site.
func languageFanOut(ctx context.Context, opt Options, lang string) []AgentLanguage {
	if opt.LogPeers == nil {
		return nil
	}
	hub, peers := opt.LogPeers()
	if hub == nil || len(peers) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := make([]AgentLanguage, len(peers))
	var wg sync.WaitGroup
	for i, m := range peers {
		wg.Add(1)
		go func(i int, m federation.Member) {
			defer wg.Done()
			var v LanguageView
			var err error
			if lang != "" {
				err = hub.PutJSON(ctx, m, "/api/language", map[string]string{"language": lang}, &v)
			} else {
				err = hub.GetJSON(ctx, m, "/api/language?local=1", &v)
			}
			out[i] = AgentLanguage{Host: m.Host, Language: v.Language}
			if err != nil {
				out[i].Error = err.Error()
			}
		}(i, m)
	}
	wg.Wait()
	return out
}
