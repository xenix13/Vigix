// Package updates signale les mises à jour en attente sur l'hôte (apt ou dnf)
// et le redémarrage nécessaire. Simulation uniquement : rien n'est installé.
// Vérifié toutes les 6 heures ; les listes de paquets sont celles déjà
// rafraîchies par le système (apt update / tâche quotidienne de Proxmox).
package updates

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

var Every = 6 * time.Hour

type Updates struct {
	mu      sync.Mutex
	last    time.Time
	cache   []check.Result
	running bool // recherche Windows Update en cours
}

func New() *Updates { return &Updates{} }

func (u *Updates) Name() string { return "mises à jour" }

func (u *Updates) Detect() bool {
	return manager() != ""
}

func manager() string {
	if runtime.GOOS == "windows" {
		return "windows-update"
	}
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
	var reboot bool
	var err error
	switch manager() {
	case "windows-update":
		return u.windows()
	case "apt-get":
		var out []byte
		out, err = selfstat.Output(exec.CommandContext(ctx, "apt-get", "-s", "-o", "Debug::NoLocking=1", "dist-upgrade"))
		total, security = ParseApt(out)
	case "dnf":
		cmd := exec.CommandContext(ctx, "dnf", "-q", "check-update")
		out, e := selfstat.Output(cmd)
		if ee, ok := e.(*exec.ExitError); ok && ee.ExitCode() == 100 {
			e = nil // 100 = des mises à jour sont disponibles
		}
		err = e
		total = ParseDnf(out)
		if sec, e := selfstat.Output(exec.CommandContext(ctx, "dnf", "-q", "updateinfo", "list", "--security")); e == nil {
			security = ParseDnf(sec)
		}
	}
	if err != nil {
		return nil, fmt.Errorf(i18n.T("vérification des mises à jour : %w"), err)
	}
	_, rebootErr := os.Stat("/var/run/reboot-required")
	reboot = rebootErr == nil
	u.cache, u.last = []check.Result{summary(total, security, reboot)}, time.Now()
	return u.cache, nil
}

// summary résume les mises à jour en un résultat.
func summary(total, security int, reboot bool) check.Result {
	host, _ := os.Hostname()
	r := check.Result{Check: "mises à jour", Target: "hôte " + host, Time: time.Now(),
		Value: float64(total), Unit: "paquets"}

	switch {
	case security > 0:
		r.Status = check.Warning
		r.Message = fmt.Sprintf(i18n.T("%d mise(s) à jour dont %d de sécurité"), total, security)
	case total > 0:
		r.Status = check.OK
		r.Message = fmt.Sprintf(i18n.T("%d mise(s) à jour disponible(s), aucune de sécurité"), total)
	default:
		r.Status = check.OK
		r.Message = i18n.T("Système à jour")
	}
	if reboot {
		r.Status = check.Warning
		r.Message += i18n.T(" · redémarrage nécessaire")
	}
	return r
}

// psWindowsUpdate interroge l'agent Windows Update (lecture seule) et le registre.
const psWindowsUpdate = `$ErrorActionPreference = 'Stop'
$r = (New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher().Search("IsInstalled=0 and IsHidden=0 and Type='Software'")
$sec = @($r.Updates | Where-Object { $_.MsrcSeverity }).Count
$reboot = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')
@{ total = $r.Updates.Count; security = $sec; reboot = $reboot } | ConvertTo-Json -Compress`

// windows lance la recherche Windows Update en arrière-plan : elle peut durer
// plusieurs minutes, bien plus que le délai d'un cycle de collecte.
func (u *Updates) windows() ([]check.Result, error) {
	if u.cache != nil && time.Since(u.last) < Every {
		return u.cache, nil
	}
	if !u.running {
		u.running = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			out, err := selfstat.Output(exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psWindowsUpdate))
			var res check.Result
			var v struct {
				Total    int  `json:"total"`
				Security int  `json:"security"`
				Reboot   bool `json:"reboot"`
			}
			if err == nil {
				err = json.Unmarshal(bytes.TrimSpace(out), &v)
			}
			if err != nil {
				host, _ := os.Hostname()
				res = check.Result{Check: "mises à jour", Target: "hôte " + host, Status: check.Unknown, Time: time.Now(),
					Message: i18n.T("Windows Update injoignable : ") + err.Error()}
			} else {
				res = summary(v.Total, v.Security, v.Reboot)
			}
			u.mu.Lock()
			u.cache, u.last, u.running = []check.Result{res}, time.Now(), false
			u.mu.Unlock()
		}()
	}
	if u.cache != nil {
		return u.cache, nil
	}
	host, _ := os.Hostname()
	return []check.Result{{Check: "mises à jour", Target: "hôte " + host, Status: check.Unknown, Time: time.Now(),
		Message: i18n.T("Recherche Windows Update en cours…")}}, nil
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
