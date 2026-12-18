// Package proxmox surveille un hôte ou un cluster Proxmox VE par son API REST,
// avec un jeton d'API en lecture seule (rôle PVEAuditor).
package proxmox

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/backups"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// Proxmox est le module de supervision Proxmox VE.
type Proxmox struct {
	cfg    config.Proxmox
	client *http.Client
}

func New(c config.Proxmox) *Proxmox {
	return &Proxmox{cfg: c, client: &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: c.InsecureTLS}},
	}}
}

func (p *Proxmox) Name() string { return "proxmox" }
func (p *Proxmox) Detect() bool { return p.cfg.URL != "" }

// get appelle /api2/json<path> et décode le champ « data ».
func (p *Proxmox) get(ctx context.Context, path string, out any) error {
	u := strings.TrimRight(p.cfg.URL, "/") + "/api2/json" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "PVEAPIToken="+p.cfg.TokenID+"="+p.cfg.TokenSecret)
	resp, err := p.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && strings.Contains(ue.Err.Error(), "certificate") {
			return errors.New(i18n.T("certificat Proxmox refusé : ajoute « insecure_tls: true » s'il est auto-signé"))
		}
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New(i18n.T("jeton refusé (401) : vérifie token_id et token_secret"))
	case resp.StatusCode >= 300:
		return fmt.Errorf("API Proxmox %s : HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(&struct{ Data any }{Data: out})
}

type node struct {
	Node   string  `json:"node"`
	Status string  `json:"status"` // online / offline
	CPU    float64 `json:"cpu"`
	Mem    float64 `json:"mem"`
	MaxMem float64 `json:"maxmem"`
	Uptime int64   `json:"uptime"`
}

type guest struct {
	VMID   json.Number `json:"vmid"`
	Name   string      `json:"name"`
	Status string      `json:"status"` // running / stopped / paused
	CPU    float64     `json:"cpu"`
	Mem    float64     `json:"mem"`
	MaxMem float64     `json:"maxmem"`
	Lock   string      `json:"lock"`
}

type storage struct {
	Storage string  `json:"storage"`
	Active  int     `json:"active"`
	Enabled *int    `json:"enabled"`
	Used    float64 `json:"used"`
	Total   float64 `json:"total"`
	Shared  int     `json:"shared"`
	Content string  `json:"content"` // « images,backup,iso »…
}

func (p *Proxmox) Run(ctx context.Context) ([]check.Result, error) {
	var nodes []node
	if err := p.get(ctx, "/nodes", &nodes); err != nil {
		return nil, err
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Node < nodes[j].Node })

	now := time.Now()
	var out []check.Result
	seenShared := map[string]bool{}
	for _, n := range nodes {
		res := check.Result{Check: p.Name(), Target: "nœud " + n.Node, Time: now,
			Labels: map[string]string{"node": n.Node, "kind": "node"}}
		if n.Status != "online" {
			res.Status, res.Message = check.Critical, i18n.T("Nœud hors ligne")
			out = append(out, res)
			continue // ses VM et stockages ne sont pas joignables
		}
		mem := pct(n.Mem, n.MaxMem)
		res.Status = check.Thresholds(mem, 90, 97)
		res.Value, res.Unit = round(n.CPU*100), "%"
		res.Message = fmt.Sprintf(i18n.T("En ligne depuis %s · CPU %.0f %% · RAM %.0f %%"), uptime(n.Uptime), n.CPU*100, mem)
		out = append(out, res)

		for _, kind := range []string{"qemu", "lxc"} {
			var guests []guest
			if err := p.get(ctx, "/nodes/"+n.Node+"/"+kind, &guests); err != nil {
				out = append(out, check.Result{Check: p.Name(), Target: kind + " " + n.Node, Status: check.Unknown, Message: err.Error(), Time: now})
				continue
			}
			for _, g := range guests {
				out = append(out, p.guestResult(ctx, n.Node, kind, g, now))
			}
		}

		var stores []storage
		if err := p.get(ctx, "/nodes/"+n.Node+"/storage", &stores); err == nil {
			for _, s := range stores {
				if s.Enabled != nil && *s.Enabled == 0 {
					continue
				}
				name := "stockage " + s.Storage
				if s.Shared == 1 { // stockage partagé : une seule fois pour le cluster
					if seenShared[s.Storage] {
						continue
					}
					seenShared[s.Storage] = true
				} else {
					name += " (" + n.Node + ")"
				}
				r := check.Result{Check: p.Name(), Target: name, Time: now,
					Labels: map[string]string{"node": n.Node, "kind": "storage"}}
				if s.Active != 1 {
					r.Status, r.Message = check.Critical, i18n.T("Stockage inactif")
				} else {
					used := pct(s.Used, s.Total)
					r.Status, r.Value, r.Unit = check.Thresholds(used, 85, 95), round(used), "%"
					r.Message = fmt.Sprintf(i18n.T("Rempli à %.0f %% (%s / %s)"), used, size(s.Used), size(s.Total))
				}
				out = append(out, r)
			}
		}
		if r, ok := p.lastBackupJob(ctx, n.Node, now); ok {
			out = append(out, r)
		}
	}
	return out, nil
}

