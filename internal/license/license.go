// Package license vérifie hors ligne la licence Vigix d'un site.
//
// La licence est délivrée par le serveur de comptes (server/). L'appli la
// transmet au hub avec une clé de site, qui permet ensuite à l'agent de la
// renouveler seul chaque jour. Format : base64url(JSON) "." base64url(signature
// Ed25519 de la première partie). Elle court jusqu'à la fin de la période
// d'abonnement (31 jours au plus). Abonnement résilié : retour au niveau gratuit
// dès la fin de la période. Abonnement qui se renouvelle mais licence pas encore
// rafraîchie (serveur ou réseau indisponible) : 14 jours de grâce.
package license

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// PublicKey : clé publique Ed25519 des licences (base64), fixée à la compilation
// (-X github.com/xenix13/vigix/internal/license.PublicKey=…). Distincte de celle
// des mises à jour.
var PublicKey = ""

// Grace : délai après l'échéance pendant lequel l'offre reste active
// (serveur injoignable, appli pas ouverte…).
const Grace = 14 * 24 * time.Hour

// Info est le contenu signé d'une licence.
type Info struct {
	V         int      `json:"v"`
	AccountID string   `json:"account_id"`
	Email     string   `json:"email"`
	Plan      string   `json:"plan"`
	Trial     bool     `json:"trial"`     // essai de 15 jours
	Renews    bool     `json:"renews"`    // renouvellement automatique actif
	MaxHosts  int      `json:"max_hosts"` // agents du site, hub compris (0 : illimité)
	Features  []string `json:"features"`
	Issued    int64    `json:"issued"`
	Expires   int64    `json:"expires"`
}

var b64 = base64.RawURLEncoding

// Parse vérifie la signature d'une licence et renvoie son contenu.
func Parse(token string) (*Info, error) {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New(i18n.T("cette version de Vigix ne sait pas vérifier les licences (clé absente)"))
	}
	body, sigPart, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return nil, errors.New(i18n.T("licence illisible"))
	}
	sig, err := b64.DecodeString(sigPart)
	if err != nil || !ed25519.Verify(pub, []byte(body), sig) {
		return nil, errors.New(i18n.T("signature de licence invalide"))
	}
	raw, err := b64.DecodeString(body)
	if err != nil {
		return nil, errors.New(i18n.T("licence illisible"))
	}
	var in Info
	if err := json.Unmarshal(raw, &in); err != nil || (in.V != 1 && in.V != 2) || in.AccountID == "" {
		return nil, errors.New(i18n.T("licence illisible"))
	}
	if in.V == 1 { // premières licences : renouvelées par l'appli
		in.Renews = true
	}
	return &in, nil
}

// Status est l'état de la licence tel que l'appli l'affiche.
type Status struct {
	State     string   `json:"state"` // none | valid | grace | expired
	Plan      string   `json:"plan"`  // offre en vigueur (free si aucune ou échue)
	Licensed  string   `json:"licensed_plan,omitempty"`
	Trial     bool     `json:"trial,omitempty"`
	Renews    bool     `json:"renews,omitempty"`
	AutoRenew bool     `json:"auto_refresh"` // l'agent renouvelle seul sa licence
	Email     string   `json:"email,omitempty"`
	AccountID string   `json:"account_id,omitempty"`
	MaxHosts  int      `json:"max_hosts"`
	Features  []string `json:"features"`
	Expires   int64    `json:"expires,omitempty"`
	GraceEnd  int64    `json:"grace_end,omitempty"`
}

// Free : niveau gratuit (doit suivre server/src/plans.ts).
var Free = Status{State: "none", Plan: "free", MaxHosts: 3, Features: []string{}}

// AllFeatures : fonctions réservées aux offres payantes.
var AllFeatures = []string{"network", "protect", "stack", "diagnostic", "reports", "backups"}

// Unlocked : version compilée sans clé de licence (développement, pré-versions
// avant la mise en place des comptes) : rien n'est bridé.
func Unlocked() bool { return PublicKey == "" }

// Dev : offre en vigueur d'une version sans clé de licence.
var Dev = Status{State: "dev", Plan: "enterprise", MaxHosts: 0, Features: AllFeatures}

// Store garde la licence du site sur disque (license.json, 0600).
type Store struct {
	path string
	mu   sync.Mutex
	tok  string
	info *Info
	ref  Refresh
}

// Refresh : de quoi renouveler la licence auprès du serveur de comptes
// (clé de site : elle ne donne accès qu'à la licence).
type Refresh struct {
	URL string `json:"url,omitempty"`
	Key string `json:"key,omitempty"`
}

type file struct {
	License string  `json:"license"`
	Refresh Refresh `json:"refresh,omitempty"`
}

