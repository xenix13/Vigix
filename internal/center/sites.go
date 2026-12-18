package center

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// Limites appliquées à tout ce qui vient d'un hub : une réponse trop grosse, trop lente ou
// trop longue est refusée ou tronquée, jamais interprétée.
const (
	maxBody     = 8 << 20 // octets par réponse
	maxResults  = 5000    // éléments par site
	maxText     = 1024    // caractères par texte affiché
	hubTimeout  = 10 * time.Second
	pollEvery   = 30 * time.Second
	syncEvery   = 5 * time.Minute
	maxProblems = 25
)

// SiteView : ce que l'interface affiche d'un site (textes déjà nettoyés).
type SiteView struct {
	ID       string
	Name     string
	Host     string
	State    string // ok, warning, critical, unknown, error
	OK       int
	Warn     int
	Crit     int
	Unknown  int
	Problems []Problem
	Seen     time.Time // dernière réponse du hub
	Error    string
	Revoked  bool // accès retiré par le site : Center ne se réenrôle pas seul
}

// Problem : un élément qui n'est pas au vert.
type Problem struct {
	Status, Target, Message string
}

// Center suit les sites du compte.
type Center struct {
	store *Store
	label string
	now   func() time.Time

	mu    sync.Mutex
	state *State
	views map[string]*SiteView
	fail  map[string]bool // jeton révoqué par le site
}

// New prépare Center ; label = son nom, inscrit sur chaque hub (« Vigix Center srv-noc »).
func New(store *Store, label string) (*Center, error) {
	st, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &Center{store: store, label: label, now: time.Now, state: st, views: map[string]*SiteView{}, fail: map[string]bool{}}, nil
}

// Views : les sites, du pire état au meilleur, puis par nom.
func (c *Center) Views() []SiteView {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]SiteView, 0, len(c.state.Sites))
	for id, e := range c.state.Sites {
		v := SiteView{ID: id, Name: e.Name, State: "unknown"}
		if cur := c.views[id]; cur != nil {
			v = *cur
			v.Name = e.Name
		}
		out = append(out, v)
	}
	rank := map[string]int{"error": 0, "critical": 1, "warning": 2, "unknown": 3, "ok": 4}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].State] != rank[out[j].State] {
			return rank[out[i].State] < rank[out[j].State]
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// SetAccount relie Center à un compte (nil : délie), et l'enregistre.
func (c *Center) SetAccount(a *Account) error {
	c.mu.Lock()
	c.state.Account = a
	if a == nil {
		c.state.Sites = map[string]*Entry{}
		c.views = map[string]*SiteView{}
	}
	st := *c.state
	c.mu.Unlock()
	return c.store.Save(&st)
}

// SetLanguage : langue de Center (fr ou en), enregistrée.
func (c *Center) SetLanguage(l string) error {
	c.mu.Lock()
	c.state.Language = i18n.Normalize(l)
	st := *c.state
	c.mu.Unlock()
	i18n.Set(st.Language)
	return c.store.Save(&st)
}

// Language : langue enregistrée de Center ("" : non réglée).
func (c *Center) Language() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Language
}

// Account : le compte relié, s'il y en a un.
func (c *Center) Account() *Account {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Account
}

// Run : synchronise le compte toutes les 5 minutes et interroge les sites toutes les 30 s.
func (c *Center) Run(ctx context.Context) {
	c.Sync(ctx)
	c.PollAll(ctx)
	poll := time.NewTicker(pollEvery)
	sync := time.NewTicker(syncEvery)
	defer poll.Stop()
	defer sync.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sync.C:
			c.Sync(ctx)
		case <-poll.C:
			c.PollAll(ctx)
		}
	}
}

