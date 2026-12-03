// Package p2p donne accès au hub depuis l'appli, hors du réseau local, sans
// VPN ni port ouvert : l'appli et le hub échangent une demande de connexion
// chiffrée par le canal de notifications (ntfy), puis se connectent en direct
// avec WebRTC (traversée de NAT par STUN). Les requêtes de l'appli passent
// ensuite par ce canal de données, chiffré de bout en bout (DTLS).
package p2p

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/alert"
)

// Envelope est un message de signalisation, toujours transmis chiffré.
type Envelope struct {
	Type string `json:"type"` // offer | answer
	SID  string `json:"sid"`  // identifiant de la tentative de connexion
	SDP  string `json:"sdp"`
	T    int64  `json:"t"` // horodatage Unix : une demande trop ancienne est ignorée
}

// MaxAge : une demande de connexion plus vieille est rejetée (anti-rejeu).
// MaxAge : âge maximal d'une demande. Large, pour tolérer une horloge un peu
// décalée sur le téléphone ou le serveur ; le rejeu reste bloqué par le SID.
const MaxAge = 10 * time.Minute

// Signaler transporte les enveloppes chiffrées (ntfy, ou autre en test).
type Signaler interface {
	Publish(ctx context.Context, topic, sealed string) error
	// Subscribe appelle fn pour chaque message reçu, jusqu'à l'arrêt de ctx.
	Subscribe(ctx context.Context, topic string, fn func(sealed string)) error
}

// Seal / Open chiffrent une enveloppe avec la clé partagée par le QR code.
func Seal(key []byte, e Envelope) (string, error) {
	b, _ := json.Marshal(e)
	return alert.Seal(key, b)
}

func Open(key []byte, sealed string) (Envelope, error) {
	var e Envelope
	b, err := alert.Open(key, sealed)
	if err != nil {
		return e, err
	}
	return e, json.Unmarshal(b, &e)
}

// Ntfy est un Signaler qui passe par un serveur ntfy (ntfy.sh par défaut).
type Ntfy struct {
	Server string
	Client *http.Client
}

func (n *Ntfy) client() *http.Client {
	if n.Client != nil {
		return n.Client
	}
	return &http.Client{}
}

func (n *Ntfy) Publish(ctx context.Context, topic, sealed string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(n.Server, "/")+"/"+topic, strings.NewReader(sealed))
	if err != nil {
		return err
	}
	resp, err := n.client().Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("signalisation : HTTP %d", resp.StatusCode)
	}
	return nil
}

// Subscribe lit le flux JSON de ntfy et se reconnecte en cas de coupure.
func (n *Ntfy) Subscribe(ctx context.Context, topic string, fn func(sealed string)) error {
	since := "30s"
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			strings.TrimRight(n.Server, "/")+"/"+topic+"/json?since="+since, nil)
		if err != nil {
			return err
		}
		resp, err := n.client().Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			backoff = 2 * time.Second
			sc := bufio.NewScanner(resp.Body)
			sc.Buffer(make([]byte, 64<<10), 1<<20)
			for sc.Scan() {
				var ev struct {
					ID, Event, Message string
				}
				if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Event != "message" {
					continue
				}
				since = ev.ID // reprise sans perte après une coupure
				fn(ev.Message)
			}
		}
		if resp != nil {
			resp.Body.Close()
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
	return ctx.Err()
}
