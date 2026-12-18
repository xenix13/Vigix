package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/logs"
)

func TestJournauxDuSite(t *testing.T) {
	now := time.Now()
	open := func() *logs.Store {
		st, err := logs.Open(t.TempDir(), logs.Options{MinFree: 1, MinFreePct: 0.001})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		return st
	}
	// Un agent membre (NAS) avec ses journaux.
	nasLogs := open()
	for i := 0; i < 3; i++ {
		nasLogs.Add(logs.Entry{T: now.Add(-10 * time.Minute).UnixMilli(), L: logs.Err, H: "NAS", S: "kernel", M: "ata3 : erreur de lecture"})
	}
	nasLogs.Add(logs.Entry{T: now.Add(-9 * time.Minute).UnixMilli(), L: logs.Crit, H: "NAS", S: "kernel", M: "md2 dégradé"})
	member := httptest.NewTLSServer(Handler("jeton-nas", Info{Host: "NAS"}, &Store{}, Options{Logs: nasLogs}))
	defer member.Close()
	sum := sha256.Sum256(member.Certificate().Raw)

	// Le hub (pve), ses journaux, et un agent injoignable.
	pveLogs := open()
	pveLogs.Add(logs.Entry{T: now.Add(-5 * time.Minute).UnixMilli(), L: logs.Err, H: "pve", S: "pvedaemon", M: "sauvegarde échouée"})
	pveLogs.Add(logs.Entry{T: now.Add(-1 * time.Minute).UnixMilli(), L: logs.Info, H: "pve", S: "sshd", M: "connexion acceptée"})
	hub := federation.NewStatic("pve", []federation.Member{
		{ID: "nas", Host: "NAS", URL: member.URL, Fingerprint: hex.EncodeToString(sum[:]), Token: "jeton-nas"},
		{ID: "off", Host: "DC01", URL: "https://127.0.0.1:1", Fingerprint: "00", Token: "x"},
	})
	srv := httptest.NewServer(Handler("jeton-pve", Info{Host: "pve"}, &Store{}, Options{
		Logs:     pveLogs,
		LogPeers: func() (*federation.Hub, []federation.Member) { return hub, hub.Accepted() },
	}))
	defer srv.Close()

	get := func(path string, out any) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer jeton-pve")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s : %v %v", path, err, resp)
		}
		defer resp.Body.Close()
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	var r logs.Result
	get("/api/logs", &r)
	if r.Total != 6 || len(r.Entries) != 4 {
		t.Fatalf("total %d, %d lignes : %+v", r.Total, len(r.Entries), r.Entries)
	}
	if r.Entries[0].H != "pve" || r.Entries[3].H != "NAS" || r.Entries[3].N != 3 {
		t.Fatalf("ordre ou regroupement : %+v", r.Entries)
	}
	if r.Levels["crit"] != 1 || r.Levels["err"] != 4 || r.Hosts[0].Name != "NAS" {
		t.Fatalf("compteurs : %v %v", r.Levels, r.Hosts)
	}
	if r.Errors["DC01"] == "" || r.Errors["NAS"] != "" {
		t.Fatalf("erreurs : %v", r.Errors)
	}
	n := 0
	for _, b := range r.Hist {
		n += b.Crit + b.Err + b.Warn + b.Info
	}
	if n != 6 {
		t.Fatalf("histogramme fusionné : %d", n)
	}

	// Recherche transmise aux agents.
	get("/api/logs?q="+"h%C3%B4te%3ANAS+niveau%3Acritique", &r)
	if r.Total != 1 || r.Entries[0].M != "md2 dégradé" {
		t.Fatalf("recherche : %+v", r)
	}
	// Période.
	get("/api/logs?since="+strconv.FormatInt(now.Add(-2*time.Minute).UnixMilli(), 10), &r)
	if r.Total != 1 || r.Entries[0].S != "sshd" {
		t.Fatalf("période : %+v", r)
	}
	var p struct{ Patterns []logs.Pattern }
	get("/api/logs/patterns", &p)
	if len(p.Patterns) != 1 || p.Patterns[0].Host != "NAS" || p.Patterns[0].N != 3 {
		t.Fatalf("motifs : %+v", p.Patterns)
	}
}