// Sync relit les sites du compte : un site nouveau est enrôlé (jeton propre à Center), un
// site retiré du compte n'est plus suivi.
func (c *Center) Sync(ctx context.Context) {
	acc := c.Account()
	if acc == nil {
		return
	}
	sites, err := acc.Sites(ctx)
	if err != nil {
		log.Printf(i18n.T("Center : lecture des sites du compte impossible : %v"), err)
		return
	}
	keep := map[string]bool{}
	for _, s := range sites {
		keep[s.ID] = true
		c.mu.Lock()
		e := c.state.Sites[s.ID]
		c.mu.Unlock()
		if e == nil {
			e = &Entry{ID: s.ID}
		}
		e.Name = clean(s.Name, 120)
		e.Addrs = siteAddrs(s)
		if e.CenterToken == "" {
			// Seulement pour un site jamais enrôlé : un accès retiré par le site n'est pas repris seul.
			tok, err := enroll(ctx, e, s.Token, c.label)
			if err != nil {
				log.Printf(i18n.T("Center : enrôlement sur %s impossible : %v"), e.Name, err)
				c.setError(s.ID, err.Error())
			} else {
				e.CenterToken = tok
				log.Printf(i18n.T("Center : %s suivi (jeton propre à Center, droits limités)"), e.Name)
			}
		}
		c.mu.Lock()
		c.state.Sites[s.ID] = e
		c.mu.Unlock()
	}
	c.mu.Lock()
	for id := range c.state.Sites {
		if !keep[id] {
			delete(c.state.Sites, id)
			delete(c.views, id)
		}
	}
	st := *c.state
	c.mu.Unlock()
	if err := c.store.Save(&st); err != nil {
		log.Printf(i18n.T("Center : enregistrement de l'état impossible : %v"), err)
	}
}

// siteAddrs : adresse principale et de secours (certificat du hub), puis celles des agents
// de la pile (chacun son certificat). Seulement du HTTPS, certificat toujours épinglé.
func siteAddrs(s VaultSite) []Addr {
	var out []Addr
	seen := map[string]bool{}
	add := func(u, fp string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		fp = strings.ReplaceAll(fp, ":", "")
		if strings.HasPrefix(u, "https://") && len(fp) == 64 && !seen[u] && len(out) < 16 {
			seen[u] = true
			out = append(out, Addr{URL: u, Fingerprint: strings.ToLower(fp)})
		}
	}
	add(s.URL, s.Fingerprint)
	for _, u := range s.AltURLs {
		add(u, s.Fingerprint)
	}
	for i, u := range s.StackURLs {
		if i < len(s.StackFPs) {
			add(u, s.StackFPs[i])
		}
	}
	return out
}

// enroll demande au hub un jeton propre à Center, avec le jeton complet du site (gardé en
// mémoire le temps de cet appel seulement).
func enroll(ctx context.Context, e *Entry, siteToken, label string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := hubCall(ctx, e, siteToken, http.MethodPost, "/api/center/enroll", map[string]string{"label": label}, &out)
	if err != nil {
		return "", err
	}
	if len(out.Token) < 32 || len(out.Token) > 128 {
		return "", errors.New(i18n.T("réponse du hub invalide"))
	}
	return out.Token, nil
}

// errRevoked : le hub refuse le jeton de Center (accès retiré sur le site).
var errRevoked = errors.New("revoked")

// hubCall joint le hub par ses adresses, certificat épinglé, réponse bornée.
func hubCall(ctx context.Context, e *Entry, token, method, path string, body, out any) error {
	if len(e.Addrs) == 0 {
		return errors.New(i18n.T("aucune adresse du site utilisable"))
	}
	var last error
	for _, a := range e.Addrs {
		u, fp := a.URL, a.Fingerprint
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		cctx, cancel := context.WithTimeout(ctx, hubTimeout)
		req, err := http.NewRequestWithContext(cctx, method, u+path, rd)
		if err != nil {
			cancel()
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		client := federation.PinnedClient(fp, hubTimeout)
		// Jamais de redirection : un hub hostile ne doit pas envoyer Center ailleurs.
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			last = err
			continue
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		resp.Body.Close()
		cancel()
		switch {
		case rerr != nil:
			last = rerr
			continue
		case len(raw) > maxBody:
			return errors.New(i18n.T("réponse du hub trop grosse : ignorée"))
		case resp.StatusCode == http.StatusUnauthorized:
			return errRevoked
		case resp.StatusCode >= 300:
			var m struct {
				Error string `json:"error"`
			}
			json.Unmarshal(raw, &m)
			if m.Error == "" {
				m.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
			}
			return errors.New(clean(m.Error, 300))
		}
		if out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				return errors.New(i18n.T("réponse du hub illisible"))
			}
		}
		return nil
	}
	return fmt.Errorf(i18n.T("hub injoignable : %v"), last)
}

