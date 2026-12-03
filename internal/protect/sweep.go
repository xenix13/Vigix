package protect

import (
	"context"
	"net"
	"time"

	"github.com/xenix13/vigix/internal/discover"
)

// sweep envoie un petit paquet UDP à chaque adresse des réseaux locaux (/24) :
// la machine doit d'abord les résoudre en ARP, ce qui remplit sa table des
// voisins, sans privilège particulier ni bruit sur les appareils.
func sweep(ctx context.Context) {
	nets, err := discover.LocalSubnets()
	if err != nil {
		return
	}
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return
	}
	defer conn.Close()
	for _, n := range nets {
		ip := n.IP.To4()
		if ip == nil {
			continue
		}
		ones, _ := n.Mask.Size()
		if ones < 22 {
			continue
		}
		size := 1 << (32 - ones)
		base := uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
		for i := 1; i < size-1; i++ {
			if ctx.Err() != nil {
				return
			}
			a := base + uint32(i)
			dst := &net.UDPAddr{IP: net.IPv4(byte(a>>24), byte(a>>16), byte(a>>8), byte(a)), Port: 9}
			_, _ = conn.WriteTo([]byte{0}, dst)
			if i%64 == 0 {
				time.Sleep(20 * time.Millisecond) // sans saturer le réseau
			}
		}
	}
	time.Sleep(2 * time.Second) // laisser les réponses ARP arriver
}
