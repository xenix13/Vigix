// Package docker interroge l'API Docker Engine via son socket Unix,
// en lecture seule et sans dépendance externe.
package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Docker est le module de supervision des conteneurs.
type Docker struct {
	Socket string
	client *http.Client
}

// New crée le module ; socket vide = /var/run/docker.sock.
func New(socket string) *Docker {
	if socket == "" {
		socket = "/var/run/docker.sock"
	}
	return &Docker{
		Socket: socket,
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socket)
				},
			},
		},
	}
}

func (d *Docker) Name() string { return "docker" }

func (d *Docker) Detect() bool {
	_, err := os.Stat(d.Socket)
	return err == nil
}

type container struct {
	Names  []string `json:"Names"`
	Image  string   `json:"Image"`
	State  string   `json:"State"`  // running, exited, restarting, paused...
	Status string   `json:"Status"` // "Up 3 hours (healthy)"
}

func (d *Docker) Run(ctx context.Context) ([]check.Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json?all=1", nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("socket Docker injoignable : %w"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API Docker : HTTP %d", resp.StatusCode)
	}

	var list []container
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}

	now := time.Now()
	out := make([]check.Result, 0, len(list))
	for _, c := range list {
		name := strings.TrimPrefix(strings.Join(c.Names, ","), "/")
		st, msg := evaluate(c)
		out = append(out, check.Result{
			Check: d.Name(), Target: name, Status: st, Message: msg, Time: now,
			Labels: map[string]string{"image": c.Image, "state": c.State},
		})
	}
	return out, nil
}

// evaluate traduit l'état Docker en statut et en phrase claire.
func evaluate(c container) (check.Status, string) {
	switch {
	case c.State == "restarting":
		return check.Critical, i18n.T("Redémarre en boucle (") + c.Status + ")"
	case c.State == "running" && strings.Contains(c.Status, "(unhealthy)"):
		return check.Critical, i18n.T("En marche mais en mauvaise santé (") + c.Status + ")"
	case c.State == "running":
		return check.OK, i18n.T("En marche (") + c.Status + ")"
	case c.State == "paused":
		return check.Warning, i18n.T("En pause")
	case c.State == "exited" || c.State == "dead":
		return check.Warning, i18n.T("Arrêté (") + c.Status + ")"
	default:
		return check.Unknown, c.State + " (" + c.Status + ")"
	}
}
