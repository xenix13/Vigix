// Package license vérifie hors ligne la licence Vigix d'un site.
//
// La licence est délivrée par le serveur de comptes (server/) à l'appli, qui la
// transmet au hub. Format : base64url(JSON) "." base64url(signature Ed25519 de
// la première partie). Elle vaut 30 jours et se renouvelle à chaque ouverture
// de l'appli ; passé l'échéance, 14 jours de grâce, puis retour au niveau gratuit.
package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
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
	MaxHosts  int      `json:"max_hosts"` // 0 : illimité
	Features  []string `json:"features"`
	Issued    int64    `json:"issued"`
	Expires   int64    `json:"expires"`
}

var b64 = base64.RawURLEncoding

// Parse vérifie la signature d'une licence et renvoie son contenu.
func Parse(token string) (*Info, error) {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("cette version de Vigix ne sait pas vérifier les licences (clé absente)")
	}
	body, sigPart, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return nil, errors.New("licence illisible")
	}
	sig, err := b64.DecodeString(sigPart)
	if err != nil || !ed25519.Verify(pub, []byte(body), sig) {
		return nil, errors.New("signature de licence invalide")
	}
	raw, err := b64.DecodeString(body)
	if err != nil {
		return nil, errors.New("licence illisible")
	}
	var in Info
	if err := json.Unmarshal(raw, &in); err != nil || in.V != 1 || in.AccountID == "" {
		return nil, errors.New("licence illisible")
	}
	return &in, nil
}

// Status est l'état de la licence tel que l'appli l'affiche.
type Status struct {
	State     string   `json:"state"` // none | valid | grace | expired
	Plan      string   `json:"plan"`  // offre en vigueur (free si aucune ou échue)
	Licensed  string   `json:"licensed_plan,omitempty"`
	Email     string   `json:"email,omitempty"`
	AccountID string   `json:"account_id,omitempty"`
	MaxHosts  int      `json:"max_hosts"`
	Features  []string `json:"features"`
	Expires   int64    `json:"expires,omitempty"`
	GraceEnd  int64    `json:"grace_end,omitempty"`
}

// Free : niveau gratuit (doit suivre server/src/plans.ts).
var Free = Status{State: "none", Plan: "free", MaxHosts: 3, Features: []string{}}

// Store garde la licence du site sur disque (license.json, 0600).
type Store struct {
	path string
	mu   sync.Mutex
	tok  string
	info *Info
}

// Open charge la licence enregistrée à côté de la configuration, s'il y en a une.
func Open(dir string) *Store {
	s := &Store{path: filepath.Join(dir, "license.json")}
	var f struct {
		License string `json:"license"`
	}
	if b, err := os.ReadFile(s.path); err == nil && json.Unmarshal(b, &f) == nil {
		if in, err := Parse(f.License); err == nil {
			s.tok, s.info = f.License, in
		}
	}
	return s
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
	b, _ := json.Marshal(map[string]string{"license": token})
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return false, err
	}
	s.tok, s.info = token, in
	return true, nil
}

// Clear oublie la licence (déconnexion du compte depuis l'appli).
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tok, s.info = "", nil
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
	s.mu.Unlock()
	if in == nil {
		return Free
	}
	st := Status{Licensed: in.Plan, Email: in.Email, AccountID: in.AccountID, Expires: in.Expires,
		GraceEnd: in.Expires + int64(Grace/time.Second)}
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
