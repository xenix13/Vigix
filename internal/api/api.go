// Package api expose l'état de l'agent en HTTPS, protégé par un jeton.
// C'est la porte d'entrée de l'appli Vigix et, plus tard, du hub.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"github.com/xenix13/vigix/internal/backups"
	"github.com/xenix13/vigix/internal/diagnose"
	"github.com/xenix13/vigix/internal/events"
	"github.com/xenix13/vigix/internal/i18n"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/flows"
	"github.com/xenix13/vigix/internal/geo"
	"github.com/xenix13/vigix/internal/history"
	"github.com/xenix13/vigix/internal/license"
	"github.com/xenix13/vigix/internal/logs"
	"github.com/xenix13/vigix/internal/protect"
	"github.com/xenix13/vigix/internal/stack"
)

// Mutate modifie la dernière collecte sur place (ex. une alerte coupée depuis l'appli
// apparaît tout de suite, sans attendre le cycle suivant).
func (s *Store) Mutate(fn func([]check.Result)) {
	s.mu.Lock()
	fn(s.results)
	s.mu.Unlock()
}

// Store garde la dernière collecte, partagée entre l'agent et le serveur.
type Store struct {
	mu      sync.RWMutex
	results []check.Result
	at      time.Time
	hubSeen time.Time // dernière interrogation par le hub
}

// MarkHub note que le hub vient d'interroger l'agent.
func (s *Store) MarkHub() {
	s.mu.Lock()
	s.hubSeen = time.Now()
	s.mu.Unlock()
}

// Managed indique si le hub a interrogé l'agent depuis moins de « within ».
func (s *Store) Managed(within time.Duration) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !s.hubSeen.IsZero() && time.Since(s.hubSeen) < within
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
	// Addresses : adresses actuelles de l'API sur le réseau local, pour que
	// l'appli corrige celle du site après un changement de plan d'adressage.
	Addresses []string `json:"addresses,omitempty"`
}

// Options complète l'API pour la fédération.
type Options struct {
	ID      string                         // identifiant de l'agent
	Hub     *federation.Hub                // non nil si cet agent est le hub
	OnJoin  func(m federation.JoinRequest) // nouvelle demande d'adhésion à valider
	History *history.Store                 // historique des valeurs chiffrées (graphiques)
	// SetAlert active ou coupe les alertes d'un élément (module + nom tel qu'affiché).
	SetAlert func(check, target string, alert bool) error
	// Carte : liens « branché sur » (vue physique), lus et modifiés par l'appli.
	Diagnose  func() []diagnose.Incident // pannes en cours, expliquées
	Backups   *backups.Audit             // contrôle approfondi des sauvegardes
	Reports   Reports                    // rapports mensuels
	Events    *events.Log                // historique des incidents
	SNMP      SNMP                       // équipements réseau interrogés en SNMP
	Uplinks   func() map[string]string
	SetUplink func(node, parent string) error
	// ExtraToken : jeton supplémentaire accepté (celui de la pile, pour l'appli
	// et les autres agents quand cet agent prend le relais).
	ExtraToken func() string
	// Stack : fonctionnement en pile (maître / secours).
	Stack Stack
	// Update : mises à jour des agents depuis l'appli.
	Update Updater
	// License : licence du site, transmise par l'appli après connexion au compte.
	License *license.Store
	// OnLicense : appelée après l'enregistrement d'une nouvelle licence (copie sur la pile).
	OnLicense func()
	// Logs : journaux de l'agent ; LogPeers : hub et agents du site à interroger aussi.
	Logs    *logs.Store
	Flows   *flows.Collector
	Geo     *geo.DB           // carte du monde : base DB-IP Lite
	GeoSeen *geo.Seen         // adresses publiques déjà vues (repérer les nouvelles)
	Home    func() *geo.Place // position du site fixée dans la configuration (nil : automatique)
	// PublicIP : adresse publique du site vue d'Internet ("" si inconnue), affichée par l'appli.
	PublicIP func() string
	// SetHome fixe la position du site depuis l'appli (nil : position automatique).
	SetHome  func(*geo.Place) error
	LogPeers func() (*federation.Hub, []federation.Member)
	// LogForward : copie des journaux vers un serveur syslog ou Graylog ; SaveLogForward l'enregistre dans la config.
	LogForward     *logs.Forwarder
	SaveLogForward func(*config.LogForward) error
	// SaveLogCategories enregistre les règles de classement des journaux dans la config.
	SaveLogCategories func([]config.LogCategory) error
	// SaveLanguage enregistre la langue de l'agent dans la config.
	SaveLanguage func(string) error
	// Center : jetons de Vigix Center, aux droits limités (nil : aucun Center admis).
	Center *CenterAuth
	// Feature : l'offre en vigueur inclut-elle cette fonction (network, protect, stack) ?
	Feature func(string) bool
	// Addresses : adresses actuelles de l'API (calculées à chaque demande).
	Addresses func() []string
	// Protect : surveillance du réseau (hub) ; ProtectGuard refuse les changements hors du primaire.
	Protect      *protect.Protect
	ProtectGuard func() error
}

