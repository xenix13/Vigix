package api

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xenix13/vigix/internal/check"
)

func TestAPI(t *testing.T) {
	store := &Store{}
	store.Set([]check.Result{{Check: "cible", Target: "NAS", Status: check.Critical}, {Check: "resources", Target: "cpu", Status: check.OK}})
	srv := httptest.NewServer(Handler("s3cret", Info{Version: "test", Site: "Maison"}, store, Options{}))
	defer srv.Close()

	get := func(path, token string) *http.Response {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if r := get("/api/health", ""); r.StatusCode != 200 {
		t.Errorf("health sans jeton : %d", r.StatusCode)
	}
	if r := get("/api/status", ""); r.StatusCode != 401 {
		t.Errorf("status sans jeton : attendu 401, obtenu %d", r.StatusCode)
	}
	if r := get("/api/status", "mauvais"); r.StatusCode != 401 {
		t.Errorf("status mauvais jeton : attendu 401, obtenu %d", r.StatusCode)
	}
	r := get("/api/status", "s3cret")
	if r.StatusCode != 200 {
		t.Fatalf("status avec jeton : %d", r.StatusCode)
	}
	var body struct {
		Site    string         `json:"site"`
		Summary map[string]int `json:"summary"`
		Results []check.Result `json:"results"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if body.Site != "Maison" || len(body.Results) != 2 || body.Summary["critical"] != 1 {
		t.Errorf("réponse inattendue : %+v", body)
	}
}

func TestEmptyTokenRefusesAll(t *testing.T) {
	srv := httptest.NewServer(Handler("", Info{}, &Store{}, Options{}))
	defer srv.Close()
	resp, _ := http.Get(srv.URL + "/api/info")
	if resp.StatusCode != 401 {
		t.Fatalf("sans jeton configuré, tout doit être refusé : %d", resp.StatusCode)
	}
}

func TestCert(t *testing.T) {
	dir := t.TempDir()
	c1, fp1, err := EnsureCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, fp2, _ := EnsureCert(dir) // relu, pas régénéré
	if fp1 == "" || fp1 != fp2 || len(fp1) != 95 {
		t.Fatalf("empreintes : %q / %q", fp1, fp2)
	}
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{c1}}
	srv.StartTLS()
	srv.Close()
}
