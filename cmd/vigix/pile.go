package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/license"
	"github.com/xenix13/vigix/internal/protect"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/checks/targets"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/history"
	"github.com/xenix13/vigix/internal/stack"
)

// pile fait fonctionner l'agent dans la pile du site, comme un stack de
// switchs : le hub configuré est maître de préférence ; les autres agents
// reçoivent une copie de son état et le mieux classé prend le relais s'il
// tombe. Sans autre agent, l'agent fonctionne seul comme avant.
type pile struct {
	cfg      *config.Config
	cfgPath  string
	id, fp   string
	port     int
	store    *api.Store
	hist     *history.Store
	tracker  *alert.Tracker
	file     *stack.File
	elect    *stack.Election
	ownHub   *federation.Hub // hub configuré (nil sur un membre)
	ownAlert alert.Multi
	ownMuted *muteSet
	uplinks  func() map[string]string
	remote   *remote
	prioPath string
	lic      *license.Store
	protect  *protect.Protect // surveillance du réseau : active sur le maître seulement

	mu         sync.Mutex
	master     bool
	masterID   string
	yieldUntil time.Time
	pollHub    *federation.Hub // hub en service ; nil en attente
	notifier   alert.Multi
	muted      *muteSet
	extra      []check.Check // cibles du maître surveillées pendant la relève
	pushed     map[string]pushMark
	returned   bool // retour après une relève déjà annoncé
	prios      map[string]int
}

type pushMark struct {
	sum  [32]byte
	at   time.Time
	hist int64 // historique copié jusqu'à
}

const (
	probeEvery = 10 * time.Second
	pushEvery  = time.Minute
)

func newPile(cfg *config.Config, cfgPath, id, fp string, store *api.Store, hist *history.Store,
	tracker *alert.Tracker, ownHub *federation.Hub, notifier alert.Multi, muted *muteSet,
	uplinks func() map[string]string, lic *license.Store) *pile {
	dir := filepath.Dir(cfgPath)
	_, portStr, _ := net.SplitHostPort(cfg.API.Listen)
	port, _ := strconv.Atoi(portStr)
	p := &pile{cfg: cfg, cfgPath: cfgPath, id: id, fp: fp, port: port, store: store, hist: hist,
		tracker: tracker, file: stack.OpenFile(dir), elect: stack.NewElection(id), ownHub: ownHub,
		ownAlert: notifier, ownMuted: muted, uplinks: uplinks, prioPath: filepath.Join(dir, "stack-priorities.json"), lic: lic,
		notifier: notifier, muted: muted, pushed: map[string]pushMark{}, prios: map[string]int{}}
	if b, err := os.ReadFile(p.prioPath); err == nil {
		_ = json.Unmarshal(b, &p.prios)
	}
	if ownHub != nil { // le hub configuré démarre maître
		p.master, p.masterID, p.pollHub = true, id, ownHub
	}
	return p
}

// Current renvoie ce que le cycle de collecte doit utiliser maintenant.
func (p *pile) Current() (hub *federation.Hub, notifier alert.Multi, muted *muteSet, extra []check.Check) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pollHub, p.notifier, p.muted, p.extra
}

// promoted : membre qui a pris le relais du maître.
func (p *pile) promoted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.master && p.ownHub == nil
}

// token est le jeton de l'appli, accepté par tous les agents de la pile.
func (p *pile) token() string {
	if p.ownHub != nil {
		return p.cfg.API.Token
	}
	if st := p.file.Get(); st != nil {
		return st.Token
	}
	return ""
}

func (p *pile) priority(id string, hub bool) int {
	if v, ok := p.prios[id]; ok {
		return v
	}
	if hub {
		return stack.PriorityHub
	}
	return stack.PriorityMember
}

// peers : la pile vue par cet agent (le hub la construit, un membre la reçoit).
func (p *pile) peers() []stack.Peer {
	if p.ownHub == nil {
		if st := p.file.Get(); st != nil {
			return st.Peers
		}
		return nil
	}
	members := p.ownHub.Accepted()
	if len(members) == 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	self := stack.Peer{ID: p.id, Host: api.Hostname(), Fingerprint: p.fp, Token: p.cfg.API.Token,
		Priority: p.priority(p.id, true),
		URL:      "https://" + net.JoinHostPort(federation.LocalIPToward(members[0].URL), strconv.Itoa(p.port))}
	out := []stack.Peer{self}
	for _, m := range members {
		out = append(out, stack.Peer{ID: m.ID, Host: m.Host, URL: m.URL, Fingerprint: m.Fingerprint,
			Token: m.Token, Priority: p.priority(m.ID, false), Joined: m.Requested})
	}
	return out
}

func (p *pile) preempt() bool {
	if p.ownHub != nil {
		return !p.cfg.Stack.NoPreempt
	}
	if st := p.file.Get(); st != nil {
		return st.Preempt
	}
	return true
}

