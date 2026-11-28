package discover

import (
	"net"
	"testing"
)

func TestHostsIn(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.1.0/24")
	h := hostsIn(n)
	if len(h) != 254 || h[0] != "192.168.1.1" || h[253] != "192.168.1.254" {
		t.Fatalf("attendu 254 adresses de .1 à .254, obtenu %d (%s … %s)", len(h), h[0], h[len(h)-1])
	}
}

func TestGuessRole(t *testing.T) {
	cases := []struct {
		h    Host
		want string
	}{
		{Host{Gateway: true, Ports: []int{80}}, "Passerelle / box"},
		{Host{Ports: []int{22, 8006}}, "Proxmox"},
		{Host{Ports: []int{8123}}, "Home Assistant"},
		{Host{Ports: []int{22, 32400}}, "Plex"},
		{Host{Ports: []int{22}}, "Serveur SSH"},
		{Host{}, "Appareil"},
	}
	for _, c := range cases {
		if got := GuessRole(c.h); got != c.want {
			t.Errorf("ports %v : attendu %q, obtenu %q", c.h.Ports, c.want, got)
		}
	}
}
