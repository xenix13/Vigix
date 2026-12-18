package geo

import (
	"context"
	"log"
	"net/netip"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// STUNServers : serveurs essayés l'un après l'autre pour connaître l'adresse publique.
var STUNServers = []string{STUN, "stun.cloudflare.com:3478", "stun1.l.google.com:19302"}

// publicIPOf est remplacée dans les tests.
var publicIPOf = PublicIP

// PublicWatch suit l'adresse publique du site (celle vue d'Internet), pour que l'appli
// l'affiche à la place de l'adresse locale du hub, et la retrouve après un changement
// d'opérateur ou de box.
type PublicWatch struct {
	mu  sync.Mutex
	cur netip.Addr
}

// WatchPublic demande l'adresse publique tout de suite, puis à chaque intervalle.
// onChange (facultatif) est appelée quand elle change, pas à la première découverte.
func WatchPublic(ctx context.Context, every time.Duration, onChange func(old, now netip.Addr)) *PublicWatch {
	w := &PublicWatch{}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			w.refresh(onChange)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return w
}

func (w *PublicWatch) refresh(onChange func(old, now netip.Addr)) {
	for _, s := range STUNServers {
		ip, err := publicIPOf(s)
		if err != nil || !ip.IsValid() {
			continue
		}
		ip = ip.Unmap()
		w.mu.Lock()
		old := w.cur
		w.cur = ip
		w.mu.Unlock()
		if old.IsValid() && old != ip {
			log.Printf(i18n.T("Adresse publique du site changée : %s → %s"), old, ip)
			if onChange != nil {
				onChange(old, ip)
			}
		}
		return
	}
}

// Get renvoie la dernière adresse publique connue ("" si inconnue : pas d'accès UDP sortant).
func (w *PublicWatch) Get() string {
	if w == nil {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.cur.IsValid() {
		return ""
	}
	return w.cur.String()
}