// Run surveille la pile et change de rôle quand il le faut.
func (p *pile) Run(ctx context.Context) {
	t := time.NewTicker(probeEvery)
	defer t.Stop()
	for {
		p.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (p *pile) tick(ctx context.Context) {
	peers := p.peers()
	if len(peers) < 2 { // seul : le hub reste maître, un membre attend son hub
		return
	}
	if !p.lic.Status(time.Now()).Has("stack") { // pile non incluse : pas de relève
		if p.ownHub != nil {
			p.setRole(ctx, true, p.id, peers)
		} else {
			p.setRole(ctx, false, p.masterID, peers)
		}
		return
	}
	tok := p.token()
	var wg sync.WaitGroup
	for _, peer := range peers {
		if peer.ID == p.id {
			continue
		}
		wg.Add(1)
		go func(peer stack.Peer) {
			defer wg.Done()
			st, err := stack.Probe(ctx, peer, tok)
			p.elect.Observe(peer.ID, st, err)
		}(peer)
	}
	wg.Wait()
	p.mu.Lock()
	yielding := time.Now().Before(p.yieldUntil)
	p.mu.Unlock()
	m := p.elect.Master(peers, p.preempt(), yielding)
	p.setRole(ctx, m == p.id, m, peers)
	if p.ownHub != nil && m == p.id {
		p.announceReturn(peers)
	}
}

// announceReturn : le hub redémarré trouve un membre qui assurait la relève.
func (p *pile) announceReturn(peers []stack.Peer) {
	relay := ""
	for _, x := range peers {
		if st, ok := p.elect.Seen(x.ID); ok && x.ID != p.id && st.Master && p.elect.Alive(x.ID) {
			relay = x.Host
		}
	}
	p.mu.Lock()
	if relay == "" || p.returned {
		p.returned = p.returned && relay != ""
		p.mu.Unlock()
		return
	}
	p.returned = true
	notifier := p.notifier
	p.mu.Unlock()
	self := api.Hostname()
	n := alert.Notification{Site: p.cfg.Site, Target: "pile", Status: check.OK, Recovery: true,
		Title:   "✅ " + self + i18n.T(" est de nouveau maître"),
		Message: self + i18n.T(" est de retour et reprend la main sur la pile (relève assurée par ") + relay + ")."}
	if p.cfg.Site != "" {
		n.Title = "[" + p.cfg.Site + "] " + n.Title
	}
	log.Printf(i18n.T("pile : %s"), n.Message)
	go notifier.Notify(context.Background(), n)
}

func hostOf(peers []stack.Peer, id string) string {
	for _, x := range peers {
		if x.ID == id {
			return x.Host
		}
	}
	return id
}

// setRole bascule l'agent maître ou en attente.
func (p *pile) setRole(ctx context.Context, master bool, masterID string, peers []stack.Peer) {
	p.mu.Lock()
	was, prev := p.master, p.masterID
	p.masterID = masterID
	if was == master {
		p.mu.Unlock()
		return
	}
	p.master = master
	self := api.Hostname()
	var announce *alert.Notification
	site := p.cfg.Site
	switch {
	case master && p.ownHub != nil: // le hub configuré reprend la main
		p.pollHub, p.notifier, p.muted, p.extra = p.ownHub, p.ownAlert, p.ownMuted, nil
		p.remote.Start(p.cfg.AppPush)
		log.Printf(i18n.T("pile : %s reprend son rôle de maître"), self)
		announce = &alert.Notification{Title: "✅ " + self + i18n.T(" est de nouveau maître"),
			Message: self + i18n.T(" a repris la main sur la pile. Les alertes et l'accès distant repassent par lui."),
			Status:  check.OK, Recovery: true}
	case master: // relève : ce membre prend le relais
		st := p.file.Get()
		if st == nil {
			p.master = false
			p.mu.Unlock()
			return
		}
		site = st.Site
		var members []federation.Member
		for _, x := range st.Peers {
			if x.ID != p.id {
				members = append(members, federation.Member{ID: x.ID, Host: x.Host, URL: x.URL,
					Fingerprint: x.Fingerprint, Token: x.Token, Requested: x.Joined})
			}
		}
		p.pollHub = federation.NewStatic(p.id, members)
		p.pollHub.SetLimit(func() int { return memberLimit(p.lic) })
		p.notifier = alert.FromConfig(st.Config())
		// les éléments de cet agent étaient préfixés « [hôte] » chez le maître
		var keys []string
		for _, k := range st.Muted {
			keys = append(keys, strings.Replace(k, "|["+self+"] ", "|", 1))
		}
		p.muted = newMuteSet(keys)
		p.extra = nil
		if len(st.Targets) > 0 {
			p.extra = []check.Check{targets.New(st.Targets)}
		}
		p.tracker.Site = st.Site
		p.remote.Start(st.AppPush)
		old := hostOf(peers, prev)
		if p.elect.Alive(prev) { // bascule demandée : l'ancien maître répond toujours
			log.Printf(i18n.T("pile : bascule demandée, %s prend la main à la place de %s"), self, old)
			announce = &alert.Notification{Title: i18n.T("🔁 Bascule : ") + self + i18n.T(" est maître"),
				Message: old + i18n.T(" a cédé sa place (bascule demandée depuis l'appli). Il la reprendra dans 10 minutes."),
				Status:  check.OK, Recovery: true}
		} else {
			log.Printf(i18n.T("pile : %s ne répond plus, %s prend le relais"), old, self)
			announce = &alert.Notification{Title: "🔁 " + self + i18n.T(" a pris le relais"),
				Message: i18n.T("Le maître ") + old + i18n.T(" ne répond plus. Les alertes, l'appli et l'accès distant passent par ") +
					self + i18n.T(" jusqu'à son retour."), Status: check.Warning}
		}
	default: // en attente
		p.pollHub, p.notifier, p.muted, p.extra = nil, p.ownAlert, p.ownMuted, nil
		p.tracker.Site = p.cfg.Site
		if p.ownHub != nil {
			p.remote.Stop() // un seul agent répond sur le canal de la pile
		} else {
			p.remote.Start(p.cfg.AppPush) // canal propre au membre (s'il a été appairé seul)
		}
		log.Printf(i18n.T("pile : %s est maître, %s passe en attente"), hostOf(peers, masterID), self)
	}
	notifier := p.notifier
	p.mu.Unlock()
	if announce != nil {
		announce.Site, announce.Target = site, "pile"
		if site != "" {
			announce.Title = "[" + site + "] " + announce.Title
		}
		go func() {
			if err := notifier.Notify(context.Background(), *announce); err != nil {
				log.Printf(i18n.T("pile : notification impossible : %v"), err)
			}
		}()
	}
	_ = ctx
}

// state construit l'état que le hub copie sur les agents en attente.
func (p *pile) state(peers []stack.Peer) *stack.State {
	c := p.cfg
	return &stack.State{Version: time.Now().UnixNano(), MasterID: p.id, Preempt: !c.Stack.NoPreempt,
		Site: c.Site, Token: c.API.Token, AppPush: c.AppPush, Ntfy: c.Ntfy, Email: c.Email,
		Telegram: c.Telegram, Webhooks: c.Webhooks, AlertAfter: c.AlertAfter,
		Targets: c.Targets, Muted: p.ownMuted.list(), Uplinks: p.uplinks(), Peers: peers, License: p.lic.Token(),
		LicenseRefresh: p.lic.RefreshInfo(), Protect: p.protectState()}
}

func (p *pile) protectState() []byte {
	if p.protect == nil {
		return nil
	}
	return p.protect.Export()
}

// Push copie l'état sur les agents en attente (hub maître seulement) :
// dès qu'il change, et au moins chaque minute avec les nouveaux points d'historique.
func (p *pile) Push(ctx context.Context) {
	if p.ownHub == nil {
		return
	}
	p.mu.Lock()
	master := p.master
	p.mu.Unlock()
	peers := p.peers()
	if !master || len(peers) < 2 || !p.lic.Status(time.Now()).Has("stack") {
		return
	}
	base := p.state(peers)
	b, _ := json.Marshal(struct {
		*stack.State
		Version int64 `json:"version,omitempty"`
	}{base, 0})
	sum := sha256.Sum256(b)
	for _, peer := range peers[1:] {
		if !p.elect.Alive(peer.ID) {
			continue
		}
		p.mu.Lock()
		mark := p.pushed[peer.ID]
		p.mu.Unlock()
		if mark.sum == sum && time.Since(mark.at) < pushEvery {
			continue
		}
		st := *base
		st.History = p.hist.Export(mark.hist)
		go func(peer stack.Peer, st stack.State) {
			now := time.Now()
			if err := stack.Push(ctx, peer, &st); err != nil {
				log.Printf(i18n.T("pile : copie vers %s impossible : %v"), peer.Host, err)
				return
			}
			p.mu.Lock()
			p.pushed[peer.ID] = pushMark{sum: sum, at: now, hist: now.Add(-2 * time.Minute).Unix()}
			p.mu.Unlock()
		}(peer, st)
	}
}

// ---- api.Stack ----

func (p *pile) Status() stack.Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	var v int64
	if st := p.file.Get(); st != nil {
		v = st.Version
	}
	return stack.Status{ID: p.id, Host: api.Hostname(), Master: p.master,
		Yielding: time.Now().Before(p.yieldUntil), Version: v}
}

// View : la pile pour l'appli (sans jetons).
func (p *pile) View() any {
	type member struct {
		ID          string `json:"id"`
		Host        string `json:"host"`
		URL         string `json:"url"`
		Fingerprint string `json:"fingerprint"`
		Priority    int    `json:"priority"`
		Role        string `json:"role"` // master | standby | offline
		Self        bool   `json:"self"`
	}
	peers := p.peers()
	p.mu.Lock()
	masterID, isMaster := p.masterID, p.master
	p.mu.Unlock()
	if len(peers) == 0 {
		peers = []stack.Peer{{ID: p.id, Host: api.Hostname(), Fingerprint: p.fp, Priority: p.priority(p.id, p.ownHub != nil)}}
		masterID = p.id
	}
	var out []member
	for _, x := range peers {
		role := "standby"
		switch {
		case x.ID == masterID || (x.ID == p.id && isMaster):
			role = "master"
		case !p.elect.Alive(x.ID):
			role = "offline"
		}
		out = append(out, member{x.ID, x.Host, x.URL, x.Fingerprint, x.Priority, role, x.ID == p.id})
	}
	return map[string]any{"master": masterID, "self": p.id, "preempt": p.preempt(),
		"editable": p.ownHub != nil && isMaster, "members": out}
}

// Sync reçoit l'état copié par le maître.
func (p *pile) Sync(st *stack.State) error {
	if p.ownHub != nil {
		return errors.New(i18n.T("cet agent est le hub configuré du site"))
	}
	if len(st.Token) < 24 || len(st.Peers) < 2 {
		return errors.New(i18n.T("état de pile incomplet"))
	}
	if _, ok := st.Peer(p.id); !ok {
		return errors.New(i18n.T("cet agent ne fait pas partie de la pile reçue"))
	}
	// Historique du maître : ses propres séries sont rangées sous son nom, comme
	// le ferait un hub ; celles de cet agent sont déjà ici.
	master, _ := st.Peer(st.MasterID)
	self := api.Hostname()
	var keep []history.Series
	for _, s := range st.History {
		switch s.Agent {
		case self:
			continue
		case "":
			s.Agent, s.Target = master.Host, "["+master.Host+"] "+s.Target
		}
		keep = append(keep, s)
	}
	p.hist.Import(keep)
	if st.License != "" {
		if _, err := p.lic.Set(st.License); err != nil {
			log.Printf(i18n.T("pile : licence reçue du maître refusée : %v"), err)
		}
	}
	if r := st.LicenseRefresh; r.Key != "" && r != p.lic.RefreshInfo() {
		if err := p.lic.SetRefresh(r); err != nil {
			log.Printf(i18n.T("pile : renouvellement de licence reçu du maître refusé : %v"), err)
		}
	}
	if p.protect != nil && len(st.Protect) > 0 {
		if err := p.protect.Import(st.Protect); err != nil {
			log.Printf(i18n.T("pile : état de surveillance du réseau reçu illisible : %v"), err)
		}
	}
	return p.file.Put(st)
}

// Switchover : le maître cède sa place pendant 10 minutes (test de bascule).
func (p *pile) Switchover() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.master {
		return errors.New(i18n.T("seul le maître peut céder sa place"))
	}
	p.yieldUntil = time.Now().Add(10 * time.Minute)
	log.Printf(i18n.T("pile : bascule demandée, %s cède sa place pour 10 minutes"), api.Hostname())
	return nil
}

