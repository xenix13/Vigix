package federation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Member est un agent connu du hub.
type Member struct {
	ID          string    `json:"id"`
	Host        string    `json:"host"`
	Site        string    `json:"site,omitempty"`
	URL         string    `json:"url"` // https://ip:port
	Fingerprint string    `json:"fingerprint"`
	Token       string    `json:"token"`
	Accepted    bool      `json:"accepted"`
	Requested   time.Time `json:"requested"`
	LastSeen    time.Time `json:"last_seen,omitempty"`
	LastError   string    `json:"last_error,omitempty"`
}

// JoinRequest est envoyée par un agent qui veut rejoindre le hub.
type JoinRequest struct {
	ID          string `json:"id"`
	Host        string `json:"host"`
	Site        string `json:"site,omitempty"`
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint"`
	Token       string `json:"token"`
}

// Hub garde la liste des agents (hub.json) et les interroge.
type Hub struct {
	ID   string
	path string

	mu      sync.Mutex
	members map[string]*Member
	limit   func() int // agents interrogés au plus (0 : illimité), selon l'offre
}

// SetLimit fixe le nombre d'agents que le hub interroge (offre gratuite : hôtes limités).
func (h *Hub) SetLimit(f func() int) {
	h.mu.Lock()
	h.limit = f
	h.mu.Unlock()
}

// LockedMessage : agent validé mais hors de l'offre en vigueur.
const LockedMessage = "Hors offre : ce site a atteint son nombre d'agents. Ajoute des agents à l'abonnement, ou attribue-en plus à ce site depuis l'appli."

const maxPending = 50

// OpenHub charge hub.json depuis dir.
func OpenHub(dir, id string) *Hub {
	h := &Hub{ID: id, path: filepath.Join(dir, "hub.json"), members: map[string]*Member{}}
	if b, err := os.ReadFile(h.path); err == nil {
		var list []*Member
		if json.Unmarshal(b, &list) == nil {
			for _, m := range list {
				h.members[m.ID] = m
			}
		}
	}
	return h
}

func (h *Hub) save() error {
	if h.path == "" { // hub de relève, en mémoire
		return nil
	}
	list := h.listLocked()
	b, _ := json.MarshalIndent(list, "", "  ")
	tmp := h.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil { // contient les jetons des agents
		return err
	}
	return os.Rename(tmp, h.path)
}

func (h *Hub) listLocked() []*Member {
	list := make([]*Member, 0, len(h.members))
	for _, m := range h.members {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Host < list[j].Host })
	return list
}

// List renvoie une copie des agents, sans leurs jetons.
func (h *Hub) List() []Member {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []Member
	for _, m := range h.listLocked() {
		c := *m
		c.Token = ""
		out = append(out, c)
	}
	return out
}

