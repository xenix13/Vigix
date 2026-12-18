package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xenix13/vigix/internal/federation"
)

func TestCenterToken(t *testing.T) {
	dir := t.TempDir()
	readOnly := false
	ca := OpenCenterAuth(filepath.Join(dir, "center.json"), func() bool { return readOnly })
	var seen *http.Request
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r; w.WriteHeader(200) })
	h := authorize("jeton-complet-du-site-0123456789", nil, ca, nil, next)
	call := func(token, method, path string, hdr ...string) int {
		seen = nil
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+token)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	tok, err := ca.Enroll("Center du labo")
	if err != nil || len(tok) < 32 {
		t.Fatal(tok, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "center.json")); strings.Contains(string(b), tok) {
		t.Fatal("le jeton lui-même ne doit pas être gardé sur le hub")
	}

	// Lecture et réglages permis.
	for _, c := range [][2]string{{"GET", "/api/status"}, {"GET", "/api/reports/2026-12"}, {"PUT", "/api/alerts"}, {"POST", "/api/update"}, {"POST", "/api/reports/2026-12/send"}} {
		if code := call(tok, c[0], c[1]); code != 200 {
			t.Errorf("%s %s : %d, permis attendu", c[0], c[1], code)
		}
	}
	// Interdits : canaux et transfert des journaux, cibles, SNMP, agents, licence, état complet, enrôlement.
	for _, c := range [][2]string{
		{"PUT", "/api/logs/forward"}, {"PUT", "/api/snmp"}, {"POST", "/api/agents/x/accept"}, {"DELETE", "/api/agents/x"},
		{"PUT", "/api/license"}, {"GET", "/api/license"}, {"GET", "/api/stack"}, {"GET", "/api/info"}, {"POST", "/api/stack/sync"},
		{"POST", "/api/center/enroll"}, {"PUT", "/api/stack/priority"}, {"POST", "/api/update/self"}, {"PUT", "/api/geo/home"},
	} {
		if code := call(tok, c[0], c[1]); code != http.StatusForbidden {
			t.Errorf("%s %s : %d, refus attendu", c[0], c[1], code)
		}
	}
	// Center ne peut pas se faire passer pour le hub de la pile, ni poser lui-même son nom.
	call(tok, "GET", "/api/status", federation.HeaderHub, "1")
	if seen == nil || seen.Header.Get(federation.HeaderHub) != "" || seen.Header.Get(headerCenter) != "Center du labo" {
		t.Fatalf("en-têtes : %v", seen.Header)
	}
	call("jeton-complet-du-site-0123456789", "GET", "/api/status", headerCenter, "faux")
	if seen.Header.Get(headerCenter) != "" {
		t.Fatal("l'en-tête Center ne doit jamais venir de l'extérieur")
	}

	// Lecture seule réglée sur le site.
	readOnly = true
	if call(tok, "PUT", "/api/alerts") != http.StatusForbidden || call(tok, "GET", "/api/status") != 200 {
		t.Fatal("lecture seule")
	}
	readOnly = false

	// Mauvais jeton, puis révocation sur place.
	if call("x"+tok, "GET", "/api/status") != http.StatusUnauthorized {
		t.Fatal("mauvais jeton accepté")
	}
	if n, _ := ca.RevokeAll(); n != 1 || call(tok, "GET", "/api/status") != http.StatusUnauthorized {
		t.Fatal("révocation")
	}
}

func TestCenterRateLimit(t *testing.T) {
	ca := OpenCenterAuth(filepath.Join(t.TempDir(), "center.json"), nil)
	tok, _ := ca.Enroll("c")
	h := authorize("jeton-complet-du-site-0123456789", nil, ca, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	limited := false
	for i := 0; i < centerRate+5; i++ {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		limited = limited || w.Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("débit non limité")
	}
}