// SetPriority règle la priorité d'un agent (sur le hub configuré, quand il est maître).
func (p *pile) SetPriority(id string, priority int) error {
	if p.ownHub == nil || !p.isMaster() {
		return errors.New(i18n.T("les priorités se règlent sur le hub du site, quand il est maître"))
	}
	if priority < 1 || priority > 255 {
		return errors.New(i18n.T("priorité entre 1 et 255"))
	}
	known := id == p.id
	for _, m := range p.ownHub.Accepted() {
		known = known || m.ID == id
	}
	if !known {
		return errors.New(i18n.T("agent inconnu dans la pile"))
	}
	p.mu.Lock()
	p.prios[id] = priority
	b, _ := json.MarshalIndent(maps.Clone(p.prios), "", "  ")
	p.mu.Unlock()
	return os.WriteFile(p.prioPath, b, 0o600)
}

func (p *pile) isMaster() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.master
}

// readOnly : pendant la relève, la configuration du maître ne se modifie pas.
func (p *pile) readOnly() error {
	if p.promoted() {
		return errors.New(i18n.T("relève en cours : les réglages se modifient quand le maître est de retour"))
	}
	return nil
}

// relayUplinks : liens « branché sur » du maître pendant la relève.
func (p *pile) relayUplinks(own func() map[string]string) func() map[string]string {
	return func() map[string]string {
		if p.promoted() {
			if st := p.file.Get(); st != nil {
				return st.Uplinks
			}
		}
		return own()
	}
}
