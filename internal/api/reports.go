package api

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/report"
)

// Reports : rapports mensuels (offre Entreprise).
type Reports interface {
	Months() []report.Month
	Summary(month string) (*report.Summary, error)
	Send(ctx context.Context, month string) error
	CanEmail() bool
}

var monthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

// GET  /api/reports              → {"months":[…],"email":true}
// GET  /api/reports/{month}      → le rapport du mois (AAAA-MM)
// POST /api/reports/{month}/send → l'envoie par e-mail tout de suite
func reportRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/reports", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "reports", w, r) {
			return
		}
		months, email := []report.Month{}, false
		if opt.Reports != nil {
			if m := opt.Reports.Months(); m != nil {
				months = m
			}
			email = opt.Reports.CanEmail()
		}
		writeJSON(w, map[string]any{"months": months, "email": email})
	})))
	mux.Handle("GET /api/reports/{month}", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "reports", w, r) {
			return
		}
		m := r.PathValue("month")
		if opt.Reports == nil || !monthRe.MatchString(m) {
			http.Error(w, i18n.T(`{"error":"mois inconnu"}`), http.StatusNotFound)
			return
		}
		s, err := opt.Reports.Summary(m)
		if err != nil || s == nil {
			http.Error(w, i18n.T(`{"error":"aucun rapport pour ce mois"}`), http.StatusNotFound)
			return
		}
		writeJSON(w, s)
	})))
	mux.Handle("POST /api/reports/{month}/send", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "reports", w, r) {
			return
		}
		m := r.PathValue("month")
		if opt.Reports == nil || !monthRe.MatchString(m) {
			http.Error(w, i18n.T(`{"error":"mois inconnu"}`), http.StatusNotFound)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		if err := opt.Reports.Send(ctx, m); err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, map[string]any{"sent": time.Now()})
	})))
}
