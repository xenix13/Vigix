package geo

import (
	"errors"
	"net/netip"
	"testing"
)

func TestPublicWatch(t *testing.T) {
	defer func(f func(string) (netip.Addr, error)) { publicIPOf = f }(publicIPOf)
	answer := map[string]string{"stun.cloudflare.com:3478": "203.0.113.7"} // le premier serveur ne répond pas
	publicIPOf = func(s string) (netip.Addr, error) {
		if a, ok := answer[s]; ok {
			return netip.MustParseAddr(a), nil
		}
		return netip.Addr{}, errors.New("timeout")
	}
	var w *PublicWatch
	if w.Get() != "" {
		t.Fatal("nil : vide")
	}
	w = &PublicWatch{}
	var changes []string
	on := func(old, now netip.Addr) { changes = append(changes, old.String()+">"+now.String()) }
	w.refresh(on)
	if w.Get() != "203.0.113.7" || len(changes) != 0 {
		t.Fatalf("première découverte : %q %v", w.Get(), changes)
	}
	answer["stun.cloudflare.com:3478"] = "198.51.100.9" // changement d'opérateur
	w.refresh(on)
	if w.Get() != "198.51.100.9" || len(changes) != 1 || changes[0] != "203.0.113.7>198.51.100.9" {
		t.Fatalf("changement : %q %v", w.Get(), changes)
	}
	delete(answer, "stun.cloudflare.com:3478") // plus d'accès : on garde la dernière connue
	w.refresh(on)
	if w.Get() != "198.51.100.9" {
		t.Fatal("dernière adresse connue perdue")
	}
}
