// Package protect surveille le réseau local à la recherche de signes
// d'attaque ou d'intrus (offre Protect) : nouvel appareil, usurpation de la
// passerelle (ARP), conflit d'adresse IP, serveur DHCP pirate, DNS détourné.
//
// Les constats sont des mesures du module « protect » : ils passent par les
// mêmes alertes, notifications et coupures individuelles que le reste.
// Pendant les premières 24 h, l'agent apprend le réseau sans alerter.
package protect

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/discover"
	"github.com/xenix13/vigix/internal/i18n"
)

// Device : un appareil vu sur le réseau.
type Device struct {
	MAC      string   `json:"mac"`
	IPs      []string `json:"ips"`
	Vendor   string   `json:"vendor,omitempty"`
	First    int64    `json:"first"`
	Last     int64    `json:"last"`
	Approved bool     `json:"approved,omitempty"` // reconnu depuis l'appli
	Private  bool     `json:"private,omitempty"`  // adresse MAC aléatoire (téléphone, tablette)
}

type state struct {
	Started     int64              `json:"started"`
	Known       map[string]*Device `json:"known"`
	GatewayIP   string             `json:"gateway_ip,omitempty"`
	GatewayMAC  string             `json:"gateway_mac,omitempty"`
	DHCPServers []string           `json:"dhcp_servers,omitempty"`
}

type event struct {
	res   check.Result
	until time.Time
}

// Env : accès au système (remplaçable dans les tests).
type Env struct {
	ARP     func() map[string]string // IP → MAC
	Gateway func() string
	Sweep   func(ctx context.Context) // réveille la table ARP (une fois toutes les 10 min)
	DHCP    func(ctx context.Context) ([]string, error)
	Resolve func(ctx context.Context, host string) ([]string, error)
	Vendor  func(mac string) string
	Now     func() time.Time
	Allowed func() bool // l'offre en vigueur inclut Protect
}

// Protect : le module.
type Protect struct {
	path  string
	env   Env
	Learn time.Duration // apprentissage sans alerte (24 h)
	// NewDeviceAlert : un nouvel appareil déclenche une alerte (sinon : information).
	NewDeviceAlert bool

	mu       sync.Mutex
	st       state
	events   map[string]event
	history  map[string][]seenAt // IP → MAC successives (conflits)
	lastSlow time.Time
	lastDHCP string // état du dernier contrôle DHCP
	lastDNS  check.Result
	dhcpRes  check.Result
	active   func() bool
}

type seenAt struct {
	mac string
	t   time.Time
}

// New ouvre l'état gardé dans path (protect.json).
func New(path string, env Env) *Protect {
	p := &Protect{path: path, env: env, Learn: 24 * time.Hour, events: map[string]event{}, history: map[string][]seenAt{}}
	if p.env.Now == nil {
		p.env.Now = time.Now
	}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &p.st)
	}
	if p.st.Known == nil {
		p.st.Known = map[string]*Device{}
	}
	return p
}

// SetActive : l'agent répond-il pour le site en ce moment (hub, ou maître de la pile) ?
// Inactif, le module ne mesure rien : un seul agent surveille le réseau.
func (p *Protect) SetActive(f func() bool) {
	p.mu.Lock()
	p.active = f
	p.mu.Unlock()
}

// Active : le module surveille le réseau sur cet agent.
func (p *Protect) Active() bool {
	p.mu.Lock()
	f := p.active
	p.mu.Unlock()
	return f == nil || f()
}

// Export : état à copier sur les agents en attente de la pile. Les dates sont
// arrondies à l'heure pour que la copie ne change pas à chaque tour.
func (p *Protect) Export() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.st
	st.Known = make(map[string]*Device, len(p.st.Known))
	for k, d := range p.st.Known {
		c := *d
		c.IPs = append([]string(nil), d.IPs...)
		c.Last -= c.Last % 3600
		st.Known[k] = &c
	}
	b, _ := json.Marshal(st)
	return b
}

