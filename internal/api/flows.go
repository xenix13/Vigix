package api

import (
	"net/http"
	"time"

	"github.com/xenix13/vigix/internal/flows"
)

// GET /api/flows : débits en direct entre adresses, trafic Internet de
// l'heure, plus gros échanges. Le hub ajoute ce que voient les agents du site
// (une même conversation vue par deux agents n'est comptée qu'une fois).
func flowRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	c := opt.Flows
	if c == nil {
		return
	}
	mux.Handle("GET /api/flows", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := []flows.View{c.View()}
		errs := map[string]string{}
		if r.URL.Query().Get("local") != "1" {
			fanOut(r.Context(), opt, "/api/flows?local=1", func() any { return &flows.View{} }, func(host string, v any, err error) {
				if err != nil {
					errs[host] = err.Error()
					return
				}
				view := v.(*flows.View)
				for i := range view.Sources {
					view.Sources[i].Name = host + " · " + view.Sources[i].Name
				}
				parts = append(parts, *view)
			})
		}
		out := flows.Merge(time.Now().UnixMilli(), parts...)
		if len(errs) > 0 {
			out.Errors = errs
		}
		writeJSON(w, out)
	})))
}