// Open charge la licence enregistrée à côté de la configuration, s'il y en a une.
func Open(dir string) *Store {
	s := &Store{path: filepath.Join(dir, "license.json")}
	var f file
	if b, err := os.ReadFile(s.path); err == nil && json.Unmarshal(b, &f) == nil {
		if in, err := Parse(f.License); err == nil {
			s.tok, s.info = f.License, in
		}
		if f.Refresh.Check() == nil {
			s.ref = f.Refresh
		}
	}
	return s
}

// Check vérifie l'adresse et la clé de renouvellement.
func (r Refresh) Check() error {
	u, err := url.Parse(r.URL)
	if err != nil || u.Host == "" || len(r.Key) < 32 || len(r.Key) > 200 {
		return errors.New(i18n.T("renouvellement de licence invalide"))
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New(i18n.T("le serveur de comptes doit être en https"))
	}
	return nil
}

// save écrit license.json (0600) ; à appeler verrou pris.
func (s *Store) save() error {
	b, _ := json.Marshal(file{License: s.tok, Refresh: s.ref})
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Set enregistre une nouvelle licence après vérification. Une licence plus
// ancienne que celle en place est ignorée (copies croisées dans la pile).
func (s *Store) Set(token string) (bool, error) {
	in, err := Parse(token)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.info != nil && in.AccountID == s.info.AccountID && in.Issued <= s.info.Issued {
		return false, nil
	}
	if s.info != nil && in.AccountID != s.info.AccountID {
		s.ref = Refresh{} // autre compte : l'ancienne clé de site ne vaut plus
	}
	oldTok, oldInfo := s.tok, s.info
	s.tok, s.info = token, in
	if err := s.save(); err != nil {
		s.tok, s.info = oldTok, oldInfo
		return false, err
	}
	return true, nil
}

// SetRefresh enregistre la clé de site qui permet à l'agent de renouveler seul sa licence.
func (s *Store) SetRefresh(r Refresh) error {
	if err := r.Check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ref = r
	return s.save()
}

// RefreshInfo renvoie la clé de renouvellement (copiée sur les agents de la pile).
func (s *Store) RefreshInfo() Refresh {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ref
}

var client = &http.Client{Timeout: 30 * time.Second}

// Renew demande une licence à jour au serveur de comptes avec la clé de site.
// Sans clé enregistrée, ne fait rien.
func (s *Store) Renew(ctx context.Context) (bool, error) {
	r := s.RefreshInfo()
	if r.URL == "" {
		return false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(r.URL, "/")+"/v1/license", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+r.Key)
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	var out struct {
		License string `json:"license"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil || resp.StatusCode != http.StatusOK {
		if out.Error == "" {
			out.Error = resp.Status
		}
		return false, fmt.Errorf(i18n.T("serveur de comptes : %s"), out.Error)
	}
	return s.Set(out.License)
}

// RenewLoop renouvelle la licence une minute après le démarrage puis chaque jour.
func (s *Store) RenewLoop(ctx context.Context, logf func(string, ...any)) {
	wait := time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 24 * time.Hour
		if changed, err := s.Renew(ctx); err != nil {
			logf(i18n.T("licence : renouvellement impossible : %v"), err)
			wait = time.Hour
		} else if changed {
			logf(i18n.T("licence : renouvelée (%s)"), s.Status(time.Now()).Plan)
		}
	}
}

// Clear oublie la licence (déconnexion du compte depuis l'appli).
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tok, s.info, s.ref = "", nil, Refresh{}
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Token renvoie la licence brute (copiée sur les agents de la pile).
func (s *Store) Token() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tok
}

// Status calcule l'offre en vigueur à l'instant donné.
func (s *Store) Status(now time.Time) Status {
	s.mu.Lock()
	in := s.info
	auto := s.ref.URL != ""
	s.mu.Unlock()
	if Unlocked() {
		st := Dev
		st.Features = append([]string(nil), AllFeatures...)
		return st
	}
	if in == nil {
		st := Free
		st.AutoRenew = auto
		return st
	}
	st := Status{Licensed: in.Plan, Email: in.Email, AccountID: in.AccountID, Expires: in.Expires,
		Trial: in.Trial, Renews: in.Renews, AutoRenew: auto}
	if in.Renews { // abonnement résilié ou essai : pas de grâce
		st.GraceEnd = in.Expires + int64(Grace/time.Second)
	}
	switch t := now.Unix(); {
	case t <= in.Expires:
		st.State = "valid"
	case t <= st.GraceEnd:
		st.State = "grace"
	default:
		st.State = "expired"
	}
	if st.State == "expired" {
		st.Plan, st.MaxHosts, st.Features = Free.Plan, Free.MaxHosts, Free.Features
	} else {
		st.Plan, st.MaxHosts, st.Features = in.Plan, in.MaxHosts, in.Features
	}
	if st.Features == nil {
		st.Features = []string{}
	}
	return st
}

// Has indique si une fonction (network, protect, stack…) est incluse dans l'offre en vigueur.
func (st Status) Has(feature string) bool {
	for _, f := range st.Features {
		if f == feature {
			return true
		}
	}
	return false
}