// Import : état reçu du maître (agent en attente seulement). Si cet agent prend
// le relais, il connaît déjà le réseau : pas de nouvel apprentissage ni d'alertes en rafale.
func (p *Protect) Import(b []byte) error {
	if p.Active() {
		return nil
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	if st.Known == nil {
		st.Known = map[string]*Device{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st = st
	p.save()
	return nil
}

// SystemEnv : vrai réseau.
func SystemEnv(oui map[string]string) Env {
	return Env{
		ARP:     discover.ReadARP,
		Gateway: discover.DefaultGateway,
		Sweep:   sweep,
		DHCP:    probeDHCP,
		Resolve: func(ctx context.Context, h string) ([]string, error) { return net.DefaultResolver.LookupHost(ctx, h) },
		Vendor:  func(mac string) string { return discover.LookupVendor(oui, mac) },
	}
}

func (p *Protect) Name() string { return "protect" }
func (p *Protect) Detect() bool { return true }

func (p *Protect) learning(now time.Time) bool {
	return p.st.Started == 0 || now.Unix()-p.st.Started < int64(p.Learn/time.Second)
}

// Run fait un tour de surveillance.
func (p *Protect) Run(ctx context.Context) ([]check.Result, error) {
	now := p.env.Now()
	if !p.Active() {
		return nil, nil
	}
	if p.env.Allowed != nil && !p.env.Allowed() {
		return []check.Result{{Check: "protect", Target: "Surveillance du réseau", Status: check.Unknown, Time: now,
			Message: i18n.T("Non incluse dans l'offre en vigueur (offres Pro et Entreprise)."),
			Labels:  map[string]string{"kind": "summary", "locked": "true", check.LabelNoAlert: "true"}}}, nil
	}
	slow := now.Sub(p.lastSlow) >= 10*time.Minute
	if slow {
		p.lastSlow = now
		if p.env.Sweep != nil {
			p.env.Sweep(ctx)
		}
	}
	arp := p.env.ARP()
	gw := ""
	if p.env.Gateway != nil {
		gw = p.env.Gateway()
	}

	p.mu.Lock()
	if p.st.Started == 0 { // l'apprentissage commence au premier tour actif
		p.st.Started = now.Unix()
	}
	learning := p.learning(now)
	p.watchDevices(arp, now, learning)
	p.watchConflicts(arp, now)
	p.watchGateway(arp, gw, now, learning)
	p.mu.Unlock()

	if slow {
		p.checkDHCP(ctx, now)
		p.checkDNS(ctx, now)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	out := []check.Result{p.summary(now, learning)}
	if p.dhcpRes.Target != "" {
		out = append(out, p.dhcpRes)
	}
	if p.lastDNS.Target != "" {
		out = append(out, p.lastDNS)
	}
	keys := make([]string, 0, len(p.events))
	for k, e := range p.events {
		if now.After(e.until) {
			delete(p.events, k)
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := p.events[k].res
		r.Time = now
		out = append(out, r)
	}
	p.save()
	return out, nil
}

func (p *Protect) summary(now time.Time, learning bool) check.Result {
	n, newer := 0, 0
	for _, d := range p.st.Known {
		if now.Unix()-d.Last < 7*86400 {
			n++
		}
		if !d.Approved && now.Unix()-d.First < 86400 && d.First-p.st.Started > int64(p.Learn/time.Second) {
			newer++
		}
	}
	msg := fmt.Sprintf(i18n.T("%d appareils vus cette semaine"), n)
	if n <= 1 {
		msg = fmt.Sprintf(i18n.T("%d appareil vu cette semaine"), n)
	}
	if learning {
		end := time.Unix(p.st.Started, 0).Add(p.Learn)
		msg += fmt.Sprintf(i18n.T(" · apprentissage du réseau jusqu'au %s"), end.Format("02/01 à 15:04"))
	}
	return check.Result{Check: "protect", Target: "Surveillance du réseau", Status: check.OK, Time: now, Message: msg,
		Value: float64(n), Labels: map[string]string{"kind": "summary", "learning": fmt.Sprint(learning), "new": fmt.Sprint(newer)}}
}

// watchDevices : inventaire, et alerte pour un appareil jamais vu (hors apprentissage).
func (p *Protect) watchDevices(arp map[string]string, now time.Time, learning bool) {
	for ip, mac := range arp {
		mac = strings.ToLower(mac)
		d := p.st.Known[mac]
		if d == nil {
			d = &Device{MAC: mac, First: now.Unix(), Private: discover.RandomMAC(mac)}
			if p.env.Vendor != nil {
				d.Vendor = p.env.Vendor(mac)
			}
			p.st.Known[mac] = d
			if !learning {
				who := d.Vendor
				if who == "" && d.Private {
					who = i18n.T("adresse privée (téléphone ou tablette ?)")
				} else if who == "" {
					who = i18n.T("fabricant inconnu")
				}
				// Simple information par défaut : sur un réseau d'entreprise, des appareils
				// arrivent tous les jours. NewDeviceAlert en fait une alerte.
				st, labels := check.OK, map[string]string{"kind": "new_device", "mac": mac, "ip": ip, "vendor": d.Vendor}
				if p.NewDeviceAlert {
					st = check.Warning
				} else {
					labels[check.LabelNoAlert] = "true"
				}
				p.events["new|"+mac] = event{until: now.Add(24 * time.Hour), res: check.Result{
					Check: "protect", Target: "Nouvel appareil " + mac, Status: st,
					Message: fmt.Sprintf(i18n.T("Jamais vu avant : %s, %s, arrivé à %s."), ip, who, now.Format("15:04")),
					Labels:  labels,
				}}
			}
		}
		d.Last = now.Unix()
		if !contains(d.IPs, ip) {
			d.IPs = append([]string{ip}, d.IPs...)
			if len(d.IPs) > 5 {
				d.IPs = d.IPs[:5]
			}
		}
	}
}

// watchConflicts : une même adresse IP qui passe d'un appareil à l'autre et revient.
func (p *Protect) watchConflicts(arp map[string]string, now time.Time) {
	for ip, mac := range arp {
		mac = strings.ToLower(mac)
		h := p.history[ip]
		keep := h[:0]
		for _, x := range h {
			if now.Sub(x.t) < 10*time.Minute {
				keep = append(keep, x)
			}
		}
		if len(keep) == 0 || keep[len(keep)-1].mac != mac {
			keep = append(keep, seenAt{mac, now})
		}
		p.history[ip] = keep
		macs := map[string]bool{}
		for _, x := range keep {
			macs[x.mac] = true
		}
		if len(macs) >= 2 && len(keep) >= 3 { // A → B → A : deux appareils se disputent l'adresse
			var list []string
			for m := range macs {
				list = append(list, m)
			}
			sort.Strings(list)
			p.events["conflict|"+ip] = event{until: now.Add(30 * time.Minute), res: check.Result{
				Check: "protect", Target: "Conflit d'adresse " + ip, Status: check.Warning,
				Message: fmt.Sprintf(i18n.T("%s est utilisée à tour de rôle par %s : deux appareils ont la même adresse IP (adresse fixe en double, ou usurpation)."), ip, strings.Join(list, " et ")),
				Labels:  map[string]string{"kind": "ip_conflict", "ip": ip, "macs": strings.Join(list, ",")},
			}}
		}
	}
}

// watchGateway : la passerelle change d'adresse MAC, surtout vers celle d'un autre appareil (ARP spoofing).
func (p *Protect) watchGateway(arp map[string]string, gw string, now time.Time, learning bool) {
	if gw == "" {
		return
	}
	mac := strings.ToLower(arp[gw])
	if mac == "" {
		return
	}
	if p.st.GatewayIP != gw || p.st.GatewayMAC == "" {
		p.st.GatewayIP, p.st.GatewayMAC = gw, mac
		return
	}
	if mac == p.st.GatewayMAC {
		return
	}
	// L'adresse MAC de la passerelle porte aussi une autre IP : un appareil se fait passer pour elle.
	var other []string
	for ip, m := range arp {
		if ip != gw && strings.EqualFold(m, mac) {
			other = append(other, ip)
		}
	}
	if len(other) > 0 {
		sort.Strings(other)
		p.events["spoof|"+gw] = event{until: now.Add(time.Hour), res: check.Result{
			Check: "protect", Target: "Usurpation de la passerelle", Status: check.Critical,
			Message: fmt.Sprintf(i18n.T("L'appareil %s (%s) se fait passer pour la passerelle %s : le trafic peut être intercepté (attaque « ARP spoofing »). Débranche-le ou vérifie-le."), strings.Join(other, ", "), mac, gw),
			Labels:  map[string]string{"kind": "arp_spoof", "ip": gw, "mac": mac, "attacker": strings.Join(other, ",")},
		}}
		return // on garde l'ancienne adresse comme référence
	}
	if learning {
		p.st.GatewayMAC = mac
		return
	}
	p.events["gwchange|"+gw] = event{until: now.Add(6 * time.Hour), res: check.Result{
		Check: "protect", Target: "Passerelle remplacée", Status: check.Warning,
		Message: fmt.Sprintf(i18n.T("La passerelle %s a changé d'adresse MAC (%s → %s). Normal si la box ou le routeur vient d'être changé."), gw, p.st.GatewayMAC, mac),
		Labels:  map[string]string{"kind": "gateway_change", "ip": gw, "old": p.st.GatewayMAC, "mac": mac},
	}}
	p.st.GatewayMAC = mac // nouvelle référence
}

// checkDHCP : seul le serveur DHCP habituel doit répondre.
func (p *Protect) checkDHCP(ctx context.Context, now time.Time) {
	if p.env.DHCP == nil {
		return
	}
	servers, err := p.env.DHCP(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	res := check.Result{Check: "protect", Target: "Serveur DHCP", Status: check.OK, Time: now,
		Labels: map[string]string{"kind": "dhcp"}}
	if err != nil {
		res.Status, res.Message = check.Unknown, i18n.T("Contrôle impossible : ")+err.Error()
		p.dhcpRes = res
		return
	}
	learning := p.learning(now)
	var rogue []string
	for _, s := range servers {
		if contains(p.st.DHCPServers, s) {
			continue
		}
		if learning || len(p.st.DHCPServers) == 0 {
			p.st.DHCPServers = append(p.st.DHCPServers, s)
			continue
		}
		rogue = append(rogue, s)
	}
	switch {
	case len(rogue) > 0:
		res.Status = check.Critical
		res.Message = fmt.Sprintf(i18n.T("Serveur DHCP inconnu : %s. Il peut distribuer de fausses adresses (passerelle, DNS) aux appareils du réseau."), strings.Join(rogue, ", "))
		res.Labels["rogue"] = strings.Join(rogue, ",")
	case len(servers) == 0:
		res.Status, res.Message = check.Unknown, i18n.T("Aucun serveur DHCP n'a répondu (normal si les adresses sont fixes).")
		res.Labels[check.LabelNoAlert] = "true"
	default:
		res.Message = i18n.T("Seul le serveur habituel répond : ") + strings.Join(servers, ", ")
	}
	p.dhcpRes = res
}

// checkDNS : le résolveur ne doit ni inventer des réponses ni renvoyer vers le réseau local.
func (p *Protect) checkDNS(ctx context.Context, now time.Time) {
	if p.env.Resolve == nil {
		return
	}
	res := check.Result{Check: "protect", Target: "Résolution DNS", Status: check.OK, Time: now,
		Labels: map[string]string{"kind": "dns"}, Message: i18n.T("Réponses cohérentes")}
	var bad []string
	reached := false
	for _, h := range []string{"www.google.com", "www.cloudflare.com"} {
		c, cancel := context.WithTimeout(ctx, 4*time.Second)
		ips, err := p.env.Resolve(c, h)
		cancel()
		if err != nil {
			continue
		}
		reached = true
		for _, s := range ips {
			if ip := net.ParseIP(s); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified()) {
				bad = append(bad, h+" → "+s)
			}
		}
	}
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	fake := fmt.Sprintf("vigix-%d.invalid", now.UnixNano()%1e9)
	ghost, err := p.env.Resolve(c, fake)
	cancel()
	switch {
	case len(bad) > 0:
		res.Status = check.Critical
		res.Message = i18n.T("Le DNS renvoie de grands sites vers le réseau local (") + strings.Join(bad, ", ") + i18n.T(") : détournement probable.")
	case err == nil && len(ghost) > 0:
		res.Status = check.Warning
		res.Message = i18n.T("Le DNS répond même pour un nom qui n'existe pas (") + ghost[0] + i18n.T(") : redirection publicitaire du fournisseur, ou détournement.")
	case !reached:
		res.Status, res.Message = check.Unknown, i18n.T("Le DNS ne répond pas.")
	}
	p.mu.Lock()
	p.lastDNS = res
	p.mu.Unlock()
}

// Devices : inventaire pour l'appli, plus récents d'abord.
func (p *Protect) Devices() []Device {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Device, 0, len(p.st.Known))
	for _, d := range p.st.Known {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].First > out[j].First })
	return out
}

// Learning : fin de l'apprentissage (zéro si terminé).
func (p *Protect) Learning() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.env.Now()
	if !p.learning(now) {
		return time.Time{}
	}
	if p.st.Started == 0 {
		return now.Add(p.Learn)
	}
	return time.Unix(p.st.Started, 0).Add(p.Learn)
}

// Approve : l'appareil est reconnu ; son alerte « nouvel appareil » disparaît.
func (p *Protect) Approve(mac string) bool {
	mac = strings.ToLower(mac)
	p.mu.Lock()
	defer p.mu.Unlock()
	d := p.st.Known[mac]
	if d == nil {
		return false
	}
	d.Approved = true
	delete(p.events, "new|"+mac)
	p.save()
	return true
}

func (p *Protect) save() {
	if p.path == "" {
		return
	}
	// ménage : appareils pas revus depuis 90 jours
	old := p.env.Now().Add(-90 * 24 * time.Hour).Unix()
	for m, d := range p.st.Known {
		if d.Last < old {
			delete(p.st.Known, m)
		}
	}
	b, _ := json.Marshal(p.st)
	tmp := p.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, p.path)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
