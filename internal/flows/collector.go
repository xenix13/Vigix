package flows

import (
	"context"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// Collector rassemble les sources de flux d'un agent.
type Collector struct {
	// NoConntrackRule : ne pas ajouter la règle qui active le suivi des connexions.
	NoConntrackRule bool

	mu      sync.Mutex
	aggs    map[string]*Aggregator
	sources map[string]*Source
	names   map[string]nameEntry
	queue   chan string
	now     func() time.Time
}

type nameEntry struct {
	name string
	at   time.Time
}

func NewCollector() *Collector {
	c := &Collector{aggs: map[string]*Aggregator{}, sources: map[string]*Source{}, names: map[string]nameEntry{},
		queue: make(chan string, 256), now: time.Now}
	go c.resolver()
	return c
}

func (c *Collector) source(name, kind string) (*Aggregator, *Source) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.aggs[name] == nil {
		c.aggs[name] = NewAggregator()
		c.sources[name] = &Source{Name: name, Kind: kind}
	}
	return c.aggs[name], c.sources[name]
}

func (c *Collector) note(name, kind, note string) {
	_, s := c.source(name, kind)
	c.mu.Lock()
	s.Note = note
	c.mu.Unlock()
}

// View : état de toutes les sources de l'agent.
func (c *Collector) View() View {
	c.mu.Lock()
	type part struct {
		g   *Aggregator
		src Source
	}
	parts := make([]part, 0, len(c.aggs))
	for name, g := range c.aggs {
		parts = append(parts, part{g, *c.sources[name]})
	}
	c.mu.Unlock()
	views := make([]View, 0, len(parts))
	for _, p := range parts {
		s := p.g.Snapshot()
		if !s.Last.IsZero() {
			p.src.Last = s.Last.UnixMilli()
		}
		views = append(views, View{Sources: []Source{p.src}, Pairs: s.Pairs, Top: s.Top, Hist: s.Hist})
	}
	v := Merge(c.now().UnixMilli(), views...)
	v.Names = c.lookup(v)
	return v
}

// lookup renvoie les noms connus des adresses publiques et demande les autres.
func (c *Collector) lookup(v View) map[string]string {
	want := map[string]bool{}
	add := func(s string) {
		if a, err := netip.ParseAddr(s); err == nil && Public(a) {
			want[s] = true
		}
	}
	for i, p := range v.Pairs {
		if i >= 60 {
			break
		}
		add(p.A)
		add(p.B)
	}
	for _, t := range v.Top {
		add(t.A)
		add(t.B)
	}
	out := map[string]string{}
	c.mu.Lock()
	defer c.mu.Unlock()
	for ip := range want {
		e, ok := c.names[ip]
		if ok && c.now().Sub(e.at) < time.Hour {
			if e.name != "" {
				out[ip] = e.name
			}
			continue
		}
		c.names[ip] = nameEntry{at: c.now()} // en cours
		select {
		case c.queue <- ip:
		default:
		}
	}
	return out
}

func (c *Collector) resolver() {
	for ip := range c.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		names, _ := net.DefaultResolver.LookupAddr(ctx, ip)
		cancel()
		name := ""
		if len(names) > 0 {
			name = strings.TrimSuffix(names[0], ".")
		}
		c.mu.Lock()
		c.names[ip] = nameEntry{name: name, at: c.now()}
		c.mu.Unlock()
	}
}

// ListenNetFlow reçoit NetFlow v5/v9/IPFIX en UDP (ex. « :2055 »).
func (c *Collector) ListenNetFlow(ctx context.Context, addr string, logf func(string, ...any)) error {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()
	dec := NewNetFlow()
	go func() {
		buf := make([]byte, 65535)
		warned := map[string]bool{}
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				if ctx.Err() == nil {
					logf(i18n.T("flux : réception NetFlow arrêtée : %v"), err)
				}
				return
			}
			ip := from.String()
			if h, _, err := net.SplitHostPort(ip); err == nil {
				ip = h
			}
			recs, err := dec.Decode(buf[:n], ip)
			if err != nil && !warned[ip] {
				logf(i18n.T("flux : paquet NetFlow de %s illisible : %v"), ip, err)
				warned[ip] = true
			}
			g, _ := c.source("NetFlow "+ip, "netflow")
			for _, r := range recs {
				g.Add(r)
			}
		}
	}()
	return nil
}

const ctPath = "/proc/net/nf_conntrack"

// FollowConntrack relève la table de connexions de Linux toutes les 5 s.
func (c *Collector) FollowConntrack(ctx context.Context, logf func(string, ...any)) {
	const name = "Connexions de cette machine"
	if runtime.GOOS != "linux" {
		return
	}
	var cleanup func()
	if c.NoConntrackRule {
		if _, err := os.Stat(ctCount); err != nil {
			c.note(name, "conntrack", i18n.T("table de connexions absente (module nf_conntrack non chargé)"))
			return
		}
		cleanup = func() {}
	} else {
		var how string
		var err error
		cleanup, how, err = enableConntrack(realSys)
		if err != nil {
			c.note(name, "conntrack", err.Error())
			logf(i18n.T("flux : %v"), err)
			return
		}
		if how != "" && how != "pare-feu existant" {
			logf(i18n.T("flux : suivi des connexions activé (%s, règle de comptage seule, retirée à l'arrêt)"), how)
		}
	}
	defer func() { cleanup() }()
	// Compteurs d'octets : désactivés par défaut sur la plupart des systèmes.
	_ = os.WriteFile("/proc/sys/net/netfilter/nf_conntrack_acct", []byte("1"), 0o644)
	g, _ := c.source(name, "conntrack")
	delta := newCtDelta()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		if ctNearlyFull(realSys) {
			cleanup()
			cleanup = func() {}
			c.note(name, "conntrack", i18n.T("table de connexions presque pleine : suivi arrêté pour ne pas gêner la machine"))
			logf(i18n.T("flux : table de connexions presque pleine, règle de comptage retirée"))
		}
		// /proc/net/nf_conntrack si le noyau l'expose, sinon netlink (noyau Proxmox).
		var flows []ctFlow
		var hasBytes bool
		var err error
		if f, e := os.Open(ctPath); e == nil {
			flows, hasBytes = parseConntrack(f)
			_ = f.Close()
		} else {
			// Lecture interrompue si la table change pendant le parcours : on réessaie.
			for try := 0; try < 3; try++ {
				if flows, hasBytes, err = netlinkConntrack(); err == nil {
					break
				}
			}
			if err != nil {
				c.note(name, "conntrack", i18n.T("table de connexions illisible : ")+err.Error())
			}
		}
		if err == nil {
			if !hasBytes && len(flows) > 0 {
				c.note(name, "conntrack", i18n.T("compteurs d'octets désactivés (sysctl net.netfilter.nf_conntrack_acct=1)"))
			} else {
				c.note(name, "conntrack", "")
				for _, r := range delta.next(flows) {
					g.Add(r)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
