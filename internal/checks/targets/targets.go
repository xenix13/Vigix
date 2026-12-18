// Package targets surveille les appareils listés dans vigix.yaml :
// ports TCP, pages HTTP(S) et, à défaut de port, ping.
package targets

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

// Targets est le module de surveillance des cibles réseau.
type Targets struct {
	mu   sync.Mutex
	List []config.Target
}

// SetAlert change à chaud le réglage d'alerte d'une cible ; faux si elle n'existe pas.
func (t *Targets) SetAlert(name string, alert bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.List {
		if t.List[i].Name == name {
			a := alert
			t.List[i].Alert = &a
			return true
		}
	}
	return false
}

// SetSNMP change à chaud l'accès SNMP d'une cible ; faux si elle n'existe pas.
func (t *Targets) SetSNMP(name string, s *config.SNMP) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.List {
		if t.List[i].Name == name {
			t.List[i].SNMP = s
			return true
		}
	}
	return false
}

// Snapshot : copie de la liste des cibles (lue par le module SNMP).
func (t *Targets) Snapshot() []config.Target {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]config.Target(nil), t.List...)
}

func New(list []config.Target) *Targets { return &Targets{List: list} }

func (t *Targets) Name() string { return "cible" }
func (t *Targets) Detect() bool { return len(t.List) > 0 }

func (t *Targets) Run(ctx context.Context) ([]check.Result, error) {
	t.mu.Lock()
	list := append([]config.Target(nil), t.List...)
	t.mu.Unlock()
	out := make([]check.Result, len(list))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	for i, tg := range list {
		wg.Add(1)
		go func(i int, tg config.Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i] = probe(ctx, tg)
		}(i, tg)
	}
	wg.Wait()
	return out, nil
}

// probe vérifie une cible et résume son état en un seul résultat.
func probe(ctx context.Context, tg config.Target) check.Result {
	r := check.Result{Check: "cible", Target: tg.Name, Time: time.Now(),
		Labels: map[string]string{"address": tg.Address}}
	if tg.SNMP != nil {
		r.Labels["snmp"] = "on"
	}
	for k, v := range map[string]string{"role": tg.Role, "mac": strings.ToLower(tg.MAC), "vendor": tg.Vendor} {
		if v != "" {
			r.Labels[k] = v
		}
	}
	if !tg.Alerts() {
		r.Labels[check.LabelNoAlert] = "true"
	}

	var up, down []string
	var best time.Duration
	note := func(ok bool, what string, d time.Duration) {
		if ok {
			up = append(up, what)
			if best == 0 || d < best {
				best = d
			}
		} else {
			down = append(down, what)
		}
	}

	for _, p := range tg.Ports {
		d, err := tcpProbe(ctx, tg.Address, p, tg.Timeout.Duration)
		note(err == nil, "port "+strconv.Itoa(p), d)
	}
	for _, u := range tg.URLs {
		d, err := httpProbe(ctx, u, tg.Timeout.Duration)
		label := u
		if err != nil {
			label = u + " (" + err.Error() + ")"
		}
		note(err == nil, label, d)
	}
	if len(tg.Ports) == 0 && len(tg.URLs) == 0 {
		d, err := ping(ctx, tg.Address, tg.Timeout.Duration)
		note(err == nil, "ping", d)
	}

	switch {
	case len(down) == 0:
		r.Status = check.OK
		r.Value, r.Unit = float64(best.Microseconds())/1000, "ms"
		r.Message = fmt.Sprintf(i18n.T("Joignable (%s ms)"), strconv.FormatFloat(r.Value, 'f', 1, 64))
	case len(up) == 0:
		r.Status = check.Critical
		r.Message = i18n.T("Injoignable (") + strings.Join(down, ", ") + ")"
	default:
		r.Status = check.Warning
		r.Message = i18n.T("Partiellement disponible, en échec : ") + strings.Join(down, ", ")
	}
	return r
}

func tcpProbe(ctx context.Context, host string, port int, timeout time.Duration) (time.Duration, error) {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return 0, err
	}
	c.Close()
	return time.Since(start), nil
}

// httpProbe considère la page en échec si elle ne répond pas ou renvoie une erreur 5xx.
// Une page protégée (401, 403) prouve que le service tourne : elle compte comme disponible.
func httpProbe(ctx context.Context, url string, timeout time.Duration) (time.Duration, error) {
	client := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, errors.New(i18n.T("pas de réponse"))
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return time.Since(start), nil
}

// ping utilise la commande système, qui a déjà les droits ICMP nécessaires.
func ping(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
	secs := int(timeout.Seconds())
	if secs < 1 {
		secs = 1
	}
	start := time.Now()
	args := []string{"-c", "1", "-W", strconv.Itoa(secs), host}
	if runtime.GOOS == "windows" {
		args = []string{"-n", "1", "-w", strconv.Itoa(secs * 1000), host}
	}
	err := selfstat.Run(exec.CommandContext(ctx, "ping", args...))
	return time.Since(start), err
}
