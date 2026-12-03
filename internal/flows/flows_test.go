package flows

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"testing"
	"time"
)

var (
	pve  = netip.MustParseAddr("192.168.1.10")
	nas  = netip.MustParseAddr("192.168.1.30")
	nflx = netip.MustParseAddr("45.57.1.2")
)

func be16(b []byte, v uint16) []byte { return binary.BigEndian.AppendUint16(b, v) }
func be32(b []byte, v uint32) []byte { return binary.BigEndian.AppendUint32(b, v) }

func TestNetFlowV5(t *testing.T) {
	p := be16(nil, 5)
	p = be16(p, 1)                     // 1 enregistrement
	p = append(p, make([]byte, 18)...) // horloges, séquence, type
	p = be16(p, 0x4000|10)             // échantillonnage 1/10
	r := append(nflx.AsSlice(), pve.AsSlice()...)
	r = append(r, make([]byte, 8)...) // next hop, interfaces
	r = be32(r, 7)                    // paquets
	r = be32(r, 1000)                 // octets
	r = append(r, make([]byte, 8)...) // horloges
	r = be16(r, 443)
	r = be16(r, 51000)
	r = append(r, 0, 0, 6, 0)          // pad, flags, proto, tos
	r = append(r, make([]byte, 10)...) // AS, masques, pad
	recs, err := NewNetFlow().Decode(append(p, r...), "gw")
	if err != nil || len(recs) != 1 {
		t.Fatalf("%v %v", recs, err)
	}
	if g := recs[0]; g.Src != nflx || g.Dst != pve || g.Bytes != 10000 || g.SrcPort != 443 || g.Proto != 6 {
		t.Fatalf("v5 : %+v", g)
	}
}

// template : identifiants de champs et longueurs.
func tplSet(setID, id uint16, fields [][2]uint16) []byte {
	b := be16(nil, id)
	b = be16(b, uint16(len(fields)))
	for _, f := range fields {
		b = be16(b, f[0])
		b = be16(b, f[1])
	}
	return append(be16(be16(nil, setID), uint16(4+len(b))), b...)
}

func dataSet(id uint16, rows ...[]byte) []byte {
	var b []byte
	for _, r := range rows {
		b = append(b, r...)
	}
	return append(be16(be16(nil, id), uint16(4+len(b))), b...)
}

var tplFields = [][2]uint16{{fSrc4, 4}, {fDst4, 4}, {fSrcPort, 2}, {fDstPort, 2}, {fProto, 1}, {fBytes, 8}, {fPackets, 4}}

func row(src, dst netip.Addr, sp, dp uint16, bytes uint64) []byte {
	b := append(src.AsSlice(), dst.AsSlice()...)
	b = be16(b, sp)
	b = be16(b, dp)
	b = append(b, 6)
	b = binary.BigEndian.AppendUint64(b, bytes)
	return be32(b, 3)
}

func TestNetFlowV9EtIPFIX(t *testing.T) {
	n := NewNetFlow()
	// v9 : données avant le modèle (ignorées), puis modèle + données.
	hdr9 := func(sets ...[]byte) []byte {
		h := be16(nil, 9)
		h = be16(h, uint16(len(sets)))
		h = append(h, make([]byte, 12)...)
		h = be32(h, 7) // source id
		for _, s := range sets {
			h = append(h, s...)
		}
		return h
	}
	data := dataSet(300, row(pve, nas, 51000, 445, 5000), row(nas, pve, 445, 51000, 900))
	if recs, _ := n.Decode(hdr9(data), "gw"); len(recs) != 0 {
		t.Fatal("données sans modèle acceptées")
	}
	recs, err := n.Decode(hdr9(tplSet(0, 300, tplFields), data), "gw")
	if err != nil || len(recs) != 2 || recs[0].Bytes != 5000 || recs[1].Src != nas || recs[0].DstPort != 445 {
		t.Fatalf("v9 : %+v %v", recs, err)
	}
	// Autre équipement : ses propres modèles.
	if recs, _ := n.Decode(hdr9(data), "autre"); len(recs) != 0 {
		t.Fatal("modèle partagé entre équipements")
	}
	// IPFIX, avec un champ propre à un fabricant (numéro d'entreprise).
	tpl := be16(nil, 400)
	tpl = be16(tpl, 3)
	tpl = be16(be16(tpl, fSrc4), 4)
	tpl = be16(be16(tpl, fDst4), 4)
	tpl = be32(be16(be16(tpl, 0x8000|12), 2), 29305) // champ fabricant de 2 octets
	tplS := append(be16(be16(nil, 2), uint16(4+len(tpl))), tpl...)
	tplS = append(tplS, tplSet(2, 401, [][2]uint16{{fSrc4, 4}, {fDst4, 4}, {fBytes64, 8}})...)
	d := append(nflx.AsSlice(), pve.AsSlice()...)
	d = binary.BigEndian.AppendUint64(d, 123456)
	body := append(tplS, dataSet(401, d)...)
	h := be16(nil, 10)
	h = be16(h, uint16(16+len(body)))
	h = append(h, make([]byte, 8)...)
	h = be32(h, 1)
	recs, err = n.Decode(append(h, body...), "gw")
	if err != nil || len(recs) != 1 || recs[0].Bytes != 123456 || recs[0].Src != nflx {
		t.Fatalf("IPFIX : %+v %v", recs, err)
	}
}

