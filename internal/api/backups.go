package api

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/backups"
)

// BackupAgent : sauvegardes vues par un agent (le hub rassemble celles de la pile).
type BackupAgent struct {
	Host  string         `json:"host"`
	Items []backups.Item `json:"items"`
	Error string         `json:"error,omitempty"`
}

// GET /api/backups → {"agents":[{"host":"pve","items":[…]}]}
// (?local=1 : seulement cet agent, pour le hub)
func backupRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/backups", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "backups", w, r) {
			return
		}
		self := BackupAgent{Host: opt.ID, Items: []backups.Item{}}
		if opt.Backups != nil {
			self.Items = opt.Backups.Items()
		}
		agents := []BackupAgent{}
		if opt.Backups != nil {
			agents = append(agents, self)
		}
		if r.URL.Query().Get("local") == "" && opt.LogPeers != nil {
			if hub, peers := opt.LogPeers(); hub != nil && len(peers) > 0 {
				ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
				defer cancel()
				out := make([]BackupAgent, len(peers))
				var wg sync.WaitGroup
				for i, m := range peers {
					wg.Add(1)
					go func() {
						defer wg.Done()
						out[i] = BackupAgent{Host: m.Host}
						var v struct{ Agents []BackupAgent }
						if err := hub.GetJSON(ctx, m, "/api/backups?local=1", &v); err != nil {
							out[i].Error = err.Error()
						} else if len(v.Agents) > 0 {
							out[i].Items = v.Agents[0].Items
						}
					}()
				}
				wg.Wait()
				for _, a := range out {
					if len(a.Items) > 0 || a.Error != "" {
						agents = append(agents, a)
					}
				}
			}
		}
		sort.SliceStable(agents, func(i, j int) bool { return agents[i].Host < agents[j].Host })
		writeJSON(w, map[string]any{"agents": agents})
	})))
}
