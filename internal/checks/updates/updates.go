// Package updates signale les mises à jour en attente sur l'hôte (apt ou dnf)
// et le redémarrage nécessaire. Simulation uniquement : rien n'est installé.
// Vérifié toutes les 6 heures ; les listes de paquets sont celles déjà
// rafraîchies par le système (apt update / tâche quotidienne de Proxmox).
package updates

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

var Every = 6 * time.Hour

type Updates struct {
	mu    sync.Mutex
	last  time.Time
	cache []check.Result
}

func New() *Updates { return &Updates{} }

func (u *Updates) Name() string { return "mises à jour" }

func (u *Updates) Detect() bool {
	return manager() != ""
}

func manager() string {
	for _, m := range []string{"apt-get", "dnf"} {
		if _, err := exec.LookPath(m); err == nil {
			return m
		}
	}
	return ""
}

func (u *Updates) Run(ctx context.Context) ([]check.Result, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cache != nil && time.Since(u.last) < Every {
		return u.cache, nil
	}

	var total, security int
	var err error
	switch manager() {
	case "apt-get":
		var out []byte
		out, err = exec.CommandContext(ctx, "apt-get", "-s", "-o", "Debug::NoLocking=1", "dist-upgrade").Output()
		total, security = ParseApt(out)
	case "dnf":
		cmd := exec.CommandContext(ctx, "dnf", "-q", "check-update")
		out, e := cmd.Output()
		if ee, ok := e.(*exec.ExitError); ok && ee.ExitCode() == 100 {
			e = nil // 100 = des mises à jour sont disponibles
		}
		err = e
		total = ParseDnf(out)
		if sec, e := exec.CommandContext(ctx, "dnf", "-q", "updateinfo", "list", "--security").Output(); e == nil {
			security = ParseDnf(sec)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("vérification des mises à jour : %w", err)
	}

	host, _ := os.Hostname()
	r := check.Result{Check: "mises à jour", Target: "hôte " + host, Time: time.Now(),
		Value: float64(total), Unit: "paquets"}
	_, rebootErr := os.Stat("/var/run/reboot-required")
	reboot := rebootErr == nil

	switch {
	case security > 0:
		r.Status = check.Warning
		r.Message = fmt.Sprintf("%d mise(s) à jour dont %d de sécurité", total, security)
	case total > 0:
		r.Status = check.OK
		r.Message = fmt.Sprintf("%d mise(s) à jour disponible(s), aucune de sécurité", total)
	default:
		r.Status = check.OK
		r.Message = "Système à jour"
	}
	if reboot {
		r.Status = check.Warning
		r.Message += " · redémarrage nécessaire"
	}
	u.cache, u.last = []check.Result{r}, time.Now()
	return u.cache, nil
}

// ParseApt compte les lignes « Inst » d'une simulation apt-get, et celles
// venant d'un dépôt de sécurité.
func ParseApt(out []byte) (total, security int) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "Inst ") {
			continue
		}
		total++
		if strings.Contains(strings.ToLower(line), "security") {
			security++
		}
	}
	return
}

// ParseDnf compte les paquets listés par dnf (une ligne par paquet,
// en ignorant les lignes vides et les sections « Obsoleting »).
func ParseDnf(out []byte) int {
	n := 0
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "Obsoleting") || strings.HasPrefix(line, "Last metadata") {
			continue
		}
		if len(strings.Fields(line)) >= 3 {
			n++
		}
	}
	return n
}