func TestConntrack(t *testing.T) {
	d := newCtDelta()
	f, has := parseConntrack(strings.NewReader(strings.NewReplacer("FWD", "1000", "REV", "50000").Replace(tableTxt)))
	if !has || len(f) != 2 || f[0].bytesRev != 50000 || f[0].dport != 443 {
		t.Fatalf("lecture : %+v", f)
	}
	if recs := d.next(f); len(recs) != 0 {
		t.Fatal("premier relevé compté")
	}
	f, _ = parseConntrack(strings.NewReader(strings.NewReplacer("FWD", "3000", "REV", "250000").Replace(tableTxt)))
	recs := d.next(f)
	if len(recs) != 2 || recs[0].Bytes != 2000 || recs[1].Bytes != 200000 || recs[1].Src != nflx || recs[1].Dst != pve {
		t.Fatalf("écart : %+v", recs)
	}
	if _, has := parseConntrack(strings.NewReader("ipv4 2 tcp 6 10 ESTABLISHED src=1.1.1.1 dst=2.2.2.2 sport=1 dport=2 src=2.2.2.2 dst=1.1.1.1 sport=2 dport=1 use=1\n")); has {
		t.Fatal("compteurs vus là où il n'y en a pas")
	}
}

const tableTxt = `ipv4     2 tcp      6 431999 ESTABLISHED src=192.168.1.10 dst=45.57.1.2 sport=51000 dport=443 packets=10 bytes=FWD src=45.57.1.2 dst=82.64.1.1 sport=443 dport=51000 packets=8 bytes=REV [ASSURED] mark=0 use=1
ipv4     2 udp      17 25 src=192.168.1.10 dst=192.168.1.30 sport=5353 dport=5353 packets=1 bytes=100 [UNREPLIED] src=192.168.1.30 dst=192.168.1.10 sport=5353 dport=5353 packets=0 bytes=0 mark=0 use=1
`

func TestAgregationEtFusion(t *testing.T) {
	now := time.Date(2026, 12, 3, 2, 30, 7, 0, time.UTC)
	g := NewAggregator()
	g.now = func() time.Time { return now }
	// 15 s complètes avant la case en cours : 3 cases de 5 s.
	for i := 1; i <= 3; i++ {
		g.now = func() time.Time { return now.Truncate(bucket).Add(-time.Duration(i) * bucket).Add(time.Second) }
		g.Add(Record{Src: nflx, Dst: pve, SrcPort: 443, DstPort: 51000, Proto: 6, Bytes: 150_000})
		g.Add(Record{Src: pve, Dst: nflx, SrcPort: 51000, DstPort: 443, Proto: 6, Bytes: 15_000})
		g.Add(Record{Src: pve, Dst: nas, SrcPort: 50000, DstPort: 445, Proto: 6, Bytes: 1_500_000})
	}
	g.now = func() time.Time { return now }
	g.Add(Record{Src: pve, Dst: nas, Bytes: 999}) // case en cours : pas encore comptée
	s := g.Snapshot()
	if len(s.Pairs) != 2 {
		t.Fatalf("paires : %+v", s.Pairs)
	}
	v := Merge(now.UnixMilli(), View{Pairs: s.Pairs, Top: s.Top, Hist: s.Hist})
	if v.WAN.In != 30_000 || v.WAN.Out != 3_000 {
		t.Fatalf("Internet : %+v", v.WAN)
	}
	if p := v.Pairs[0]; p.A != pve.String() || p.B != nas.String() || p.AB != 300_000 || p.Port != 445 {
		t.Fatalf("paire locale : %+v", p)
	}
	if len(v.Top) != 2 || v.Top[0].AB != 4_500_999 {
		t.Fatalf("heure : %+v", v.Top)
	}
	// La passerelle et la machine voient le même échange : pas de double compte.
	w := Merge(0, v, View{Pairs: []Pair{{A: pve.String(), B: nflx.String(), AB: 1000, BA: 20_000}}})
	if w.WAN.In != 30_000 || w.WAN.Out != 3_000 {
		t.Fatalf("fusion : %+v", w.WAN)
	}
}

func TestPublic(t *testing.T) {
	for s, want := range map[string]bool{"8.8.8.8": true, "192.168.1.1": false, "10.0.0.1": false, "100.72.1.1": false, "fe80::1": false, "2a01:e0a::1": true, "fd00::1": false} {
		if Public(netip.MustParseAddr(s)) != want {
			t.Errorf("%s", s)
		}
	}
}

// Une connexion sautée par une lecture incomplète ne doit pas recompter tout son historique.
func TestCtDeltaMissedReading(t *testing.T) {
	d := newCtDelta()
	a, b := netip.MustParseAddr("192.168.1.10"), netip.MustParseAddr("192.168.1.20")
	fl := func(fwd uint64) []ctFlow {
		return []ctFlow{{key: "tcp a>b", src: a, dst: b, sport: 50000, dport: 445, proto: 6, bytesFwd: fwd}}
	}
	sum := func(r []Record) (n uint64) {
		for _, x := range r {
			n += x.Bytes
		}
		return
	}
	d.next(fl(10_000_000)) // premier relevé : ignoré
	if got := sum(d.next(fl(11_000_000))); got != 1_000_000 {
		t.Fatalf("relevé normal : %d", got)
	}
	if got := sum(d.next(nil)); got != 0 { // connexion sautée
		t.Fatalf("relevé incomplet : %d", got)
	}
	if got := sum(d.next(fl(13_000_000))); got != 2_000_000 {
		t.Fatalf("après un relevé incomplet : %d octets, attendu 2 000 000 (et non tout l'historique)", got)
	}
	for i := 0; i < ctGrace+1; i++ { // vraiment terminée : oubliée
		d.next(nil)
	}
	if _, ok := d.prev["tcp a>b"]; ok {
		t.Fatal("connexion jamais oubliée")
	}
}
