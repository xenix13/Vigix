package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/geo"
	"github.com/xenix13/vigix/internal/i18n"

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
		if locked(opt, "network", w, r) {
			return
		}
		writeJSON(w, siteFlows(r, opt))
	})))
	if opt.Geo != nil {
		mux.Handle("GET /api/geo", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if locked(opt, "network", w, r) {
				return
			}
			opt.Geo.Ensure()
			var home *geo.Place
			if opt.Home != nil {
				home = opt.Home()
			}
			writeJSON(w, geoView(siteFlows(r, opt), opt.Geo, opt.GeoSeen, home))
		})))
		if opt.SetHome != nil {
			// Position du site sur le globe, choisie dans l'appli (appui long).
			mux.Handle("PUT /api/geo/home", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var in struct {
					Lat, Lon float64
					City     string
					Auto     bool
				}
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, errors.New(i18n.T("position illisible")))
					return
				}
				var p *geo.Place
				if !in.Auto {
					if in.Lat < -90 || in.Lat > 90 || in.Lon < -180 || in.Lon > 180 {
						writeError(w, http.StatusBadRequest, errors.New(i18n.T("position hors du globe")))
						return
					}
					city := strings.TrimSpace(in.City)
					if len(city) > 60 {
						city = city[:60]
					}
					p = &geo.Place{Lat: in.Lat, Lon: in.Lon, City: city}
				}
				if err := opt.SetHome(p); err != nil {
					writeError(w, http.StatusInternalServerError, err)
					return
				}
				writeJSON(w, map[string]bool{"ok": true})
			})))
		}
	}
}

// siteFlows : flux de l'agent, plus ceux des agents du site si c'est le hub.
func siteFlows(r *http.Request, opt Options) flows.View {
	parts := []flows.View{opt.Flows.View()}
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
	return out
}

// GeoPoint : une adresse publique avec qui le site échange, située sur le globe.
type GeoPoint struct {
	IP    string  `json:"ip"`
	Name  string  `json:"name,omitempty"`  // nom DNS
	In    float64 `json:"in"`              // octets/s reçus de cette adresse (en direct)
	Out   float64 `json:"out"`             // octets/s envoyés vers elle
	Hour  uint64  `json:"hour"`            // octets échangés sur l'heure
	Local string  `json:"local,omitempty"` // adresse locale qui lui parle le plus
	New   bool    `json:"new,omitempty"`   // vue pour la première fois depuis moins de 24 h
	geo.Place
}

// GeoView : réponse de /api/geo.
type GeoView struct {
	State       string     `json:"state"` // downloading | ready | error
	Note        string     `json:"note,omitempty"`
	Home        *geo.Place `json:"home,omitempty"`
	Points      []GeoPoint `json:"points"`
	Unknown     int        `json:"unknown"` // adresses publiques non situées
	Attribution string     `json:"attribution"`
}

func geoView(v flows.View, db *geo.DB, seen *geo.Seen, home *geo.Place) GeoView {
	out := GeoView{Attribution: geo.Attribution, Points: []GeoPoint{}}
	out.State, out.Note = db.State()
	if home != nil {
		out.Home = home
	} else if h, ok := db.Home(); ok {
		out.Home = &h
	}
	pts := map[string]*GeoPoint{}
	local := map[string]map[string]float64{}
	get := func(pub string) *GeoPoint {
		p := pts[pub]
		if p == nil {
			p = &GeoPoint{IP: pub, Name: v.Names[pub]}
			pts[pub] = p
		}
		return p
	}
	side := func(a, b string) (pub, loc string, aPublic bool, ok bool) {
		pa, errA := netip.ParseAddr(a)
		pb, errB := netip.ParseAddr(b)
		if errA != nil || errB != nil {
			return "", "", false, false
		}
		switch {
		case flows.Public(pa) && !flows.Public(pb):
			return a, b, true, true
		case flows.Public(pb) && !flows.Public(pa):
			return b, a, false, true
		}
		return "", "", false, false
	}
	for _, pr := range v.Pairs {
		pub, loc, aPub, ok := side(pr.A, pr.B)
		if !ok {
			continue
		}
		p := get(pub)
		if aPub {
			p.In += pr.AB
			p.Out += pr.BA
		} else {
			p.In += pr.BA
			p.Out += pr.AB
		}
		if local[pub] == nil {
			local[pub] = map[string]float64{}
		}
		local[pub][loc] += pr.AB + pr.BA
	}
	for _, t := range v.Top {
		pub, loc, _, ok := side(t.A, t.B)
		if !ok {
			continue
		}
		get(pub).Hour += t.AB + t.BA
		if local[pub] == nil {
			local[pub] = map[string]float64{}
		}
		local[pub][loc] += float64(t.AB+t.BA) / 3600
	}
	for ip, p := range pts {
		addr, _ := netip.ParseAddr(ip)
		place, ok := db.Lookup(addr)
		if !ok {
			out.Unknown++
			continue
		}
		p.Place = place
		best := 0.0
		for l, n := range local[ip] {
			if n > best {
				p.Local, best = l, n
			}
		}
		if seen != nil {
			p.New = seen.Mark(ip)
		}
		out.Points = append(out.Points, *p)
	}
	sort.Slice(out.Points, func(i, j int) bool {
		a, b := out.Points[i], out.Points[j]
		return a.In+a.Out+float64(a.Hour)/3600 > b.In+b.Out+float64(b.Hour)/3600
	})
	if len(out.Points) > 150 {
		out.Points = out.Points[:150]
	}
	return out
}
