// Package flows mesure qui échange avec qui sur le réseau : NetFlow / IPFIX
// envoyé par la passerelle, et table de connexions (conntrack) de chaque
// agent Linux. Les débits servent aux points animés de la carte.
package flows

import (
	"net/netip"
	"sort"
	"sync"
	"time"
)

// Record est un échange observé : octets de Src vers Dst.
type Record struct {
	Src, Dst         netip.Addr
	SrcPort, DstPort uint16
	Proto            uint8
	Bytes, Packets   uint64
}

const (
	bucket  = 5 * time.Second
	buckets = 4 // 20 s d'historique fin : débit « en direct » sur les 15 dernières secondes complètes
	live    = 3
)

type pairKey struct{ a, b netip.Addr } // a < b

type pairVal struct {
	ab, ba uint64 // octets
	proto  uint8
	port   uint16 // port du côté « service » (le plus petit)
}

// Aggregator cumule les échanges d'une source.
type Aggregator struct {
	mu      sync.Mutex
	now     func() time.Time
	ring    [buckets]map[pairKey]*pairVal
	ringT   [buckets]int64          // début de chaque case (ms)
	half    [2]map[pairKey]*pairVal // deux demi-heures : l'heure écoulée, à peu près
	halfT   int64
	minutes map[int64]*wan // trafic Internet par minute
	last    time.Time
}

type wan struct{ in, out uint64 }

func NewAggregator() *Aggregator {
	return &Aggregator{now: time.Now, half: [2]map[pairKey]*pairVal{{}, {}}, minutes: map[int64]*wan{}}
}

// Public indique si une adresse est sur Internet.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsMulticast() &&
		!a.IsUnspecified() && !a.IsLinkLocalMulticast() && !cgnat.Contains(a)
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Add compte un échange.
func (g *Aggregator) Add(r Record) {
	src, dst := r.Src.Unmap(), r.Dst.Unmap()
	if !src.IsValid() || !dst.IsValid() || r.Bytes == 0 || src == dst {
		return
	}
	if dst.IsMulticast() || dst == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.last = now
	k, forward := pairKey{src, dst}, true
	if dst.Less(src) {
		k, forward = pairKey{dst, src}, false
	}
	port := min(r.SrcPort, r.DstPort)
	if port == 0 {
		port = max(r.SrcPort, r.DstPort)
	}
	add := func(m map[pairKey]*pairVal) {
		v := m[k]
		if v == nil {
			v = &pairVal{proto: r.Proto, port: port}
			m[k] = v
		}
		if forward {
			v.ab += r.Bytes
		} else {
			v.ba += r.Bytes
		}
	}
	add(g.slot(now))
	if now.UnixMilli()-g.halfT >= (30 * time.Minute).Milliseconds() {
		if now.UnixMilli()-g.halfT >= time.Hour.Milliseconds() {
			g.half[0] = map[pairKey]*pairVal{}
		} else {
			g.half[0] = g.half[1]
		}
		g.half[1], g.halfT = map[pairKey]*pairVal{}, now.UnixMilli()
	}
	add(g.half[1])
	if Public(src) != Public(dst) {
		m := now.Truncate(time.Minute).UnixMilli()
		w := g.minutes[m]
		if w == nil {
			w = &wan{}
			g.minutes[m] = w
			for t := range g.minutes {
				if t < m-int64(time.Hour/time.Millisecond) {
					delete(g.minutes, t)
				}
			}
		}
		if Public(src) {
			w.in += r.Bytes
		} else {
			w.out += r.Bytes
		}
	}
}

func (g *Aggregator) slot(now time.Time) map[pairKey]*pairVal {
	start := now.Truncate(bucket).UnixMilli()
	i := int(start/bucket.Milliseconds()) % buckets
	if g.ringT[i] != start || g.ring[i] == nil {
		g.ring[i], g.ringT[i] = map[pairKey]*pairVal{}, start
	}
	return g.ring[i]
}

// Pair : débit entre deux adresses (octets par seconde, dans chaque sens).
type Pair struct {
	A     string  `json:"a"`
	B     string  `json:"b"`
	AB    float64 `json:"ab"`
	BA    float64 `json:"ba"`
	Proto uint8   `json:"proto,omitempty"`
	Port  uint16  `json:"port,omitempty"`
}

// Total : octets échangés sur la dernière heure.
type Total struct {
	A     string `json:"a"`
	B     string `json:"b"`
	AB    uint64 `json:"ab"`
	BA    uint64 `json:"ba"`
	Proto uint8  `json:"proto,omitempty"`
	Port  uint16 `json:"port,omitempty"`
}

// Point : trafic Internet moyen sur une minute (octets par seconde).
type Point struct {
	T   int64   `json:"t"`
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

// Snapshot : état d'une source à un instant.
type Snapshot struct {
	Pairs []Pair
	Top   []Total
	Hist  []Point
	Last  time.Time
}

// Snapshot renvoie le débit en direct (15 dernières secondes complètes), les
// plus gros échanges de l'heure et le trafic Internet minute par minute.
func (g *Aggregator) Snapshot() Snapshot {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	cur := now.Truncate(bucket).UnixMilli()
	sum := map[pairKey]*pairVal{}
	for i := 0; i < buckets; i++ {
		t := g.ringT[i]
		if g.ring[i] == nil || t >= cur || t < cur-live*bucket.Milliseconds() {
			continue
		}
		for k, v := range g.ring[i] {
			s := sum[k]
			if s == nil {
				s = &pairVal{proto: v.proto, port: v.port}
				sum[k] = s
			}
			s.ab += v.ab
			s.ba += v.ba
		}
	}
	secs := float64(live * bucket / time.Second)
	var out Snapshot
	out.Last = g.last
	for k, v := range sum {
		out.Pairs = append(out.Pairs, Pair{A: k.a.String(), B: k.b.String(), AB: float64(v.ab) / secs, BA: float64(v.ba) / secs, Proto: v.proto, Port: v.port})
	}
	tot := map[pairKey]*pairVal{}
	for _, h := range g.half {
		for k, v := range h {
			t := tot[k]
			if t == nil {
				t = &pairVal{proto: v.proto, port: v.port}
				tot[k] = t
			}
			t.ab += v.ab
			t.ba += v.ba
		}
	}
	for k, v := range tot {
		out.Top = append(out.Top, Total{A: k.a.String(), B: k.b.String(), AB: v.ab, BA: v.ba, Proto: v.proto, Port: v.port})
	}
	for t, w := range g.minutes {
		if t < now.Truncate(time.Minute).UnixMilli() { // minutes complètes
			out.Hist = append(out.Hist, Point{T: t, In: float64(w.in) / 60, Out: float64(w.out) / 60})
		}
	}
	sort.Slice(out.Hist, func(i, j int) bool { return out.Hist[i].T < out.Hist[j].T })
	return out
}
