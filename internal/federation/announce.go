// Package federation relie les agents Vigix d'un même réseau : annonces,
// adhésion au hub, validation par l'administrateur et collecte par le hub.
package federation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AnnouncePort est le port UDP des annonces (diffusion sur le réseau local).
const AnnouncePort = 9101

// Announce est le message diffusé par chaque agent.
type Announce struct {
	Proto       string `json:"vigix"` // toujours "1"
	ID          string `json:"id"`
	Host        string `json:"host"`
	Site        string `json:"site,omitempty"`
	Port        int    `json:"port"` // port de l'API
	Fingerprint string `json:"fp"`   // empreinte du certificat de l'API
	Hub         bool   `json:"hub"`
}

// LoadOrCreateID renvoie l'identifiant stable de l'agent (agent-id dans dir).
func LoadOrCreateID(dir string) string {
	p := filepath.Join(dir, "agent-id")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 8 {
		return strings.TrimSpace(string(b))
	}
	b := make([]byte, 8)
	rand.Read(b)
	id := hex.EncodeToString(b)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(p, []byte(id+"\n"), 0o644)
	return id
}

// Broadcast diffuse l'annonce toutes les « every » jusqu'à l'arrêt de ctx.
func Broadcast(ctx context.Context, a Announce, every time.Duration) {
	a.Proto = "1"
	msg, _ := json.Marshal(a)
	send := func() {
		conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4bcast, Port: AnnouncePort})
		if err != nil {
			return
		}
		conn.Write(msg)
		conn.Close()
	}
	send()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			send()
		}
	}
}

// Listen reçoit les annonces des autres agents et appelle fn pour chacune.
func Listen(ctx context.Context, selfID string, fn func(a Announce, from net.IP)) error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: AnnouncePort})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); conn.Close() }()
	buf := make([]byte, 2048)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			continue
		}
		if a, ok := Parse(buf[:n]); ok && a.ID != selfID {
			fn(a, addr.IP)
		}
	}
}

// Parse valide une annonce reçue.
func Parse(b []byte) (Announce, bool) {
	var a Announce
	if json.Unmarshal(b, &a) != nil || a.Proto != "1" || len(a.ID) < 8 || a.Port <= 0 || a.Port > 65535 || len(a.Fingerprint) != 95 {
		return Announce{}, false
	}
	return a, true
}
