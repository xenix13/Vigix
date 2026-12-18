// Package center implémente Vigix Center : une console installée chez le prestataire ou le
// client, qui suit tous les sites d'un compte Vigix depuis un navigateur.
//
// Règles de sécurité (voir la conception) :
//   - Center appelle les hubs, jamais l'inverse ;
//   - chaque site a un jeton propre à Center, aux droits limités par le hub lui-même ;
//   - les réponses des hubs sont traitées comme hostiles : taille, délai, contenu bornés ;
//   - rien de ce qui vient d'un hub n'est exécuté, ni passé d'un site à un autre.
package center

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// AccountsURL : serveur de comptes Vigix (fixé à la compilation, ou --server).
var AccountsURL = ""

// Account : session sur le serveur de comptes, et clé du coffre qui chiffre les sites.
type Account struct {
	Server   string `json:"server"`
	Email    string `json:"email"`
	Token    string `json:"token"`
	VaultKey []byte `json:"vault_key"`
}

var accountsClient = &http.Client{Timeout: 30 * time.Second}

func call(ctx context.Context, server, method, path, token string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(server, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := accountsClient.Do(req)
	if err != nil {
		return errors.New(i18n.T("serveur de comptes injoignable"))
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return &AccountError{Status: resp.StatusCode, Msg: e.Error}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// AccountError : refus du serveur de comptes (401 : session expirée).
type AccountError struct {
	Status int
	Msg    string
}

func (e *AccountError) Error() string { return e.Msg }

// keys : mêmes dérivations que l'appli (PBKDF2-SHA256 salé par l'e-mail, puis HKDF).
func keys(email, password string, iter int) (authHash string, encKey []byte, err error) {
	if iter < 100_000 || iter > 10_000_000 {
		return "", nil, errors.New(i18n.T("réponse du serveur de comptes invalide"))
	}
	master, err := pbkdf2.Key(sha256.New, password, []byte(email), iter, 32)
	if err != nil {
		return "", nil, err
	}
	auth, err := hkdf.Key(sha256.New, master, nil, "vigix-auth", 32)
	if err != nil {
		return "", nil, err
	}
	enc, err := hkdf.Key(sha256.New, master, nil, "vigix-enc", 32)
	if err != nil {
		return "", nil, err
	}
	return base64.RawURLEncoding.EncodeToString(auth), enc, nil
}

// open déchiffre base64(nonce ‖ chiffré ‖ étiquette), le format de l'appli (AES-256-GCM).
func open(key []byte, sealed string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < 12+16 {
		return nil, errors.New(i18n.T("donnée chiffrée illisible"))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, raw[:12], raw[12:], nil)
}

// Login ouvre une session sur le compte et récupère la clé du coffre.
func Login(ctx context.Context, server, email, password string) (*Account, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var pre struct {
		Iter int `json:"kdf_iter"`
	}
	if err := call(ctx, server, http.MethodPost, "/v1/auth/prelogin", "", map[string]string{"email": email}, &pre); err != nil {
		return nil, err
	}
	auth, enc, err := keys(email, password, pre.Iter)
	if err != nil {
		return nil, err
	}
	var in struct {
		Token   string `json:"token"`
		Email   string `json:"email"`
		Wrapped string `json:"wrapped_key"`
	}
	if err := call(ctx, server, http.MethodPost, "/v1/auth/login", "", map[string]string{"email": email, "auth_hash": auth}, &in); err != nil {
		return nil, err
	}
	vk, err := open(enc, in.Wrapped)
	if err != nil || len(vk) != 32 {
		return nil, errors.New(i18n.T("coffre illisible avec ce mot de passe"))
	}
	return &Account{Server: server, Email: in.Email, Token: in.Token, VaultKey: vk}, nil
}

// VaultSite : un site du coffre, tel que l'appli l'y range (jeton complet compris).
type VaultSite struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Token       string   `json:"token"`
	Fingerprint string   `json:"fingerprint"`
	Demo        bool     `json:"demo"`
	AltURLs     []string `json:"alt_urls"`
	StackURLs   []string `json:"stack_urls"`
	StackFPs    []string `json:"stack_fps"`
}

// Sites lit les sites synchronisés du compte (déchiffrés en mémoire seulement).
func (a *Account) Sites(ctx context.Context) ([]VaultSite, error) {
	var v struct {
		Data string `json:"data"`
	}
	if err := call(ctx, a.Server, http.MethodGet, "/v1/vault", a.Token, nil, &v); err != nil {
		return nil, err
	}
	if v.Data == "" {
		return nil, nil
	}
	clear, err := open(a.VaultKey, v.Data)
	if err != nil {
		return nil, errors.New(i18n.T("coffre illisible : reconnecte Center au compte (vigix center login)"))
	}
	var data struct {
		Sites []struct {
			Site VaultSite `json:"site"`
		} `json:"sites"`
	}
	if err := json.Unmarshal(clear, &data); err != nil {
		return nil, err
	}
	out := make([]VaultSite, 0, len(data.Sites))
	for _, s := range data.Sites {
		if s.Site.ID != "" && !s.Site.Demo {
			out = append(out, s.Site)
		}
	}
	return out, nil
}
