// Package snmp interroge en lecture seule les switchs, routeurs et bornes où le
// SNMP est activé : état et débit de chaque port, erreurs, redémarrages, et table
// des adresses MAC (quel appareil est branché sur quel port).
package snmp

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// OID utiles (MIB-II, IF-MIB, BRIDGE-MIB, Q-BRIDGE-MIB).
const (
	oidSysDescr  = ".1.3.6.1.2.1.1.1.0"
	oidSysUpTime = ".1.3.6.1.2.1.1.3.0"
	oidSysName   = ".1.3.6.1.2.1.1.5.0"

	oidIfDescr      = ".1.3.6.1.2.1.2.2.1.2"
	oidIfType       = ".1.3.6.1.2.1.2.2.1.3"
	oidIfAdmin      = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOper       = ".1.3.6.1.2.1.2.2.1.8"
	oidIfInErrors   = ".1.3.6.1.2.1.2.2.1.14"
	oidIfOutErrors  = ".1.3.6.1.2.1.2.2.1.20"
	oidIfName       = ".1.3.6.1.2.1.31.1.1.1.1"
	oidIfHCIn       = ".1.3.6.1.2.1.31.1.1.1.6"
	oidIfHCOut      = ".1.3.6.1.2.1.31.1.1.1.10"
	oidIfHighSpeed  = ".1.3.6.1.2.1.31.1.1.1.15"
	oidIfAlias      = ".1.3.6.1.2.1.31.1.1.1.18"
	oidBasePortIf   = ".1.3.6.1.2.1.17.1.4.1.2"
	oidFdbPort      = ".1.3.6.1.2.1.17.4.3.1.2"
	oidQFdbPort     = ".1.3.6.1.2.1.17.7.1.2.2.1.2"
	fdbEvery        = 5 * time.Minute
	edgeMaxMACs     = 3 // un port qui voit plus d'adresses mène à un autre switch ou une borne
	errWarnPerCycle = 10
)

// Port : un port (interface) de l'équipement.
type Port struct {
	Index   int      `json:"index"`
	Name    string   `json:"name"`
	Alias   string   `json:"alias,omitempty"` // description saisie sur l'équipement
	Up      bool     `json:"up"`
	Admin   bool     `json:"admin"`      // activé par l'administrateur
	Speed   int64    `json:"speed_mbps"` // vitesse négociée
	InBps   float64  `json:"in_bps"`     // débit entrant (bits/s)
	OutBps  float64  `json:"out_bps"`
	Errors  int64    `json:"errors"` // erreurs depuis la dernière lecture
	MACs    []string `json:"macs,omitempty"`
	Devices []string `json:"devices,omitempty"` // appareils connus derrière ce port
}

// Device : la vue d'un équipement interrogé.
type Device struct {
	Target  string    `json:"target"`
	Name    string    `json:"name"` // sysName
	Descr   string    `json:"descr"`
	Uptime  int64     `json:"uptime_s"`
	Ports   []Port    `json:"ports"`
	Error   string    `json:"error,omitempty"`
	Updated time.Time `json:"updated"`
}

type counters struct {
	in, out, errs uint64
	at            time.Time
}

type state struct {
	prev    map[int]counters
	uptime  int64
	fdb     map[int][]string // port (ifIndex) → adresses MAC
	fdbAt   time.Time
	device  Device
	rebootS int64     // redémarrage détecté (sysUpTime au moment de la détection)
	hpeNone time.Time // dernière fois qu'on n'a pas trouvé de contrôleur HPE
	hpe     []check.Result
}

// Poller est le module « snmp ».
type Poller struct {
	Targets func() []config.Target
	Dial    func(t config.Target) (Client, error) // remplacé dans les tests

	mu    sync.Mutex
	state map[string]*state
}

// Client : ce que le module demande à une session SNMP.
type Client interface {
	Get(oids []string) (map[string]gosnmp.SnmpPDU, error)
	Walk(oid string) ([]gosnmp.SnmpPDU, error)
	Close()
}

func New(targets func() []config.Target) *Poller {
	return &Poller{Targets: targets, Dial: dial, state: map[string]*state{}}
}