type task struct {
	ID        string `json:"id"` // VMID pour une sauvegarde d'une seule VM, sinon vide
	StartTime int64  `json:"starttime"`
	EndTime   int64  `json:"endtime"`
	Status    string `json:"status"` // « OK », « job errors », message d'erreur ; vide : en cours
}

// vzdumpTasks : dernières sauvegardes (vzdump) d'un nœud, terminées, plus récentes d'abord.
func (p *Proxmox) vzdumpTasks(ctx context.Context, nodeName string) ([]task, error) {
	var tasks []task
	if err := p.get(ctx, "/nodes/"+nodeName+"/tasks?typefilter=vzdump&limit=200", &tasks); err != nil {
		return nil, err
	}
	done := tasks[:0]
	for _, t := range tasks {
		if t.EndTime > 0 && t.Status != "" {
			done = append(done, t)
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].EndTime > done[j].EndTime })
	return done, nil
}

// lastBackupJob : résultat de la dernière sauvegarde du nœud (toutes les offres).
func (p *Proxmox) lastBackupJob(ctx context.Context, nodeName string, now time.Time) (check.Result, bool) {
	tasks, err := p.vzdumpTasks(ctx, nodeName)
	if err != nil || len(tasks) == 0 {
		return check.Result{}, false
	}
	t := tasks[0]
	end := time.Unix(t.EndTime, 0)
	r := check.Result{Check: p.Name(), Target: "sauvegardes (" + nodeName + ")", Time: now,
		Labels: map[string]string{"node": nodeName, "kind": "sauvegarde"}}
	when := end.Format("02/01 à 15 h 04")
	if t.Status == "OK" {
		r.Status, r.Message = check.OK, i18n.T("Dernière sauvegarde réussie le ")+when
	} else {
		r.Status, r.Message = check.Critical, i18n.T("Dernière sauvegarde en échec le ")+when+" : "+t.Status
	}
	return r, true
}

type content struct {
	VolID        string      `json:"volid"`
	VMID         json.Number `json:"vmid"`
	CTime        int64       `json:"ctime"`
	Size         int64       `json:"size"`
	Subtype      string      `json:"subtype"` // qemu / lxc
	Verification *struct {
		State string `json:"state"` // ok / failed
	} `json:"verification"`
}

