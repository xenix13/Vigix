package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/logs"
)

// ForwardView : envoi des journaux (syslog ou Graylog), sur cet agent et sur ceux du site.
type ForwardView struct {
	logs.ForwardStatus
	Agents []AgentForward `json:"agents,omitempty"`
}

// AgentForward : état d'un agent du site (vu depuis le hub).
type AgentForward struct {
	Host   string              `json:"host"`
	Status *logs.ForwardStatus `json:"status,omitempty"`
	Error  string              `json:"error,omitempty"`
}

func forwardRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	if opt.LogForward == nil {
		return
	}
	mux.Handle("GET /api/logs/forward", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := ForwardView{ForwardStatus: opt.LogForward.Status()}
		if r.URL.Query().Get("local") != "1" {
			v.Agents = forwardFanOut(r.Context(), opt, http.MethodGet, nil)
		}
		writeJSON(w, v)
	})))
	mux.Handle("PUT /api/logs/forward", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if opt.ProtectGuard != nil { // agent en attente dans une pile : réglages refusés
			if err := opt.ProtectGuard(); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
		}
		var in *config.LogForward
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("réglage illisible")))
			return
		}
		if in != nil && (in.Disabled || in.Host == "") {
			in = nil // arrêt
		}
		if err := logs.Validate(in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if opt.SaveLogForward != nil {
			if err := opt.SaveLogForward(in); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
		}
		opt.LogForward.Set(in)
		v := ForwardView{ForwardStatus: opt.LogForward.Status()}
		// Depuis l'appli : le hub transmet le réglage à tous les agents du site.
		if r.Header.Get(federation.HeaderHub) == "" {
			v.Agents = forwardFanOut(r.Context(), opt, http.MethodPut, in)
		}
		writeJSON(w, v)
	})))
}

func forwardFanOut(ctx context.Context, opt Options, method string, body *config.LogForward) []AgentForward {
	if opt.LogPeers == nil {
		return nil
	}
	hub, peers := opt.LogPeers()
	if hub == nil || len(peers) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := make([]AgentForward, len(peers))
	var wg sync.WaitGroup
	for i, m := range peers {
		wg.Add(1)
		go func(i int, m federation.Member) {
			defer wg.Done()
			var v ForwardView
			var err error
			if method == http.MethodPut {
				var b any = body
				if body == nil {
					b = map[string]bool{"disabled": true}
				}
				err = hub.PutJSON(ctx, m, "/api/logs/forward", b, &v)
			} else {
				err = hub.GetJSON(ctx, m, "/api/logs/forward?local=1", &v)
			}
			out[i] = AgentForward{Host: m.Host}
			if err != nil {
				out[i].Error = err.Error()
			} else {
				out[i].Status = &v.ForwardStatus
			}
		}(i, m)
	}
	wg.Wait()
	return out
}