func (p *Poller) Name() string { return "snmp" }

func (p *Poller) Detect() bool { return true } // les cibles SNMP peuvent être ajoutées depuis l'appli

func enabled(list []config.Target) []config.Target {
	var out []config.Target
	for _, t := range list {
		if t.SNMP != nil {
			out = append(out, t)
		}
	}
	return out
}

func (p *Poller) Run(ctx context.Context) ([]check.Result, error) {
	list := enabled(p.Targets())
	if len(list) == 0 {
		return nil, nil
	}
	per := make([][]check.Result, len(list))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, t := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			per[i] = p.poll(ctx, t, time.Now())
		}()
	}
	wg.Wait()
	var out []check.Result
	for _, rs := range per {
		out = append(out, rs...)
	}
	// Équipements retirés : on oublie leur état.
	p.mu.Lock()
	keep := map[string]bool{}
	for _, t := range list {
		keep[t.Name] = true
	}
	for k := range p.state {
		if !keep[k] {
			delete(p.state, k)
		}
	}
	p.mu.Unlock()
	return out, nil
}

// poll : le résultat de l'équipement, suivi des disques et volumes RAID HPE si c'est un iLO.
func (p *Poller) poll(ctx context.Context, t config.Target, now time.Time) []check.Result {
	r, c := p.pollPorts(ctx, t, now)
	out := []check.Result{r}
	p.mu.Lock()
	st := p.state[t.Name]
	p.mu.Unlock()
	if c == nil {
		// Équipement muet : on garde les disques connus, en « inconnu ».
		p.mu.Lock()
		for _, h := range st.hpe {
			h.Status, h.Time = check.Unknown, now
			h.Message = i18n.T("plus de nouvelles de l'iLO")
			out = append(out, h)
		}
		p.mu.Unlock()
		return out
	}
	defer c.Close()
	p.mu.Lock()
	skip := !st.hpeNone.IsZero() && now.Sub(st.hpeNone) < hpeRetry
	p.mu.Unlock()
	if skip {
		return out
	}
	hpe, ok := readHPE(c, t.Name, now)
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case ok:
		st.hpe = hpe
	case len(st.hpe) > 0: // un iLO qui répondait : réponse incomplète, on ne l'oublie pas
		for _, h := range st.hpe {
			h.Status, h.Time, h.Message = check.Unknown, now, i18n.T("l'iLO n'a pas donné l'état des disques")
			hpe = append(hpe, h)
		}
	default:
		st.hpeNone = now
	}
	return append(out, hpe...)
}

