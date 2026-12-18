package alert

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// AppPush envoie les alertes à l'appli Vigix, chiffrées de bout en bout
// (AES-256-GCM), via un canal secret d'un serveur ntfy (ntfy.sh par défaut).
// Le serveur ne voit qu'un message illisible : il sert seulement de boîte aux lettres.
// La clé et le canal sont transmis à l'appli par le QR code de « vigix pair ».
type AppPush struct {
	Server string // https://ntfy.sh
	Topic  string
	Key    []byte // 32 octets
	Client *http.Client
}

// AppMessage est le contenu chiffré d'une alerte.
type AppMessage struct {
	V        int    `json:"v"`
	Site     string `json:"site,omitempty"`
	Target   string `json:"target"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Status   string `json:"status"`
	Recovery bool   `json:"recovery"`
	Time     int64  `json:"t"`
}

// Seal chiffre un message : base64url(nonce de 12 octets ‖ texte chiffré ‖ étiquette).
func Seal(key []byte, plain []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(gcm.Seal(nonce, nonce, plain, nil)), nil
}

// Open déchiffre un message produit par Seal.
func Open(key []byte, sealed string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(sealed))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New(i18n.T("message trop court"))
	}
	return gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
}

func (p *AppPush) Notify(ctx context.Context, n Notification) error {
	msg := AppMessage{V: 1, Site: n.Site, Target: n.Target, Title: n.Title, Message: n.Message,
		Status: string(n.Status), Recovery: n.Recovery, Time: time.Now().Unix()}
	plain, _ := json.Marshal(msg)
	sealed, err := Seal(p.Key, plain)
	if err != nil {
		return err
	}
	c := p.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	url := strings.TrimRight(p.Server, "/") + "/" + p.Topic
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader([]byte(sealed)))
	if err != nil {
		return err
	}
	// Aucun titre ni étiquette en clair : rien ne fuit vers le serveur.
	req.Header.Set("Content-Type", "text/plain")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf(i18n.T("serveur de notification : HTTP %d"), resp.StatusCode)
	}
	return nil
}

// RandomKey génère une clé AES-256 encodée en base64url.
func RandomKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// RandomTopic génère un nom de canal imprévisible.
func RandomTopic() string {
	b := make([]byte, 18)
	rand.Read(b)
	return "vgx-" + strings.ToLower(strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")) // 24 car. aléatoires
}

// DecodeKey lit une clé base64url de 32 octets.
func DecodeKey(s string) ([]byte, error) {
	k, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(k) != 32 {
		return nil, errors.New(i18n.T("clé app_push invalide (32 octets en base64url attendus)"))
	}
	return k, nil
}