// BackupPoints liste les points de restauration de chaque VM et conteneur, sur tous
// les stockages de sauvegarde, plus les sauvegardes d'une VM en échec (contrôle
// approfondi, offre Entreprise).
func (p *Proxmox) BackupPoints(ctx context.Context) ([]backups.Point, error) {
	var res []struct {
		VMID json.Number `json:"vmid"`
		Name string      `json:"name"`
		Type string      `json:"type"`
	}
	if err := p.get(ctx, "/cluster/resources?type=vm", &res); err != nil {
		return nil, err
	}
	names := map[string]string{}
	label := func(kind string) string {
		if kind == "lxc" {
			return "LXC"
		}
		return "VM"
	}
	target := func(vmid, kind string) string {
		if t, ok := names[vmid]; ok {
			return t
		}
		return fmt.Sprintf(i18n.T("%s %s (%s, supprimée)"), label(kind), vmid, vmid)
	}
	for _, g := range res {
		name := g.Name
		if name == "" {
			name = label(g.Type) + " " + g.VMID.String()
		}
		names[g.VMID.String()] = fmt.Sprintf("%s %s (%s)", label(g.Type), name, g.VMID)
	}

	var nodes []node
	if err := p.get(ctx, "/nodes", &nodes); err != nil {
		return nil, err
	}
	var out []backups.Point
	seen := map[string]bool{} // stockages partagés : une seule lecture
	for _, n := range nodes {
		if n.Status != "online" {
			continue
		}
		var stores []storage
		if err := p.get(ctx, "/nodes/"+n.Node+"/storage", &stores); err != nil {
			return out, err
		}
		for _, s := range stores {
			if s.Active != 1 || !strings.Contains(s.Content, "backup") || (s.Shared == 1 && seen[s.Storage]) {
				continue
			}
			seen[s.Storage] = true
			var items []content
			if err := p.get(ctx, "/nodes/"+n.Node+"/storage/"+url.PathEscape(s.Storage)+"/content?content=backup", &items); err != nil {
				return out, err
			}
			for _, c := range items {
				pt := backups.Point{Target: target(c.VMID.String(), c.Subtype), Source: "Proxmox · " + s.Storage,
					Time: time.Unix(c.CTime, 0), OK: true, Size: c.Size}
				if c.Verification != nil {
					pt.Verified = c.Verification.State
				}
				out = append(out, pt)
			}
		}
		// Sauvegardes d'une seule VM en échec : comptées contre elle.
		if tasks, err := p.vzdumpTasks(ctx, n.Node); err == nil {
			for _, t := range tasks {
				if t.ID != "" && t.Status != "OK" {
					out = append(out, backups.Point{Target: target(t.ID, ""), Source: "Proxmox",
						Time: time.Unix(t.EndTime, 0), Duration: time.Duration(t.EndTime-t.StartTime) * time.Second})
				}
			}
		}
	}
	return out, nil
}

var macRe = regexp.MustCompile(`(?i)([0-9a-f]{2}(?::[0-9a-f]{2}){5})`)

func (p *Proxmox) guestResult(ctx context.Context, nodeName, kind string, g guest, now time.Time) check.Result {
	label := "VM"
	if kind == "lxc" {
		label = "LXC"
	}
	name := g.Name
	if name == "" {
		name = label + " " + g.VMID.String()
	}
	r := check.Result{Check: p.Name(), Target: fmt.Sprintf("%s %s (%s)", label, name, g.VMID), Time: now,
		Labels: map[string]string{"node": nodeName, "kind": kind, "vmid": g.VMID.String(), "name": name}}

	// Adresses MAC des cartes réseau : servira à relier la VM aux appareils du scan.
	var cfg map[string]any
	if err := p.get(ctx, "/nodes/"+nodeName+"/"+kind+"/"+g.VMID.String()+"/config", &cfg); err == nil {
		var macs []string
		for k, v := range cfg {
			if s, ok := v.(string); ok && strings.HasPrefix(k, "net") {
				if m := macRe.FindString(s); m != "" {
					macs = append(macs, strings.ToLower(m))
				}
			}
		}
		sort.Strings(macs)
		if len(macs) > 0 {
			r.Labels["mac"] = strings.Join(macs, ",")
		}
	}

	switch g.Status {
	case "running":
		mem := pct(g.Mem, g.MaxMem)
		r.Status = check.Thresholds(mem, 95, 99)
		r.Value, r.Unit = round(g.CPU*100), "%"
		r.Message = fmt.Sprintf(i18n.T("En marche · CPU %.0f %% · RAM %.0f %%"), g.CPU*100, mem)
	case "stopped":
		r.Status, r.Message = check.Warning, i18n.T("Arrêtée")
	case "paused":
		r.Status, r.Message = check.Warning, i18n.T("En pause")
	default:
		r.Status, r.Message = check.Unknown, g.Status
	}
	if g.Lock != "" {
		r.Message += i18n.T(" · verrou : ") + g.Lock // backup, migrate, snapshot...
	}
	return r
}

func pct(used, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return used / total * 100
}

func round(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func uptime(s int64) string {
	d := time.Duration(s) * time.Second
	if d >= 24*time.Hour {
		return strconv.Itoa(int(d.Hours()/24)) + " " + i18n.Unit("j")
	}
	return d.Round(time.Minute).String()
}

func size(b float64) string {
	units := []string{"o", "Ko", "Mo", "Go", "To", "Po"}
	i := 0
	for b >= 1024 && i < len(units)-1 {
		b /= 1024
		i++
	}
	return strconv.FormatFloat(b, 'f', 1, 64) + " " + i18n.Unit(units[i])
}
