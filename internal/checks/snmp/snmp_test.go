package snmp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
)

type fake struct {
	uptime uint64
	in     uint64
	errs   uint64
	down   bool
}

func pdu(name string, v any) gosnmp.SnmpPDU { return gosnmp.SnmpPDU{Name: name, Value: v} }

func (f *fake) Get(oids []string) (map[string]gosnmp.SnmpPDU, error) {
	if f.down {
		return nil, errors.New("request timeout (after 1 retries)")
	}
	return map[string]gosnmp.SnmpPDU{
		oidSysDescr:  pdu(oidSysDescr, []byte("TP-Link JetStream T1600G\nversion 3")),
		oidSysUpTime: pdu(oidSysUpTime, uint32(f.uptime*100)),
		oidSysName:   pdu(oidSysName, []byte("sw-bureau")),
	}, nil
}

func (f *fake) Walk(oid string) ([]gosnmp.SnmpPDU, error) {
	two := func(a, b any) []gosnmp.SnmpPDU { return []gosnmp.SnmpPDU{pdu(oid+".1", a), pdu(oid+".2", b)} }
	switch oid {
	case oidIfDescr:
		return append(two([]byte("port 1"), []byte("port 2")), pdu(oid+".99", []byte("vlan1"))), nil
	case oidIfType:
		return append(two(6, 6), pdu(oid+".99", 53)), nil
	case oidIfAdmin:
		return two(1, 1), nil
	case oidIfOper:
		return two(1, 2), nil
	case oidIfName:
		return two([]byte("gi1"), []byte("gi2")), nil
	case oidIfHighSpeed:
		return two(uint(1000), uint(1000)), nil
	case oidIfHCIn:
		return two(f.in, uint64(0)), nil
	case oidIfHCOut:
		return two(uint64(0), uint64(0)), nil
	case oidIfInErrors:
		return two(uint(f.errs), uint(0)), nil
	case oidIfOutErrors:
		return two(uint(0), uint(0)), nil
	case oidBasePortIf:
		return two(1, 2), nil
	case oidQFdbPort:
		return []gosnmp.SnmpPDU{
			pdu(oid+".1.0.21.93.1.2.3", 1),   // le NAS sur le port 1
			pdu(oid+".1.170.187.0.0.0.1", 2), // port 2 : beaucoup d'adresses (une borne)
			pdu(oid+".1.170.187.0.0.0.2", 2),
			pdu(oid+".1.170.187.0.0.0.3", 2),
			pdu(oid+".1.170.187.0.0.0.4", 2),
		}, nil
	}
	return nil, nil
}
func (f *fake) Close() {}

func TestPoll(t *testing.T) {
	targets := []config.Target{
		{Name: "Switch bureau", Address: "192.168.1.2", SNMP: &config.SNMP{Community: "public"}},
		{Name: "NAS", Address: "192.168.1.10", MAC: "00:15:5D:01:02:03"},
		{Name: "Téléphone", Address: "192.168.1.60", MAC: "aa:bb:00:00:00:01"},
	}
	f := &fake{uptime: 100000, in: 1_000_000}
	p := New(func() []config.Target { return targets })
	p.Dial = func(config.Target) (Client, error) { return f, nil }
	now := time.Now()
	ctx := context.Background()

	r := p.poll(ctx, targets[0], now)
	if r.Status != check.OK || !strings.Contains(r.Message, "1/2 ports actifs") || !strings.Contains(r.Message, "depuis 27 h") {
		t.Fatalf("%+v", r)
	}
	// 30 s plus tard : 75 Mo entrés sur le port 1 → 20 Mb/s ; 15 erreurs.
	f.in, f.uptime, f.errs = 1_000_000+75_000_000, 100030, 15
	r = p.poll(ctx, targets[0], now.Add(30*time.Second))
	if r.Status != check.Warning || !strings.Contains(r.Message, "erreurs sur 1 port(s)") || !strings.Contains(r.Message, "↓ 20 Mb/s") {
		t.Fatalf("%+v", r)
	}
	devs := p.Devices("")
	if len(devs) != 1 || devs[0].Name != "sw-bureau" || len(devs[0].Ports) != 2 || devs[0].Ports[0].Devices[0] != "NAS" {
		t.Fatalf("%+v", devs)
	}
	up := p.Uplinks()
	if up["NAS"] != (Link{Parent: "Switch bureau", Port: "gi1"}) {
		t.Fatalf("NAS : %+v", up)
	}
	if _, ok := up["Téléphone"]; ok {
		t.Fatal("port à 4 adresses : pas de lien direct")
	}
	// Redémarrage : signalé, et les débits ne sont pas faussés.
	f.uptime, f.errs = 50, 0
	r = p.poll(ctx, targets[0], now.Add(time.Minute))
	if r.Status != check.Warning || !strings.HasPrefix(r.Message, "a redémarré il y a 0 min") {
		t.Fatalf("%+v", r)
	}
	// Ne répond plus.
	f.down = true
	r = p.poll(ctx, targets[0], now.Add(2*time.Minute))
	if r.Status != check.Unknown || !strings.Contains(r.Message, "mauvaise communauté") {
		t.Fatalf("%+v", r)
	}
}

func TestOidMAC(t *testing.T) {
	if oidMAC("0.21.93.1.2.255") != "00:15:5d:01:02:ff" || oidMAC("1.2.3") != "" {
		t.Fatal(oidMAC("0.21.93.1.2.255"))
	}
}
