package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// Jetons de Vigix Center : chaque Center qui suit le site a son propre jeton, aux droits
// limités et fixés ici, sur le hub. Center est traité comme un inconnu qui connaît un jeton :
// lecture, une courte liste de réglages, et rien qui exécute, détourne les alertes ou les
// journaux, ou ouvre le site à d'autres machines.

// CenterAuth garde les jetons de Center du site (center.json, seulement leur empreinte).
type CenterAuth struct {
	path     string
	readOnly func() bool

	mu    sync.Mutex
	mtime time.Time
	keys  []centerKey
	rate  map[string]*bucket
}

type centerKey struct {
	ID      string    `json:"id"`
	Label   string    `json:"label"`
	Hash    string    `json:"hash"` // SHA-256 du jeton, en hexadécimal : le jeton lui-même n'est pas gardé
	Created time.Time `json:"created"`
}

// MaxCenters : nombre de Center qui peuvent suivre un même site.
const MaxCenters = 4

// centerRate : requêtes par minute admises pour un Center.
const centerRate = 300

// OpenCenterAuth lit center.json dans dir. readOnly (peut être nil) : Center en lecture seule.
func OpenCenterAuth(path string, readOnly func() bool) *CenterAuth {
	c := &CenterAuth{path: path, readOnly: readOnly, rate: map[string]*bucket{}}
	c.reloadLocked()
	return c
}

// reloadLocked relit le fichier s'il a changé (révocation par « vigix hub revoke-center »).
func (c *CenterAuth) reloadLocked() {
	st, err := os.Stat(c.path)
	if err != nil {
		c.keys, c.mtime = nil, time.Time{}
		return
	}
	if st.ModTime().Equal(c.mtime) {
		return
	}
	var keys []centerKey
	if b, err := os.ReadFile(c.path); err == nil && json.Unmarshal(b, &keys) == nil {
		c.keys = keys
	}
	c.mtime = st.ModTime()
}

func (c *CenterAuth) saveLocked() error {
	b, _ := json.MarshalIndent(c.keys, "", "  ")
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.path); err != nil {
		return err
	}
	if st, err := os.Stat(c.path); err == nil {
		c.mtime = st.ModTime()
	}
	return nil
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Enroll crée le jeton d'un Center (un nouvel enrôlement du même nom remplace l'ancien).
func (c *CenterAuth) Enroll(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" || len(label) > 80 {
		return "", errors.New(i18n.T("nom de Center invalide"))
	}
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	id := make([]byte, 6)
	rand.Read(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reloadLocked()
	keys := c.keys[:0:0]
	for _, k := range c.keys {
		if k.Label != label {
			keys = append(keys, k)
		}
	}
	if len(keys) >= MaxCenters {
		return "", errors.New(i18n.T("trop de Vigix Center suivent déjà ce site"))
	}
	c.keys = append(keys, centerKey{ID: hex.EncodeToString(id), Label: label, Hash: hashToken(token), Created: time.Now().UTC()})
	if err := c.saveLocked(); err != nil {
		return "", err
	}
	log.Printf(i18n.T("Vigix Center « %s » peut désormais suivre ce site (droits limités)"), label)
	return token, nil
}

// RevokeAll retire tous les jetons de Center.
func (c *CenterAuth) RevokeAll() (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reloadLocked()
	n := len(c.keys)
	c.keys = nil
	return n, c.saveLocked()
}

// match renvoie le Center qui porte ce jeton, s'il y en a un.
func (c *CenterAuth) match(token string) (centerKey, bool) {
	if len(token) < 32 {
		return centerKey{}, false
	}
	h := hashToken(token)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reloadLocked()
	for _, k := range c.keys {
		if subtle.ConstantTimeCompare([]byte(h), []byte(k.Hash)) == 1 {
			return k, true
		}
	}
	return centerKey{}, false
}

