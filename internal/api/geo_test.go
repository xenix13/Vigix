package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/flows"
	"github.com/xenix13/vigix/internal/geo"
)

func TestCarteDuMonde(t *testing.T) {
	db := geo.NewFixed(map[string]geo.Place{
		"45.57.1.2":      {Lat: 52.37, Lon: 4.9, City: "Amsterdam", CC: "NL", Org: "Netflix"},
		"155.133.248.10": {Lat: 48.86, Lon: 2.35, City: "Paris", CC: "FR", Org: "Valve"},
	}, &geo.Place{Lat: 43.3, Lon: 5.37, City: "Marseille"})
	// Débits : Netflix → TV, poste ↔ Steam, et une adresse publique inconnue de la base.
	v := flows.View{
		Pairs: []flows.Pair{
			{A: "45.57.1.2", B: "192.168.1.30", AB: 3e6, BA: 4e4},
			{A: "155.133.248.10", B: "192.168.1.70", AB: 8e5, BA: 1e4},
			{A: "192.168.1.70", B: "9.9.9.9", AB: 100, BA: 200},
			{A: "192.168.1.10", B: "192.168.1.40", AB: 5e6, BA: 1e5}, // local : pas sur le globe
		},
		Top:   []flows.Total{{A: "45.57.1.2", B: "192.168.1.30", AB: 9e9, BA: 1e8}},
		Names: map[string]string{"45.57.1.2": "ipv4-c001.nflxvideo.net"},
	}
	g := geoView(v, db, geo.OpenSeen(filepath.Join(t.TempDir(), "seen.json")), nil)
	if g.State != "ready" || g.Home == nil || g.Home.City != "Marseille" || g.Unknown != 1 || len(g.Points) != 2 {
		t.Fatalf("%+v", g)
	}
	p := g.Points[0]
	if p.IP != "45.57.1.2" || p.In != 3e6 || p.Out != 4e4 || p.Local != "192.168.1.30" || p.City != "Amsterdam" || p.Name == "" || p.Hour != 9.1e9 {
		t.Fatalf("point : %+v", p)
	}
	if p.New {
		t.Fatal("rien n'est nouveau le premier jour")
	}

	// Par l'API, avec la position fixée dans la configuration.
	var home atomic.Pointer[geo.Place]
	home.Store(&geo.Place{Lat: 1, Lon: 2})
	col := flows.NewCollector()
	srv := httptest.NewServer(Handler("jeton", Info{Host: "pve"}, &Store{}, Options{Flows: col, Geo: db, Home: home.Load, SetHome: func(p *geo.Place) error { home.Store(p); return nil }}))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/geo", nil)
	req.Header.Set("Authorization", "Bearer jeton")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err, resp)
	}
	var out GeoView
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Home == nil || out.Home.Lat != 1 || out.Attribution == "" || out.Points == nil {
		t.Fatalf("%+v", out)
	}
}

func TestLocalURLs(t *testing.T) {
	if got := LocalURLs("192.168.1.5:9100"); len(got) != 1 || got[0] != "https://192.168.1.5:9100" {
		t.Fatalf("%v", got)
	}
	for _, u := range LocalURLs("0.0.0.0:9100") {
		if !strings.HasSuffix(u, ":9100") || strings.Contains(u, "127.0.0.1") {
			t.Fatalf("%v", u)
		}
	}
	if !virtual("docker0") || !virtual("br-3f2a") || virtual("eth0") || virtual("vmbr0") {
		t.Fatal("virtual")
	}
}

func TestFeatureGate(t *testing.T) {
	opt := Options{Feature: func(f string) bool { return f == "protect" }}
	req := httptest.NewRequest("GET", "/api/flows", nil)
	w := httptest.NewRecorder()
	if !locked(opt, "network", w, req) || w.Code != http.StatusPaymentRequired || !strings.Contains(w.Body.String(), `"feature":"network"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if locked(opt, "protect", httptest.NewRecorder(), req) {
		t.Fatal("fonction incluse bloquée")
	}
	req.Header.Set(federation.HeaderHub, "hub")
	if locked(opt, "network", httptest.NewRecorder(), req) {
		t.Fatal("le hub interroge ses agents sans licence propre")
	}
}

func TestSetHome(t *testing.T) {
	var home atomic.Pointer[geo.Place]
	db := geo.NewFixed(nil, &geo.Place{Lat: 47.2, Lon: -1.55, City: "Nantes"})
	srv := httptest.NewServer(Handler("jeton", Info{Host: "pve"}, &Store{}, Options{Flows: flows.NewCollector(), Geo: db,
		Home: home.Load, SetHome: func(p *geo.Place) error { home.Store(p); return nil }}))
	defer srv.Close()
	put := func(body string) int {
		req, _ := http.NewRequest("PUT", srv.URL+"/api/geo/home", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer jeton")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := put(`{"lat":48.11,"lon":-1.68,"city":"Rennes"}`); c != 200 || home.Load().City != "Rennes" {
		t.Fatalf("%d %+v", c, home.Load())
	}
	if c := put(`{"lat":120,"lon":0}`); c != 400 {
		t.Fatalf("hors du globe accepté : %d", c)
	}
	if c := put(`{"auto":true}`); c != 200 || home.Load() != nil {
		t.Fatalf("retour automatique : %d", c)
	}
}