// Updater met à jour la pile d'agents.
type Updater interface {
	View(ctx context.Context) any
	Start(ctx context.Context) error
	Self(ctx context.Context, version string) error
}

// Stack est le rôle de l'agent dans la pile.
type Stack interface {
	Status() stack.Status
	View() any
	Sync(*stack.State) error
	Switchover() error
	SetPriority(id string, priority int) error
}

// Handler renvoie les routes de l'API :
//
//	GET    /api/health              sans jeton : {"ok":true,"id":…,"hub":…}
//	GET    /api/info                version, site, hôte, modules actifs
//	GET    /api/status              dernière collecte complète + compteurs par état
//
// Sur le hub uniquement :
//
//	POST   /api/join                sans jeton : demande d'adhésion d'un agent (en attente)
//	GET    /api/agents              agents connus (validés et en attente)
//	POST   /api/agents/{id}/accept  valider un agent
//	DELETE /api/agents/{id}         refuser une demande ou retirer un agent
func Handler(token string, info Info, store *Store, opt Options) http.Handler {
	mux := http.NewServeMux()
	auth := func(next http.Handler) http.Handler { return authorize(token, opt.ExtraToken, opt.Center, store, next) }
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "id": opt.ID, "hub": opt.Hub != nil})
	})
	mux.Handle("GET /api/info", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := info
		if opt.Addresses != nil {
			v.Addresses = opt.Addresses()
		}
		writeJSON(w, v)
	})))
	mux.Handle("GET /api/status", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		results, at := store.Get()
		counts := map[check.Status]int{}
		for _, res := range results {
			counts[res.Status]++
		}
		v := map[string]any{
			"site": info.Site, "host": info.Host, "collected_at": at,
			"summary": counts, "results": results,
		}
		if opt.PublicIP != nil {
			if ip := opt.PublicIP(); ip != "" {
				v["public_ip"] = ip
			}
		}
		writeJSON(w, v)
	})))

	logRoutes(mux, auth, opt)
	flowRoutes(mux, auth, opt)
	protectRoutes(mux, auth, opt)
	diagnosticRoutes(mux, auth, opt)
	backupRoutes(mux, auth, opt)
	reportRoutes(mux, auth, opt)
	eventRoutes(mux, auth, opt)
	snmpRoutes(mux, auth, opt)
	categoryRoutes(mux, auth, opt)
	forwardRoutes(mux, auth, opt)
	languageRoutes(mux, auth, opt)
	centerRoutes(mux, auth, opt)

	// GET /api/history?agent=<machine|->&check=<module>&hours=<1..24>&points=<max>
	if opt.History != nil {
		mux.Handle("GET /api/history", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			hours, _ := strconv.Atoi(q.Get("hours"))
			if hours <= 0 || hours > 24 {
				hours = 24
			}
			points, _ := strconv.Atoi(q.Get("points"))
			if points <= 0 || points > 1440 {
				points = 240
			}
			series := opt.History.Query(q.Get("agent"), q.Get("check"), time.Duration(hours)*time.Hour, points)
			if series == nil {
				series = []history.Series{}
			}
			writeJSON(w, series)
		})))
	}

	// PUT /api/alerts {"check":"cible","target":"Téléphone","alert":false}
	if opt.SetAlert != nil {
		mux.Handle("PUT /api/alerts", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Check  string `json:"check"`
				Target string `json:"target"`
				Alert  bool   `json:"alert"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil || req.Check == "" || req.Target == "" {
				http.Error(w, i18n.T(`{"error":"requête illisible"}`), http.StatusBadRequest)
				return
			}
			if err := opt.SetAlert(req.Check, req.Target, req.Alert); err != nil {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			store.Mutate(func(results []check.Result) {
				for i := range results {
					if results[i].Check == req.Check && results[i].Target == req.Target {
						if results[i].Labels == nil {
							results[i].Labels = map[string]string{}
						}
						if req.Alert {
							delete(results[i].Labels, check.LabelNoAlert)
						} else {
							results[i].Labels[check.LabelNoAlert] = "true"
						}
					}
				}
			})
			writeJSON(w, map[string]bool{"alert": req.Alert})
		})))
	}

	// GET /api/map → {"uplinks":{"Imprimante":"Switch bureau"}}
	// PUT /api/map/uplink {"node":"Imprimante","parent":"Switch bureau"} (parent vide : retire)
	if opt.Uplinks != nil && opt.SetUplink != nil {
		mux.Handle("GET /api/map", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			up := opt.Uplinks()
			if up == nil {
				up = map[string]string{}
			}
			// auto : branchements lus dans la table des adresses MAC des switchs (SNMP).
			auto := map[string]any{}
			if opt.SNMP != nil {
				for n, l := range opt.SNMP.Uplinks() {
					auto[n] = l
				}
			}
			writeJSON(w, map[string]any{"uplinks": up, "auto": auto})
		})))
		mux.Handle("PUT /api/map/uplink", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct{ Node, Parent string }
			if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil || req.Node == "" {
				http.Error(w, i18n.T(`{"error":"requête illisible"}`), http.StatusBadRequest)
				return
			}
			if err := opt.SetUplink(req.Node, req.Parent); err != nil {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, map[string]string{"node": req.Node, "parent": req.Parent})
		})))
	}

	// Pile :
	//	GET  /api/stack/status   rôle de cet agent (interrogé par les autres agents)
	//	GET  /api/stack          agents de la pile, maître et secours (pour l'appli)
	//	POST /api/stack/sync     état copié par le maître (jeton propre de l'agent)
	//	POST /api/stack/switchover  le maître cède sa place (test de bascule)
	//	PUT  /api/stack/priority {"id":…,"priority":…}
	if st := opt.Stack; st != nil {
		mux.Handle("GET /api/stack/status", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, st.Status())
		})))
		mux.Handle("GET /api/stack", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, st.View())
		})))
		mux.Handle("POST /api/stack/sync", authorize(token, nil, nil, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in stack.State
			if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&in); err != nil {
				http.Error(w, i18n.T(`{"error":"état illisible"}`), http.StatusBadRequest)
				return
			}
			if err := st.Sync(&in); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		})))
		mux.Handle("POST /api/stack/switchover", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := st.Switchover(); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		})))
		mux.Handle("PUT /api/stack/priority", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				ID       string `json:"id"`
				Priority int    `json:"priority"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil || req.ID == "" {
				http.Error(w, i18n.T(`{"error":"requête illisible"}`), http.StatusBadRequest)
				return
			}
			if err := st.SetPriority(req.ID, req.Priority); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, req)
		})))
	}

	// Mises à jour :
	//	GET  /api/update        versions de la pile et dernière version publiée
	//	POST /api/update        met la pile à jour (secours d'abord, maître en dernier)
	//	POST /api/update/self   cet agent se met à jour (demandé par le maître, jeton propre)
	if up := opt.Update; up != nil {
		mux.Handle("GET /api/update", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// ?refresh=1 : redemander à GitHub la dernière version (écran ouvert par l'utilisateur).
			if rf, ok := up.(interface{ Refresh() }); ok && r.URL.Query().Get("refresh") == "1" {
				rf.Refresh()
			}
			writeJSON(w, up.View(r.Context()))
		})))
		mux.Handle("POST /api/update", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := up.Start(r.Context()); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, up.View(r.Context()))
		})))
		mux.Handle("POST /api/update/self", authorize(token, nil, nil, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Version string `json:"version"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req)
			if err := up.Self(r.Context(), req.Version); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		})))
	}

	// Licence :
	//	GET    /api/license   offre en vigueur
	//	PUT    /api/license   nouvelle licence {"license": "…", "refresh_url": "…", "refresh_key": "…"}
	//	                      (vérifiée hors ligne ; la clé de site permet à l'agent de la renouveler seul)
	//	DELETE /api/license   oubli (déconnexion du compte)
	if lic := opt.License; lic != nil {
		mux.Handle("GET /api/license", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, lic.Status(time.Now()))
		})))
		mux.Handle("PUT /api/license", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				License    string `json:"license"`
				RefreshURL string `json:"refresh_url"`
				RefreshKey string `json:"refresh_key"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req)
			changed, err := lic.Set(req.License)
			if err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			if req.RefreshKey != "" {
				if err := lic.SetRefresh(license.Refresh{URL: req.RefreshURL, Key: req.RefreshKey}); err != nil {
					writeError(w, http.StatusBadRequest, err)
					return
				}
			}
			if changed && opt.OnLicense != nil {
				opt.OnLicense()
			}
			writeJSON(w, lic.Status(time.Now()))
		})))
		mux.Handle("DELETE /api/license", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := lic.Clear(); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			if opt.OnLicense != nil {
				opt.OnLicense()
			}
			writeJSON(w, lic.Status(time.Now()))
		})))
	}

	if h := opt.Hub; h != nil {
		mux.HandleFunc("POST /api/join", func(w http.ResponseWriter, r *http.Request) {
			var req federation.JoinRequest
			if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
				http.Error(w, i18n.T(`{"error":"requête illisible"}`), http.StatusBadRequest)
				return
			}
			pending, err := h.Join(req)
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
				return
			}
			if pending && opt.OnJoin != nil {
				opt.OnJoin(req)
			}
			w.WriteHeader(http.StatusAccepted)
			writeJSON(w, map[string]string{"status": i18n.T("en attente de validation")})
		})
		mux.Handle("GET /api/agents", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, h.List())
		})))
		mux.Handle("POST /api/agents/{id}/accept", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			m, err := h.Accept(r.PathValue("id"))
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
				return
			}
			m.Token = ""
			writeJSON(w, m)
		})))
		mux.Handle("DELETE /api/agents/{id}", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			m, err := h.Remove(r.PathValue("id"))
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
				return
			}
			m.Token = ""
			writeJSON(w, m)
		})))
	}
	return mux
}

// authorize exige « Authorization: Bearer <jeton> » (comparaison à temps constant)
// et note les interrogations du hub (en-tête X-Vigix-Hub).
func authorize(token string, extra func() string, center *CenterAuth, store *Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(headerCenter) // posé par le hub seulement
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		ok := token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
		if !ok && extra != nil {
			if e := extra(); len(e) >= 24 {
				ok = subtle.ConstantTimeCompare([]byte(got), []byte(e)) == 1
			}
		}
		if !ok && center != nil {
			// Jeton d'un Vigix Center : jamais pris pour le hub du site, droits limités.
			r.Header.Del(federation.HeaderHub)
			if center.serveCenter(got, w, r, next) {
				return
			}
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="vigix"`)
			http.Error(w, i18n.T(`{"error":"jeton manquant ou invalide"}`), http.StatusUnauthorized)
			return
		}
		if r.Header.Get(federation.HeaderHub) != "" && store != nil {
			store.MarkHub()
		}
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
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
