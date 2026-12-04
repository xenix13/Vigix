package api

import (
	"net/http"

	"github.com/xenix13/vigix/internal/diagnose"
)

// GET /api/diagnostic → {"incidents":[{"target":"NAS","since":…,"cause":"Switch bureau","impact":6,"text":"…"}]}
func diagnosticRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/diagnostic", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "diagnostic", w, r) {
			return
		}
		inc := []diagnose.Incident{}
		if opt.Diagnose != nil {
			if got := opt.Diagnose(); got != nil {
				inc = got
			}
		}
		writeJSON(w, map[string]any{"incidents": inc})
	})))
}