// pollPorts : état et ports de l'équipement. La session est rendue ouverte (nil en cas d'échec).
func (p *Poller) pollPorts(ctx context.Context, t config.Target, now time.Time) (check.Result, Client) {
	r := check.Result{Check: "snmp", Target: t.Name, Time: now, Labels: map[string]string{"address": t.Address, "kind": "snmp"}}
	p.mu.Lock()
	st := p.state[t.Name]
	if st == nil {
		st = &state{prev: map[int]counters{}}
		p.state[t.Name] = st
	}
	p.mu.Unlock()

	fail := func(err error) check.Result {
		r.Status = check.Unknown
		r.Message = i18n.T("SNMP ne répond pas : ") + explain(err)
		p.mu.Lock()
		st.device.Error, st.device.Target, st.device.Updated = r.Message, t.Name, now
		p.mu.Unlock()
		return r
	}
	c, err := p.Dial(t)
	if err != nil {
		return fail(err), nil
	}

	sys, err := c.Get([]string{oidSysDescr, oidSysUpTime, oidSysName})
	if err != nil {
		c.Close()
		return fail(err), nil
	}
	dev := Device{Target: t.Name, Name: str(sys[oidSysName]), Descr: firstLine(str(sys[oidSysDescr])), Updated: now}
	dev.Uptime = int64(num(sys[oidSysUpTime]) / 100)

	cols := map[string]map[int]gosnmp.SnmpPDU{}
	for _, oid := range []string{oidIfDescr, oidIfType, oidIfAdmin, oidIfOper, oidIfInErrors, oidIfOutErrors,
		oidIfName, oidIfHCIn, oidIfHCOut, oidIfHighSpeed, oidIfAlias} {
		pdus, err := c.Walk(oid)
		if err != nil && oid == oidIfDescr {
			c.Close()
			return fail(err), nil
		}
		cols[oid] = byIndex(oid, pdus)
	}

	p.mu.Lock()
	needFDB := st.fdbAt.IsZero() || now.Sub(st.fdbAt) >= fdbEvery
	p.mu.Unlock()
	var fdb map[int][]string
	if needFDB {
		fdb = readFDB(c)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if fdb != nil {
		st.fdb, st.fdbAt = fdb, now
	}
	rebooted := st.uptime > 0 && dev.Uptime > 0 && dev.Uptime < st.uptime
	st.uptime = dev.Uptime

	var up, total, errs int
	var inBps, outBps float64
	busiest, busy := "", 0.0
	for idx, d := range cols[oidIfDescr] {
		typ := num(cols[oidIfType][idx])
		if typ != 6 && typ != 117 && typ != 71 { // ethernet, gigabit, wifi : les ports physiques
			continue
		}
		port := Port{Index: idx, Name: str(cols[oidIfName][idx]), Alias: str(cols[oidIfAlias][idx]),
			Up: num(cols[oidIfOper][idx]) == 1, Admin: num(cols[oidIfAdmin][idx]) == 1,
			Speed: int64(num(cols[oidIfHighSpeed][idx]))}
		if port.Name == "" {
			port.Name = str(d)
		}
		cur := counters{in: num(cols[oidIfHCIn][idx]), out: num(cols[oidIfHCOut][idx]),
			errs: num(cols[oidIfInErrors][idx]) + num(cols[oidIfOutErrors][idx]), at: now}
		if prev, ok := st.prev[idx]; ok && !rebooted {
			if dt := now.Sub(prev.at).Seconds(); dt > 0 {
				port.InBps = rate(prev.in, cur.in, dt)
				port.OutBps = rate(prev.out, cur.out, dt)
			}
			if cur.errs >= prev.errs {
				port.Errors = int64(cur.errs - prev.errs)
			}
		}
		st.prev[idx] = cur
		port.MACs = st.fdb[idx]
		if port.Admin {
			total++
		}
		if port.Up {
			up++
		}
		inBps += port.InBps
		outBps += port.OutBps
		if port.Errors >= errWarnPerCycle {
			errs++
		}
		if port.Speed > 0 {
			if u := (port.InBps + port.OutBps) / 2 / float64(port.Speed*1e6) * 100; u > busy {
				busy, busiest = u, port.Name
			}
		}
		dev.Ports = append(dev.Ports, port)
	}
	sort.Slice(dev.Ports, func(i, j int) bool { return dev.Ports[i].Index < dev.Ports[j].Index })
	if rebooted {
		st.rebootS = dev.Uptime
	}
	st.device = dev

	r.Status = check.OK
	parts := []string{fmt.Sprintf(i18n.T("%d/%d ports actifs"), up, total),
		fmt.Sprintf("↓ %s ↑ %s", bps(inBps), bps(outBps))}
	if dev.Uptime > 0 {
		parts = append(parts, i18n.T("en marche depuis ")+since(dev.Uptime))
	}
	r.Value, r.Unit = round((inBps+outBps)/1e6), "Mb/s"
	r.Labels["sysname"] = dev.Name
	r.Labels["ports_up"] = strconv.Itoa(up)
	// Problèmes, du plus grave au moins grave.
	switch {
	case st.rebootS > 0 && dev.Uptime-st.rebootS < 600:
		r.Status = check.Warning
		parts = append([]string{i18n.Sprintf("a redémarré il y a %s", since(dev.Uptime))}, parts...)
	case errs > 0:
		r.Status = check.Warning
		parts = append([]string{fmt.Sprintf(i18n.T("erreurs sur %d port(s)"), errs)}, parts...)
	case busy >= 90:
		r.Status = check.Warning
		parts = append([]string{fmt.Sprintf(i18n.T("port %s saturé (%.0f %%)"), busiest, busy)}, parts...)
	}
	if dev.Uptime-st.rebootS >= 600 {
		st.rebootS = 0
	}
	r.Message = strings.Join(parts, " · ")
	return r, c
}

// Devices : la vue détaillée de chaque équipement, avec les appareils connus derrière chaque port.
func (p *Poller) Devices(target string) []Device {
	names := macNames(p.Targets())
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Device{}
	for _, st := range p.state {
		if st.device.Target == "" || (target != "" && st.device.Target != target) {
			continue
		}
		d := st.device
		d.Ports = append([]Port(nil), d.Ports...)
		for i := range d.Ports {
			var devs []string
			for _, m := range d.Ports[i].MACs {
				if n, ok := names[m]; ok {
					devs = append(devs, n)
				}
			}
			sort.Strings(devs)
			d.Ports[i].Devices = devs
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

// Uplinks : pour chaque appareil connu, l'équipement SNMP et le port où il est branché
// (seulement les ports qui ne voient que quelques adresses : un port qui mène à un autre
// switch ou à une borne en voit beaucoup).
func (p *Poller) Uplinks() map[string]Link {
	list := p.Targets()
	names := macNames(list)
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]Link{}
	for _, st := range p.state {
		for _, port := range st.device.Ports {
			if len(port.MACs) == 0 || len(port.MACs) > edgeMaxMACs {
				continue
			}
			for _, m := range port.MACs {
				if n, ok := names[m]; ok && n != st.device.Target {
					out[n] = Link{Parent: st.device.Target, Port: port.Name}
				}
			}
		}
	}
	return out
}

// Link : équipement et port où un appareil est branché.
type Link struct {
	Parent string `json:"parent"`
	Port   string `json:"port"`
}

func macNames(list []config.Target) map[string]string {
	m := map[string]string{}
	for _, t := range list {
		if t.MAC != "" {
			m[strings.ToLower(t.MAC)] = t.Name
		}
	}
	return m
}

// readFDB lit la table des adresses MAC : d'abord par VLAN (Q-BRIDGE), sinon la table simple.
func readFDB(c Client) map[int][]string {
	bridge := map[int]int{} // port du pont → ifIndex
	if pdus, err := c.Walk(oidBasePortIf); err == nil {
		for _, pdu := range pdus {
			bp, _ := strconv.Atoi(lastN(pdu.Name, 1))
			bridge[bp] = int(num(pdu))
		}
	}
	out := map[int][]string{}
	seen := map[string]bool{}
	add := func(macOID string, bp int) {
		mac := oidMAC(macOID)
		if mac == "" || seen[mac] {
			return
		}
		ifx := bridge[bp]
		if ifx == 0 {
			ifx = bp
		}
		seen[mac] = true
		out[ifx] = append(out[ifx], mac)
	}
	if pdus, err := c.Walk(oidQFdbPort); err == nil && len(pdus) > 0 {
		for _, pdu := range pdus {
			add(lastN(pdu.Name, 6), int(num(pdu)))
		}
	} else if pdus, err := c.Walk(oidFdbPort); err == nil {
		for _, pdu := range pdus {
			add(lastN(pdu.Name, 6), int(num(pdu)))
		}
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

func dial(t config.Target) (Client, error) {
	s := t.SNMP
	g := &gosnmp.GoSNMP{Target: hostOf(t.Address), Port: 161, Timeout: 3 * time.Second, Retries: 1,
		MaxOids: gosnmp.MaxOids, MaxRepetitions: 25}
	if s.Port > 0 {
		g.Port = uint16(s.Port)
	}
	if s.Version == "3" {
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		usm := &gosnmp.UsmSecurityParameters{UserName: s.User}
		g.MsgFlags = gosnmp.NoAuthNoPriv
		if s.AuthPass != "" {
			g.MsgFlags = gosnmp.AuthNoPriv
			usm.AuthenticationPassphrase = s.AuthPass
			usm.AuthenticationProtocol = map[string]gosnmp.SnmpV3AuthProtocol{"MD5": gosnmp.MD5, "SHA256": gosnmp.SHA256,
				"SHA512": gosnmp.SHA512}[strings.ToUpper(s.AuthProto)]
			if usm.AuthenticationProtocol == 0 {
				usm.AuthenticationProtocol = gosnmp.SHA
			}
			if s.PrivPass != "" {
				g.MsgFlags = gosnmp.AuthPriv
				usm.PrivacyPassphrase = s.PrivPass
				usm.PrivacyProtocol = gosnmp.AES
				if strings.EqualFold(s.PrivProto, "DES") {
					usm.PrivacyProtocol = gosnmp.DES
				}
			}
		}
		g.SecurityParameters = usm
	} else {
		g.Version = gosnmp.Version2c
		g.Community = s.Community
		if g.Community == "" {
			g.Community = "public"
		}
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return &session{g}, nil
}

type session struct{ g *gosnmp.GoSNMP }

func (s *session) Get(oids []string) (map[string]gosnmp.SnmpPDU, error) {
	res, err := s.g.Get(oids)
	if err != nil {
		return nil, err
	}
	out := map[string]gosnmp.SnmpPDU{}
	for _, v := range res.Variables {
		out[v.Name] = v
	}
	return out, nil
}

func (s *session) Walk(oid string) ([]gosnmp.SnmpPDU, error) { return s.g.BulkWalkAll(oid) }
func (s *session) Close()                                    { s.g.Conn.Close() }

func hostOf(addr string) string {
	if h, _, ok := strings.Cut(addr, ":"); ok && !strings.Contains(addr, "]") && strings.Count(addr, ":") == 1 {
		return h
	}
	return strings.Trim(addr, "[]")
}

func byIndex(prefix string, pdus []gosnmp.SnmpPDU) map[int]gosnmp.SnmpPDU {
	out := map[int]gosnmp.SnmpPDU{}
	for _, p := range pdus {
		i, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(p.Name, prefix), "."))
		if err == nil {
			out[i] = p
		}
	}
	return out
}

func lastN(oid string, n int) string {
	parts := strings.Split(strings.Trim(oid, "."), ".")
	if len(parts) < n {
		return ""
	}
	return strings.Join(parts[len(parts)-n:], ".")
}

// oidMAC : « 0.21.93.1.2.3 » → « 00:15:5d:01:02:03 ».
func oidMAC(s string) string {
	parts := strings.Split(s, ".")
	if len(parts) != 6 {
		return ""
	}
	b := make([]string, 6)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || v > 255 {
			return ""
		}
		b[i] = fmt.Sprintf("%02x", v)
	}
	return strings.Join(b, ":")
}

func str(p gosnmp.SnmpPDU) string {
	switch v := p.Value.(type) {
	case []byte:
		return strings.TrimSpace(string(v))
	case string:
		return strings.TrimSpace(v)
	}
	return ""
}

func num(p gosnmp.SnmpPDU) uint64 {
	if p.Value == nil {
		return 0
	}
	return gosnmp.ToBigInt(p.Value).Uint64()
}

func rate(a, b uint64, dt float64) float64 {
	if b < a {
		return 0 // compteur remis à zéro
	}
	return float64(b-a) * 8 / dt
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return strings.TrimSpace(s)
}

func round(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

func bps(v float64) string {
	switch {
	case v >= 1e9:
		return i18n.Decimal(fmt.Sprintf("%.1f", v/1e9)) + " Gb/s"
	case v >= 1e6:
		return fmt.Sprintf("%.0f Mb/s", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.0f kb/s", v/1e3)
	}
	return fmt.Sprintf("%.0f b/s", v)
}

func since(s int64) string {
	d := time.Duration(s) * time.Second
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()/24), i18n.Unit("j"))
	case d >= time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}

func explain(err error) string {
	m := err.Error()
	if strings.Contains(m, "timeout") || strings.Contains(m, "request timeout") {
		return i18n.T("pas de réponse (SNMP désactivé sur l'équipement, mauvaise communauté ou pare-feu)")
	}
	if strings.Contains(strings.ToLower(m), "authentication") || strings.Contains(m, "unknown user") {
		return i18n.T("identifiants SNMPv3 refusés")
	}
	return m
}
