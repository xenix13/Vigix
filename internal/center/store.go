package center

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/xenix13/vigix/internal/i18n"
)

// State : ce que Center garde sur disque, chiffré (AES-256-GCM) avec une clé propre à
// l'installation (center.key, lisible par le compte du service seul). Les jetons complets des
// sites, ceux de l'appli, n'y sont jamais écrits : seulement les jetons propres à Center.
type State struct {
	Account  *Account          `json:"account,omitempty"`
	Language string            `json:"language,omitempty"` // langue de l'interface et du journal de Center
	Sites    map[string]*Entry `json:"sites"`              // id du site → jeton de Center et adresses
}

// Entry : un site suivi par Center.
type Entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Addrs       []Addr `json:"addrs"`                  // adresse principale, puis de secours et de la pile
	CenterToken string `json:"center_token,omitempty"` // jeton limité, émis par le hub
}

// Addr : une adresse du site et l'empreinte du certificat attendu à cette adresse.
type Addr struct {
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint"`
}

// Store : fichier d'état chiffré.
type Store struct {
	dir string
	mu  sync.Mutex
}

// OpenStore prépare le dossier de Center (créé en 0700).
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) key() ([]byte, error) {
	p := filepath.Join(s.dir, "center.key")
	if k, err := os.ReadFile(p); err == nil {
		if len(k) != 32 {
			return nil, errors.New(i18n.T("clé de Center abîmée (center.key)"))
		}
		return k, nil
	}
	k := make([]byte, 32)
	rand.Read(k)
	if err := os.WriteFile(p, k, 0o600); err != nil {
		return nil, err
	}
	sameOwner(s.dir, p)
	return k, nil
}

// Load lit l'état (vide au premier lancement).
func (s *Store) Load() (*State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &State{Sites: map[string]*Entry{}}
	raw, err := os.ReadFile(filepath.Join(s.dir, "center.state"))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	k, err := s.key()
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(k)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New(i18n.T("état de Center illisible"))
	}
	clear, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return nil, errors.New(i18n.T("état de Center illisible"))
	}
	if err := json.Unmarshal(clear, st); err != nil {
		return nil, err
	}
	if st.Sites == nil {
		st.Sites = map[string]*Entry{}
	}
	return st, nil
}

// Save écrit l'état chiffré, en remplaçant l'ancien d'un coup.
func (s *Store) Save(st *State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.key()
	if err != nil {
		return err
	}
	gcm, err := newGCM(k)
	if err != nil {
		return err
	}
	clear, _ := json.Marshal(st)
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	out := gcm.Seal(nonce, nonce, clear, nil)
	p := filepath.Join(s.dir, "center.state")
	if err := os.WriteFile(p+".tmp", out, 0o600); err != nil {
		return err
	}
	sameOwner(s.dir, p+".tmp")
	return os.Rename(p+".tmp", p)
}

func newGCM(k []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}
