package protect

import (
	"context"
	"encoding/binary"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

type fake struct {
	now  time.Time
	arp  map[string]string
	dhcp []string
	dns  map[string][]string
}

func (f *fake) env() Env {
	return Env{
		ARP: func() map[string]string {
			m := map[string]string{}
			for k, v := range f.arp {
				m[k] = v
			}
			return m
		},
		Gateway: func() string { return "192.168.1.1" },
		DHCP:    func(context.Context) ([]string, error) { return f.dhcp, nil },
		Resolve: func(_ context.Context, h string) ([]string, error) {
			if strings.HasSuffix(h, ".invalid") {
				return f.dns["*invalid"], nil
			}
			if v, ok := f.dns[h]; ok {
				return v, nil
			}
			return []string{"142.250.1.1"}, nil
		},
		Vendor: func(mac string) string {
			if strings.HasPrefix(mac, "aa:") {
				return "Synology"
			}
			return ""
		},
		Now: func() time.Time { return f.now },
	}
}

func find(rs []check.Result, prefix string) *check.Result {
	for i := range rs {
		if strings.HasPrefix(rs[i].Target, prefix) {
			return &rs[i]
		}
	}
	return nil
}

func setup(t *testing.T) (*fake, *Protect, string) {
	f := &fake{now: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
		arp:  map[string]string{"192.168.1.1": "00:11:22:33:44:01", "192.168.1.10": "aa:00:00:00:00:10"},
		dhcp: []string{"192.168.1.1"}, dns: map[string][]string{}}
	path := filepath.Join(t.TempDir(), "protect.json")
	return f, New(path, f.env()), path
}

func run(t *testing.T, p *Protect, f *fake, step time.Duration) []check.Result {
	f.now = f.now.Add(step)
	rs, err := p.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestLearningThenNewDevice(t *testing.T) {
	f, p, path := setup(t)
	run(t, p, f, 0)
	f.arp["192.168.1.20"] = "bb:00:00:00:00:20" // arrive pendant l'apprentissage : pas d'alerte
	rs := run(t, p, f, time.Hour)
	if find(rs, "Nouvel appareil") != nil {
		t.Fatal("alerte pendant l'apprentissage")
	}
	if s := find(rs, "Surveillance"); s == nil || s.Labels["learning"] != "true" {
		t.Fatalf("résumé : %+v", s)
	}
	f.arp["192.168.1.30"] = "06:00:00:00:00:30" // adresse privée, après 24 h
	rs = run(t, p, f, 24*time.Hour)
	n := find(rs, "Nouvel appareil 06:00:00:00:00:30")
	if n == nil || n.Status != check.OK || n.Labels[check.LabelNoAlert] != "true" || n.Labels["ip"] != "192.168.1.30" || !strings.Contains(n.Message, "privée") {
		t.Fatalf("nouvel appareil : simple information attendue, %+v", n)
	}
	// En option, une vraie alerte.
	p.NewDeviceAlert = true
	f.arp["192.168.1.31"] = "06:00:00:00:00:31"
	if n := find(run(t, p, f, time.Minute), "Nouvel appareil 06:00:00:00:00:31"); n == nil || n.Status != check.Warning || n.Labels[check.LabelNoAlert] != "" {
		t.Fatalf("alerte demandée : %+v", n)
	}
	p.NewDeviceAlert = false
	// Survit à un redémarrage, puis disparaît une fois reconnu.
	p2 := New(path, f.env())
	if len(p2.Devices()) != 5 || !p2.Approve("06:00:00:00:00:30") {
		t.Fatalf("état : %+v", p2.Devices())
	}
	if !p.Approve("06:00:00:00:00:30") {
		t.Fatal("approve")
	}
	if rs = run(t, p, f, time.Minute); find(rs, "Nouvel appareil 06:00:00:00:00:30") != nil {
		t.Fatal("toujours signalé après reconnaissance")
	}
}

func TestARPSpoof(t *testing.T) {
	f, p, _ := setup(t)
	run(t, p, f, 0)
	f.arp["192.168.1.66"] = "cc:00:00:00:00:66"
	f.arp["192.168.1.1"] = "cc:00:00:00:00:66" // l'attaquant répond pour la passerelle
	rs := run(t, p, f, time.Minute)
	s := find(rs, "Usurpation")
	if s == nil || s.Status != check.Critical || s.Labels["attacker"] != "192.168.1.66" {
		t.Fatalf("usurpation : %+v", s)
	}
	if p.st.GatewayMAC != "00:11:22:33:44:01" {
		t.Fatal("la référence ne doit pas suivre l'attaquant")
	}
}

func TestGatewayReplaced(t *testing.T) {
	f, p, _ := setup(t)
	run(t, p, f, 0)
	f.arp["192.168.1.1"] = "00:11:22:33:44:99" // nouvelle box, pendant l'apprentissage : accepté
	if rs := run(t, p, f, time.Minute); find(rs, "Passerelle") != nil {
		t.Fatal("alerte pendant l'apprentissage")
	}
	f.arp["192.168.1.1"] = "00:11:22:33:44:aa"
	rs := run(t, p, f, 25*time.Hour)
	if g := find(rs, "Passerelle remplacée"); g == nil || g.Status != check.Warning {
		t.Fatalf("passerelle : %+v", g)
	}
}

func TestIPConflict(t *testing.T) {
	f, p, _ := setup(t)
	run(t, p, f, 0)
	for i, mac := range []string{"dd:00:00:00:00:01", "dd:00:00:00:00:02", "dd:00:00:00:00:01"} {
		f.arp["192.168.1.50"] = mac
		rs := run(t, p, f, time.Minute)
		c := find(rs, "Conflit d'adresse 192.168.1.50")
		if (c != nil) != (i == 2) {
			t.Fatalf("tour %d : %+v", i, c)
		}
	}
}

func TestDHCPAndDNS(t *testing.T) {
	f, p, _ := setup(t)
	rs := run(t, p, f, 0)
	if d := find(rs, "Serveur DHCP"); d == nil || d.Status != check.OK {
		t.Fatalf("dhcp : %+v", d)
	}
	if d := find(rs, "Résolution DNS"); d == nil || d.Status != check.OK {
		t.Fatalf("dns : %+v", d)
	}
	p.Learn = time.Minute
	f.dhcp = []string{"192.168.1.1", "192.168.1.77"}
	f.dns["www.google.com"] = []string{"192.168.1.77"}
	rs = run(t, p, f, 11*time.Minute)
	if d := find(rs, "Serveur DHCP"); d == nil || d.Status != check.Critical || d.Labels["rogue"] != "192.168.1.77" {
		t.Fatalf("dhcp pirate : %+v", d)
	}
	if d := find(rs, "Résolution DNS"); d == nil || d.Status != check.Critical {
		t.Fatalf("dns détourné : %+v", d)
	}
	delete(f.dns, "www.google.com")
	f.dns["*invalid"] = []string{"81.200.1.1"}
	rs = run(t, p, f, 11*time.Minute)
	if d := find(rs, "Résolution DNS"); d == nil || d.Status != check.Warning {
		t.Fatalf("dns menteur : %+v", d)
	}
}

func TestDHCPPacket(t *testing.T) {
	mac := net.HardwareAddr{2, 1, 2, 3, 4, 5}
	d := buildDiscover(42, mac)
	if d[0] != 1 || binary.BigEndian.Uint32(d[4:]) != 42 || d[242] != 1 {
		t.Fatal("discover")
	}
	offer := append([]byte{}, d[:240]...)
	offer[0] = 2
	offer = append(offer, 53, 1, 2, 54, 4, 192, 168, 1, 1, 255)
	if s, ok := parseOffer(offer, 42); !ok || s != "192.168.1.1" {
		t.Fatalf("offer : %q %v", s, ok)
	}
	if _, ok := parseOffer(offer, 43); ok {
		t.Fatal("xid ignoré")
	}
	if _, ok := parseOffer(offer[:247], 42); ok {
		t.Fatal("paquet tronqué accepté")
	}
}

func TestLocked(t *testing.T) {
	f, p, _ := setup(t)
	p.env.Allowed = func() bool { return false }
	rs := run(t, p, f, 0)
	if len(rs) != 1 || rs[0].Labels["locked"] != "true" || len(p.Devices()) != 0 {
		t.Fatalf("%+v", rs)
	}
}

func TestStackFollow(t *testing.T) {
	f, master, _ := setup(t)
	run(t, master, f, 0)
	run(t, master, f, 25*time.Hour) // apprentissage terminé, passerelle apprise

	standby := New(filepath.Join(t.TempDir(), "p.json"), f.env())
	isMaster := false
	standby.SetActive(func() bool { return isMaster })
	if rs := run(t, standby, f, time.Minute); len(rs) != 0 || len(standby.Devices()) != 0 {
		t.Fatalf("un agent en attente ne doit rien mesurer : %+v", rs)
	}
	if err := standby.Import(master.Export()); err != nil || len(standby.Devices()) != 2 {
		t.Fatalf("import : %v %+v", err, standby.Devices())
	}
	// Relève : pas de nouvel apprentissage, les appareils connus ne sont pas « nouveaux »,
	// et un intrus est signalé tout de suite.
	isMaster = true
	f.arp["192.168.1.99"] = "ee:00:00:00:00:99"
	rs := run(t, standby, f, time.Minute)
	if s := find(rs, "Surveillance"); s == nil || s.Labels["learning"] != "false" {
		t.Fatalf("résumé : %+v", s)
	}
	if find(rs, "Nouvel appareil aa:") != nil || find(rs, "Nouvel appareil ee:00:00:00:00:99") == nil {
		t.Fatalf("relève : %+v", rs)
	}
	if standby.Import(master.Export()) != nil || len(standby.Devices()) != 3 {
		t.Fatal("un maître n'importe pas l'état d'un autre")
	}
}

func TestLearningStartsWhenActive(t *testing.T) {
	f, p, _ := setup(t)
	on := false
	p.SetActive(func() bool { return on })
	run(t, p, f, 0)
	on = true
	f.arp["192.168.1.40"] = "ab:00:00:00:00:40"
	rs := run(t, p, f, 48*time.Hour) // longtemps en attente : l'apprentissage commence maintenant
	if find(rs, "Nouvel appareil") != nil {
		t.Fatal("alertes sans apprentissage")
	}
}

// Une mise à jour redémarre l'agent : l'apprentissage déjà fait ne recommence pas.
func TestLearningSurvivesRestart(t *testing.T) {
	f, p, path := setup(t)
	run(t, p, f, 0)
	started := p.st.Started
	run(t, p, f, 10*time.Hour) // en cours d'apprentissage
	again := New(path, f.env())
	if again.st.Started != started {
		t.Fatal("début d'apprentissage perdu au redémarrage")
	}
	if end := again.Learning(); !end.Equal(time.Unix(started, 0).Add(24 * time.Hour)) {
		t.Fatalf("fin d'apprentissage déplacée : %v", end)
	}
	f.now = f.now.Add(15 * time.Hour) // 25 h après le début
	after := New(path, f.env())
	rs, _ := after.Run(context.Background())
	if s := find(rs, "Surveillance"); s == nil || s.Labels["learning"] != "false" || !after.Learning().IsZero() {
		t.Fatalf("apprentissage relancé après redémarrage : %+v", s)
	}
}
