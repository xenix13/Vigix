// Package api expose l'état de l'agent en HTTPS, protégé par un jeton.
// C'est la porte d'entrée de l'appli Vigix et, plus tard, du hub.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

// Store garde la dernière collecte, partagée entre l'agent et le serveur.
type Store struct {
	mu      sync.RWMutex
	results []check.Result
	at      time.Time
}

func (s *Store) Set(r []check.Result) {
	s.mu.Lock()
	s.results, s.at = r, time.Now()
	s.mu.Unlock()
}

func (s *Store) Get() ([]check.Result, time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.results, s.at
}

// Info décrit l'agent.
type Info struct {
	Version string   `json:"version"`
	Site    string   `json:"site,omitempty"`
	Host    string   `json:"host"`
	OS      string   `json:"os"`
	Modules []string `json:"modules"`
	Started string   `json:"started"`
}

// Handler renvoie les routes de l'API :
//
//	GET /api/health   sans jeton : {"ok":true}, pour vérifier que l'agent répond
//	GET /api/info     version, site, hôte, modules actifs
//	GET /api/status   dernière collecte complète + compteurs par état
func Handler(token string, info Info, store *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.Handle("GET /api/info", auth(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, info)
	})))
	mux.Handle("GET /api/status", auth(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		results, at := store.Get()
		counts := map[check.Status]int{}
		for _, res := range results {
			counts[res.Status]++
		}
		writeJSON(w, map[string]any{
			"site": info.Site, "host": info.Host, "collected_at": at,
			"summary": counts, "results": results,
		})
	})))
	return mux
}

// auth exige « Authorization: Bearer <jeton> » (comparaison à temps constant).
func auth(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="vigix"`)
			http.Error(w, `{"error":"jeton manquant ou invalide"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// Hostname renvoie le nom de la machine.
func Hostname() string {
	h, _ := os.Hostname()
	return h
}
