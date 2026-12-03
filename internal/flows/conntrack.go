package flows

import (
	"bufio"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

// Lecture de la table de connexions de Linux (/proc/net/nf_conntrack) : les
// compteurs d'octets n'y figurent que si net.netfilter.nf_conntrack_acct vaut 1.

type ctFlow struct {
	key                string
	src, dst           netip.Addr
	sport, dport       uint16
	proto              uint8
	bytesFwd, bytesRev uint64
}

// parseConntrack lit la table ; hasBytes indique si les compteurs sont présents.
func parseConntrack(r io.Reader) (flows []ctFlow, hasBytes bool) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 6 {
			continue
		}
		var fl ctFlow
		if p, err := strconv.Atoi(f[3]); err == nil {
			fl.proto = uint8(p)
		}
		seen := map[string]int{}
		for _, kv := range f[4:] {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				continue
			}
			n := seen[k]
			seen[k]++
			switch k {
			case "src":
				if n == 0 {
					fl.src, _ = netip.ParseAddr(v)
				}
			case "dst":
				if n == 0 {
					fl.dst, _ = netip.ParseAddr(v)
				}
			case "sport":
				if n == 0 {
					x, _ := strconv.Atoi(v)
					fl.sport = uint16(x)
				}
			case "dport":
				if n == 0 {
					x, _ := strconv.Atoi(v)
					fl.dport = uint16(x)
				}
			case "bytes":
				hasBytes = true
				x, _ := strconv.ParseUint(v, 10, 64)
				if n == 0 {
					fl.bytesFwd = x
				} else {
					fl.bytesRev = x
				}
			}
		}
		if !fl.src.IsValid() || !fl.dst.IsValid() {
			continue
		}
		fl.key = f[2] + " " + fl.src.String() + ":" + strconv.Itoa(int(fl.sport)) + ">" + fl.dst.String() + ":" + strconv.Itoa(int(fl.dport))
		flows = append(flows, fl)
	}
	return flows, hasBytes
}

// ctDelta transforme deux relevés successifs en échanges : les octets apparus entre les deux.
//
// Une lecture de la table pendant qu'elle change peut sauter des connexions
// (le noyau la parcourt case par case). Une connexion absente d'un relevé est
// donc gardée en mémoire quelques relevés : quand elle réapparaît, seul ce qui
// a circulé depuis est compté, et non tout son historique d'un coup.
type ctDelta struct {
	prev  map[string]ctSeen
	first bool
}

type ctSeen struct {
	bytes  [2]uint64
	missed int // relevés consécutifs où la connexion n'apparaissait pas
}

const ctGrace = 3 // relevés (15 s) avant d'oublier une connexion disparue

func newCtDelta() *ctDelta { return &ctDelta{prev: map[string]ctSeen{}, first: true} }

func (d *ctDelta) next(flows []ctFlow) []Record {
	cur := make(map[string]ctSeen, len(flows))
	var out []Record
	for _, f := range flows {
		cur[f.key] = ctSeen{bytes: [2]uint64{f.bytesFwd, f.bytesRev}}
		if d.first {
			continue // premier relevé : on ne compte pas ce qui s'est passé avant
		}
		p, known := d.prev[f.key]
		fwd, rev := f.bytesFwd, f.bytesRev
		if known && fwd >= p.bytes[0] && rev >= p.bytes[1] {
			fwd, rev = fwd-p.bytes[0], rev-p.bytes[1]
		}
		if fwd > 0 {
			out = append(out, Record{Src: f.src, Dst: f.dst, SrcPort: f.sport, DstPort: f.dport, Proto: f.proto, Bytes: fwd})
		}
		if rev > 0 {
			out = append(out, Record{Src: f.dst, Dst: f.src, SrcPort: f.dport, DstPort: f.sport, Proto: f.proto, Bytes: rev})
		}
	}
	// Connexions absentes de ce relevé : gardées un moment (lecture incomplète).
	for k, p := range d.prev {
		if _, ok := cur[k]; !ok && p.missed < ctGrace {
			p.missed++
			cur[k] = p
		}
	}
	d.prev, d.first = cur, false
	return out
}
