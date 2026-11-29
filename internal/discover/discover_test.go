package discover

import (
	"net"
	"strings"
	"testing"
)

func TestHostsIn(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.1.0/24")
	h := hostsIn(n)
	if len(h) != 254 || h[0] != "192.168.1.1" || h[253] != "192.168.1.254" {
		t.Fatalf("attendu 254 adresses de .1 à .254, obtenu %d (%s … %s)", len(h), h[0], h[len(h)-1])
	}
}

func web(title, body string) *webInfo {
	return &webInfo{Title: title, Text: strings.ToLower(title + " " + body)}
}

func TestGuessRole(t *testing.T) {
	cases := []struct {
		name string
		h    Host
		w    *webInfo
		want string
	}{
		{"passerelle", Host{Gateway: true, Ports: []int{80}}, nil, "Passerelle / box"},
		{"proxmox", Host{Ports: []int{22, 8006}}, nil, "Proxmox"},
		{"home assistant", Host{Ports: []int{8123}}, nil, "Home Assistant"},
		{"netgear WAX214v2", Host{Vendor: "NETGEAR", Ports: []int{22, 80, 443}},
			web("NETGEAR", "Essentials WiFi 6 AX1800 Access Point WAX214v2"), "Borne Wi-Fi"},
		{"modèle WAX seul", Host{Ports: []int{443}}, web("WAX214v2", ""), "Borne Wi-Fi"},
		{"switch netgear", Host{Ports: []int{80}}, web("NETGEAR GS308E", ""), "Switch"},
		{"synology", Host{Ports: []int{80, 5000}}, web("Synology DiskStation", ""), "NAS"},
		{"freebox", Host{Ports: []int{80}}, web("Freebox OS", ""), "Routeur / box"},
		{"téléphone", Host{MAC: "da:a1:19:00:00:01"}, nil, "Téléphone / tablette"},
		{"mac constructeur", Host{MAC: "a0:63:91:00:00:01"}, nil, "Appareil"},
		{"ssh seul", Host{Ports: []int{22}}, nil, "Serveur SSH"},
		{"ilo hpe", Host{Ports: []int{80, 443}}, web("iLO 5", "HPE Integrated Lights-Out"), "Carte de gestion (iLO / iDRAC / IPMI)"},
		{"idrac", Host{Ports: []int{443}}, web("iDRAC9", ""), "Carte de gestion (iLO / iDRAC / IPMI)"},
		{"silo n'est pas ilo", Host{Ports: []int{80}}, web("Silo dashboard", ""), "Interface web"},
		{"contrôleur AD", Host{Ports: []int{53, 88, 389, 445, 3389}}, nil, "Contrôleur de domaine (AD)"},
		{"serveur RDS", Host{Ports: []int{443, 3389}}, web("RD Web Access", ""), "Serveur RDS (RD Web)"},
		{"serveur windows rdp", Host{Ports: []int{445, 3389}}, nil, "Windows (bureau à distance)"},
		{"serveur windows winrm", Host{Ports: []int{135, 445, 3389, 5985}}, nil, "Windows (bureau à distance)"},
		{"poste windows", Host{Ports: []int{135, 445}}, nil, "Poste de travail"},
		{"poste windows pro rdp", Host{Ports: []int{135, 445, 3389}}, nil, "Poste de travail"},
		{"heap n'est pas eap", Host{Ports: []int{80}}, web("Heap profiler", ""), "Interface web"},
	}
	for _, c := range cases {
		if got, _ := GuessRole(c.h, c.w); got != c.want {
			t.Errorf("%s : attendu %q, obtenu %q", c.name, c.want, got)
		}
	}
}

func TestVendor(t *testing.T) {
	db := map[string]string{"A06391": "NETGEAR"}
	if v := LookupVendor(db, "a0:63:91:12:34:56"); v != "NETGEAR" {
		t.Errorf("attendu NETGEAR, obtenu %q", v)
	}
	if cleanVendor("NETGEAR, Inc.") != "NETGEAR" {
		t.Error("cleanVendor n'a pas retiré « , Inc. »")
	}
}