// Join enregistre une demande d'adhésion, en attente de validation.
// Un agent déjà accepté qui renvoie la même identité reste accepté ;
// si son certificat ou son jeton changent, il repasse en attente.
// pending est vrai quand la demande attend une validation nouvelle.
func (h *Hub) Join(r JoinRequest) (pending bool, err error) {
	if len(r.ID) < 8 || !strings.HasPrefix(r.URL, "https://") || len(r.Fingerprint) != 95 || len(r.Token) < 24 {
		return false, errors.New(i18n.T("demande d'adhésion invalide"))
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if m, ok := h.members[r.ID]; ok {
		same := m.Fingerprint == r.Fingerprint && m.Token == r.Token
		m.URL, m.Host, m.Site = r.URL, r.Host, r.Site
		if !same {
			m.Fingerprint, m.Token, m.Accepted, m.Requested = r.Fingerprint, r.Token, false, time.Now()
		}
		return !same, h.save()
	}
	waiting := 0
	for _, m := range h.members {
		if !m.Accepted {
			waiting++
		}
	}
	if waiting >= maxPending {
		return false, errors.New(i18n.T("trop de demandes en attente"))
	}
	h.members[r.ID] = &Member{ID: r.ID, Host: r.Host, Site: r.Site, URL: r.URL,
		Fingerprint: r.Fingerprint, Token: r.Token, Requested: time.Now()}
	return true, h.save()
}

// find accepte un identifiant complet, un début d'identifiant ou un nom d'hôte.
func (h *Hub) find(key string) (*Member, error) {
	var found []*Member
	for _, m := range h.members {
		if m.ID == key || m.Host == key || (len(key) >= 4 && strings.HasPrefix(m.ID, key)) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf(i18n.T("aucun agent %q"), key)
	case 1:
		return found[0], nil
	default:
		return nil, fmt.Errorf(i18n.T("%q désigne plusieurs agents : précise l'identifiant"), key)
	}
}

// Accept valide un agent : le hub commencera à l'interroger.
func (h *Hub) Accept(key string) (Member, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.find(key)
	if err != nil {
		return Member{}, err
	}
	m.Accepted = true
	return *m, h.save()
}

// Remove refuse une demande ou retire un agent.
func (h *Hub) Remove(key string) (Member, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.find(key)
	if err != nil {
		return Member{}, err
	}
	delete(h.members, m.ID)
	return *m, h.save()
}

// Poll interroge tous les agents acceptés et renvoie leurs résultats, préfixés
// par leur nom, plus un résultat par agent indiquant s'il répond.
func (h *Hub) Poll(ctx context.Context) []check.Result {
	h.mu.Lock()
	var accepted []Member
	for _, m := range h.members {
		if m.Accepted {
			accepted = append(accepted, *m)
		}
	}
	limit := -1 // illimité
	if h.limit != nil {
		limit = h.limit()
	}
	h.mu.Unlock()
	// Au-delà de l'offre : les premiers validés restent surveillés, les suivants non.
	var locked []Member
	if limit >= 0 && len(accepted) > limit {
		sort.Slice(accepted, func(i, j int) bool {
			if !accepted[i].Requested.Equal(accepted[j].Requested) {
				return accepted[i].Requested.Before(accepted[j].Requested)
			}
			return accepted[i].ID < accepted[j].ID
		})
		accepted, locked = accepted[:limit], accepted[limit:]
	}

	type res struct {
		id      string
		results []check.Result
		err     error
	}
	ch := make(chan res, len(accepted))
	for _, m := range accepted {
		go func(m Member) {
			r, err := h.fetch(ctx, m)
			ch <- res{m.ID, r, err}
		}(m)
	}

	now := time.Now()
	var out []check.Result
	for range accepted {
		r := <-ch
		h.mu.Lock()
		m := h.members[r.id]
		if m == nil {
			h.mu.Unlock()
			continue
		}
		status := check.Result{Check: "agent", Target: "agent " + m.Host, Time: now,
			Labels: map[string]string{"agent": m.Host, "agent_id": m.ID}}
		if r.err != nil {
			m.LastError = r.err.Error()
			status.Status, status.Message = check.Critical, i18n.T("Agent injoignable : ")+r.err.Error()
		} else {
			m.LastSeen, m.LastError = now, ""
			status.Status, status.Message = check.OK, fmt.Sprintf(i18n.T("Agent joignable (%d mesures)"), len(r.results))
			for _, x := range r.results {
				if x.Check == "agent" { // liaisons vues par un agent qui assurait la relève : sans objet ici
					continue
				}
				x.Target = "[" + m.Host + "] " + x.Target
				if x.Labels == nil {
					x.Labels = map[string]string{}
				}
				x.Labels["agent"] = m.Host
				out = append(out, x)
			}
		}
		h.mu.Unlock()
		out = append(out, status)
	}
	for _, m := range locked {
		out = append(out, check.Result{Check: "agent", Target: "agent " + m.Host, Time: now, Status: check.Unknown,
			Message: i18n.T(LockedMessage),
			Labels:  map[string]string{"agent": m.Host, "agent_id": m.ID, "locked": "true", check.LabelNoAlert: "true"}})
	}
	return out
}

// HeaderHub signale à un agent qu'il est interrogé par son hub :
// il cesse alors d'envoyer ses propres alertes, le hub s'en charge.
const HeaderHub = "X-Vigix-Hub"

// fetch lit /api/status d'un agent en vérifiant l'empreinte de son certificat.
func (h *Hub) fetch(ctx context.Context, m Member) ([]check.Result, error) {
	client := PinnedClient(m.Fingerprint, 10*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL+"/api/status", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.Token)
	req.Header.Set(HeaderHub, h.ID)
	resp, err := client.Do(req)
	if err != nil {
		if strings.Contains(err.Error(), "empreinte") {
			return nil, errors.New(i18n.T("certificat de l'agent différent de celui validé : retire-le puis valide-le à nouveau"))
		}
		return nil, errors.New(i18n.T("pas de réponse"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Results []check.Result `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body); err != nil {
		return nil, err
	}
	return body.Results, nil
}

// PinnedClient fait confiance à un seul certificat, identifié par son empreinte.
func PinnedClient(fingerprint string, timeout time.Duration) *http.Client {
	want := strings.ToUpper(strings.ReplaceAll(fingerprint, ":", ""))
	return &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // remplacé par la vérification de l'empreinte ci-dessous
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New(i18n.T("aucun certificat"))
			}
			sum := sha256.Sum256(raw[0])
			if strings.ToUpper(hex.EncodeToString(sum[:])) != want {
				return errors.New(i18n.T("empreinte du certificat inattendue"))
			}
			return nil
		},
	}}}
}

// Accepted renvoie les agents validés, avec leurs jetons (usage interne : pile).
func (h *Hub) Accepted() []Member {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []Member
	for _, m := range h.listLocked() {
		if m.Accepted {
			out = append(out, *m)
		}
	}
	return out
}

// NewStatic crée un hub en mémoire, sans fichier, pour l'agent qui prend le
// relais du maître : il interroge les agents de la pile déjà validés.
func NewStatic(id string, members []Member) *Hub {
	h := &Hub{ID: id, members: map[string]*Member{}}
	for _, m := range members {
		m.Accepted = true
		h.members[m.ID] = &m
	}
	return h
}

// LocalIPToward renvoie l'adresse IP locale utilisée pour joindre url.
func LocalIPToward(url string) string { return localIPToward(url) }

// GetJSON interroge un agent du site (empreinte vérifiée) et décode sa réponse.
func (h *Hub) GetJSON(ctx context.Context, m Member, path string, out any) error {
	return h.sendJSON(ctx, m, http.MethodGet, path, nil, out)
}

// PutJSON transmet un réglage à un agent (ex. envoi des journaux vers un serveur syslog).
func (h *Hub) PutJSON(ctx context.Context, m Member, path string, body, out any) error {
	return h.sendJSON(ctx, m, http.MethodPut, path, body, out)
}

func (h *Hub) sendJSON(ctx context.Context, m Member, method, path string, body, out any) error {
	client := PinnedClient(m.Fingerprint, 20*time.Second)
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.URL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+m.Token)
	req.Header.Set(HeaderHub, h.ID)
	resp, err := client.Do(req)
	if err != nil {
		return errors.New(i18n.T("pas de réponse"))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errors.New(i18n.T("agent trop ancien (mets-le à jour)"))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}
