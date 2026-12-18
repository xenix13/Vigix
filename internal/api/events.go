package api

import (
	"net/http"
	"strconv"

	"github.com/xenix13/vigix/internal/events"
)

// GET /api/events?days=30&target=NAS → {"events":[{"target":"NAS","start":…,"end":…,…}]}
// Historique des incidents : toutes les offres.
func eventRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/events", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		list := []events.Event{}
		if opt.Events != nil {
			days, _ := strconv.Atoi(r.URL.Query().Get("days"))
			if days <= 0 || days > 90 {
				days = 30
			}
			list = opt.Events.List(days, r.URL.Query().Get("target"))
		}
		writeJSON(w, map[string]any{"events": list})
	})))
}
