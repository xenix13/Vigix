package flows

import (
	"net/netip"
	"sort"
)

// Source décrit d'où viennent les mesures.
type Source struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // netflow | conntrack
	Last int64  `json:"last,omitempty"`
	Note string `json:"note,omitempty"` // problème éventuel, en clair
}

// View est la réponse de /api/flows.
type View struct {
	At      int64    `json:"at"`
	Sources []Source `json:"sources"`
	Pairs   []Pair   `json:"pairs"` // débit en direct
	WAN     struct {
		In  float64 `json:"in"`
		Out float64 `json:"out"`
	} `json:"wan"`
	Hist   []Point           `json:"hist"`
	Top    []Total           `json:"top"`   // plus gros échanges de l'heure
	Names  map[string]string `json:"names"` // noms inverses (DNS) des adresses publiques
	Errors map[string]string `json:"errors,omitempty"`
}

const (
	maxPairs = 400
	maxTop   = 40
)

// Merge fusionne des vues ou des sources qui peuvent voir les mêmes échanges
// (la passerelle et la machine elle-même) : pour chaque paire, la plus grande mesure.
func Merge(at int64, parts ...View) View {
	out := View{At: at, Names: map[string]string{}}
	pairs := map[[2]string]*Pair{}
	tops := map[[2]string]*Total{}
	hist := map[int64]*Point{}
	for _, v := range parts {
		out.Sources = append(out.Sources, v.Sources...)
		for _, p := range v.Pairs {
			if ordered(p.B, p.A) {
				p.A, p.B, p.AB, p.BA = p.B, p.A, p.BA, p.AB
			}
			k := [2]string{p.A, p.B}
			if cur := pairs[k]; cur != nil {
				cur.AB, cur.BA = max(cur.AB, p.AB), max(cur.BA, p.BA)
			} else {
				p := p
				pairs[k] = &p
			}
		}
		for _, t := range v.Top {
			if ordered(t.B, t.A) {
				t.A, t.B, t.AB, t.BA = t.B, t.A, t.BA, t.AB
			}
			k := [2]string{t.A, t.B}
			if cur := tops[k]; cur != nil {
				cur.AB, cur.BA = max(cur.AB, t.AB), max(cur.BA, t.BA)
			} else {
				t := t
				tops[k] = &t
			}
		}
		for _, h := range v.Hist {
			if cur := hist[h.T]; cur != nil {
				cur.In, cur.Out = max(cur.In, h.In), max(cur.Out, h.Out)
			} else {
				h := h
				hist[h.T] = &h
			}
		}
		for k, n := range v.Names {
			out.Names[k] = n
		}
		for k, e := range v.Errors {
			if out.Errors == nil {
				out.Errors = map[string]string{}
			}
			out.Errors[k] = e
		}
	}
	for _, p := range pairs {
		out.Pairs = append(out.Pairs, *p)
		a, _ := netip.ParseAddr(p.A)
		b, _ := netip.ParseAddr(p.B)
		switch {
		case Public(a) && !Public(b):
			out.WAN.In += p.AB
			out.WAN.Out += p.BA
		case Public(b) && !Public(a):
			out.WAN.In += p.BA
			out.WAN.Out += p.AB
		}
	}
	sort.Slice(out.Pairs, func(i, j int) bool { return out.Pairs[i].AB+out.Pairs[i].BA > out.Pairs[j].AB+out.Pairs[j].BA })
	if len(out.Pairs) > maxPairs {
		out.Pairs = out.Pairs[:maxPairs]
	}
	for _, t := range tops {
		out.Top = append(out.Top, *t)
	}
	sort.Slice(out.Top, func(i, j int) bool { return out.Top[i].AB+out.Top[i].BA > out.Top[j].AB+out.Top[j].BA })
	if len(out.Top) > maxTop {
		out.Top = out.Top[:maxTop]
	}
	for _, h := range hist {
		out.Hist = append(out.Hist, *h)
	}
	sort.Slice(out.Hist, func(i, j int) bool { return out.Hist[i].T < out.Hist[j].T })
	if out.Pairs == nil {
		out.Pairs = []Pair{}
	}
	if out.Top == nil {
		out.Top = []Total{}
	}
	if out.Hist == nil {
		out.Hist = []Point{}
	}
	if out.Sources == nil {
		out.Sources = []Source{}
	}
	return out
}

// ordered : x vient avant y (même ordre que les paires de l'agrégateur).
func ordered(x, y string) bool {
	a, errA := netip.ParseAddr(x)
	b, errB := netip.ParseAddr(y)
	if errA != nil || errB != nil {
		return x < y
	}
	return a.Less(b)
}