// allow applique le débit maximal d'un Center.
func (c *CenterAuth) allow(id string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.rate[id]
	if b == nil {
		b = &bucket{tokens: centerRate, last: now}
		c.rate[id] = b
	}
	b.tokens += now.Sub(b.last).Minutes() * centerRate
	if b.tokens > centerRate {
		b.tokens = centerRate
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

type bucket struct {
	tokens float64
	last   time.Time
}

// centerReads : ce que Center peut lire. Ni /api/info, ni /api/stack (copie complète de
// l'état, jetons compris), ni la licence.
var centerReads = map[string]bool{
	"/api/status": true, "/api/history": true, "/api/events": true, "/api/map": true,
	"/api/flows": true, "/api/geo": true, "/api/protect": true, "/api/logs": true,
	"/api/logs/patterns": true, "/api/logs/categories": true, "/api/logs/forward": true,
	"/api/backups": true, "/api/reports": true, "/api/snmp": true, "/api/diagnostic": true,
	"/api/agents": true, "/api/update": true, "/api/language": true, "/api/stack/status": true,
}

// centerWrites : les seuls réglages permis à Center. Exclus exprès : canaux d'alerte,
// transfert des journaux (on pourrait les envoyer ailleurs), cibles et SNMP (scanner le
// réseau du client), appairage, agents à valider ou retirer, licence, priorités de la pile.
var centerWrites = map[string]bool{
	"PUT /api/alerts":           true, // couper ou rétablir les alertes d'un élément
	"PUT /api/map/uplink":       true, // liens de la carte
	"PUT /api/language":         true,
	"PUT /api/logs/categories":  true, // règles de classement
	"POST /api/protect/approve": true, // « c'est à moi » sur un nouvel appareil
	"POST /api/update":          true, // demande de mise à jour : le hub vérifie lui-même la signature
}

// centerAllowed : la requête est-elle permise à un Center ?
func centerAllowed(method, path string, readOnly bool) bool {
	if method == http.MethodGet {
		if centerReads[path] {
			return true
		}
		// GET /api/reports/2026-12 (un rapport)
		rest, ok := strings.CutPrefix(path, "/api/reports/")
		return ok && rest != "" && !strings.Contains(rest, "/")
	}
	if readOnly {
		return false
	}
	if centerWrites[method+" "+path] {
		return true
	}
	// POST /api/reports/2026-12/send : envoi du rapport aux destinataires déjà réglés sur le site
	if rest, ok := strings.CutPrefix(path, "/api/reports/"); ok && method == http.MethodPost {
		month, tail, _ := strings.Cut(rest, "/")
		return month != "" && tail == "send"
	}
	return false
}

// serveCenter traite une requête portée par un jeton de Center ; false si ce n'en est pas un.
func (c *CenterAuth) serveCenter(token string, w http.ResponseWriter, r *http.Request, next http.Handler) bool {
	k, ok := c.match(token)
	if !ok {
		return false
	}
	readOnly := c.readOnly != nil && c.readOnly()
	switch {
	case !c.allow(k.ID, time.Now()):
		writeError(w, http.StatusTooManyRequests, errors.New(i18n.T("trop de requêtes de Vigix Center")))
	case !centerAllowed(r.Method, r.URL.Path, readOnly):
		log.Printf(i18n.T("Vigix Center « %s » : requête refusée (%s %s)"), k.Label, r.Method, r.URL.Path)
		writeError(w, http.StatusForbidden, errors.New(i18n.T("non permis à Vigix Center sur ce site")))
	default:
		if r.Method != http.MethodGet {
			log.Printf(i18n.T("Vigix Center « %s » : %s %s"), k.Label, r.Method, r.URL.Path)
		}
		r.Header.Set(headerCenter, k.Label)
		next.ServeHTTP(w, r)
	}
	return true
}

// headerCenter : posé par le hub sur une requête venue d'un Center (jamais accepté de l'extérieur).
const headerCenter = "X-Vigix-Center"

// centerRoutes : enrôlement d'un Center, avec le jeton complet du site (celui de l'appli).
func centerRoutes(mux *http.ServeMux, full func(http.Handler) http.Handler, opt Options) {
	if opt.Center == nil {
		return
	}
	mux.Handle("POST /api/center/enroll", full(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Label string `json:"label"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("réglage illisible")))
			return
		}
		token, err := opt.Center.Enroll(in.Label)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]string{"token": token})
	})))
}