// PollAll interroge chaque site en parallèle ; une erreur, même un plantage, n'arrête que ce site.
func (c *Center) PollAll(ctx context.Context) {
	c.mu.Lock()
	entries := make([]Entry, 0, len(c.state.Sites))
	for _, e := range c.state.Sites {
		entries = append(entries, *e)
	}
	c.mu.Unlock()
	var wg sync.WaitGroup
	for _, e := range entries {
		wg.Add(1)
		go func(e Entry) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					c.setError(e.ID, i18n.T("erreur interne en lisant ce site"))
				}
			}()
			c.poll(ctx, e)
		}(e)
	}
	wg.Wait()
}

func (c *Center) poll(ctx context.Context, e Entry) {
	if e.CenterToken == "" {
		return
	}
	var st struct {
		Host    string `json:"host"`
		Results []struct {
			Check   string `json:"check"`
			Target  string `json:"target"`
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"results"`
	}
	err := hubCall(ctx, &e, e.CenterToken, http.MethodGet, "/api/status", nil, &st)
	if errors.Is(err, errRevoked) {
		c.mu.Lock()
		c.views[e.ID] = &SiteView{ID: e.ID, Name: e.Name, State: "error", Revoked: true,
			Error: i18n.T("accès retiré par le site (vigix hub revoke-center) : Center ne le reprend pas seul")}
		c.mu.Unlock()
		return
	}
	if err != nil {
		c.setError(e.ID, err.Error())
		return
	}
	v := &SiteView{ID: e.ID, Name: e.Name, Host: clean(st.Host, 120), Seen: c.now()}
	if len(st.Results) > maxResults {
		st.Results = st.Results[:maxResults]
	}
	for _, r := range st.Results {
		switch r.Status {
		case "ok":
			v.OK++
			continue
		case "warning":
			v.Warn++
		case "critical":
			v.Crit++
		default:
			v.Unknown++
			r.Status = "unknown"
		}
		if len(v.Problems) < maxProblems {
			v.Problems = append(v.Problems, Problem{Status: r.Status, Target: clean(i18n.Target(r.Target), 200), Message: clean(r.Message, maxText)})
		}
	}
	sort.SliceStable(v.Problems, func(i, j int) bool { return v.Problems[i].Status == "critical" && v.Problems[j].Status != "critical" })
	switch {
	case v.Crit > 0:
		v.State = "critical"
	case v.Warn > 0:
		v.State = "warning"
	case v.OK > 0:
		v.State = "ok"
	default:
		v.State = "unknown"
	}
	c.mu.Lock()
	c.views[e.ID] = v
	c.mu.Unlock()
}

func (c *Center) setError(id, msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.views[id]
	if v == nil {
		v = &SiteView{ID: id}
	}
	nv := *v
	nv.State, nv.Error = "error", clean(msg, 300)
	c.views[id] = &nv
}

// clean : texte venu d'un hub, ramené à du texte simple (UTF-8 valide, sans caractère de
// contrôle, longueur bornée). L'interface l'échappe encore à l'affichage.
func clean(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= max {
			b.WriteString("…")
			break
		}
		if unicode.IsControl(r) || r == '\u202e' || r == '\u202d' {
			r = ' '
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// Hostname : nom de la machine de Center.
func Hostname() string {
	h, _ := os.Hostname()
	return h
}
