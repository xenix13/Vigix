package protect

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"time"
)

// buildDiscover : paquet DHCPDISCOVER minimal (RFC 2131), réponse demandée en diffusion.
func buildDiscover(xid uint32, mac net.HardwareAddr) []byte {
	b := make([]byte, 240, 300)
	b[0], b[1], b[2] = 1, 1, 6 // requête, Ethernet, longueur MAC
	binary.BigEndian.PutUint32(b[4:], xid)
	binary.BigEndian.PutUint16(b[10:], 0x8000) // drapeau broadcast
	copy(b[28:], mac)
	copy(b[236:], []byte{99, 130, 83, 99}) // cookie magique
	b = append(b, 53, 1, 1)                // DHCPDISCOVER
	b = append(b, 55, 3, 1, 3, 6)          // demande : masque, routeur, DNS
	b = append(b, 255)
	return b
}

// parseOffer : identifiant du serveur (option 54) d'un DHCPOFFER répondant à xid.
func parseOffer(b []byte, xid uint32) (string, bool) {
	if len(b) < 240 || b[0] != 2 || binary.BigEndian.Uint32(b[4:]) != xid {
		return "", false
	}
	if b[236] != 99 || b[237] != 130 || b[238] != 83 || b[239] != 99 {
		return "", false
	}
	server, offer := "", false
	for i := 240; i < len(b); {
		code := b[i]
		if code == 255 {
			break
		}
		if code == 0 {
			i++
			continue
		}
		if i+1 >= len(b) {
			break
		}
		n := int(b[i+1])
		if i+2+n > len(b) {
			break
		}
		v := b[i+2 : i+2+n]
		switch {
		case code == 53 && n == 1:
			offer = v[0] == 2
		case code == 54 && n == 4:
			server = net.IP(v).String()
		}
		i += 2 + n
	}
	return server, offer && server != ""
}

// probeDHCP envoie un DHCPDISCOVER (adresse MAC aléatoire, aucune adresse
// n'est réellement demandée) et liste les serveurs qui répondent en 3 s.
func probeDHCP(ctx context.Context) ([]string, error) {
	conn, err := listenDHCP()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var x [10]byte
	_, _ = rand.Read(x[:])
	xid := binary.BigEndian.Uint32(x[:4])
	mac := net.HardwareAddr{0x02, x[4], x[5], x[6], x[7], x[8]} // adresse locale, jamais celle d'un vrai appareil
	if _, err := conn.WriteTo(buildDiscover(xid, mac), &net.UDPAddr{IP: net.IPv4bcast, Port: 67}); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	seen := map[string]bool{}
	buf := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			return nil, err
		}
		if s, ok := parseOffer(buf[:n], xid); ok {
			seen[s] = true
		}
	}
	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Strings(out)
	return out, nil
}
