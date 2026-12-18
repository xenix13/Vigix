// Package synology suit un NAS Synology (DSM) : paquets installés (Hyper
// Backup, Active Backup, Container Manager…) et résultat des dernières
// sauvegardes Hyper Backup. Les conteneurs Docker passent par le module docker.
package synology

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/backups"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

type Synology struct {
	root string // racine du système (tests)
	run  func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func New() *Synology {
	return &Synology{root: "/", run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return selfstat.Output(exec.CommandContext(ctx, name, args...))
	}}
}

func (s *Synology) Name() string { return "synology" }

func (s *Synology) Detect() bool {
	_, err := os.Stat(filepath.Join(s.root, "etc/synoinfo.conf"))
	return err == nil
}

// Paquets techniques sans intérêt pour l'utilisateur.
var hidden = map[string]bool{"SynoFinder": true, "QuickConnect": true, "SecureSignIn": true, "OAuthService": true,
	"SynologyApplicationService": true, "ScsiTarget": true, "StorageManager": true, "DhcpServer": false}

func (s *Synology) Run(ctx context.Context) ([]check.Result, error) {
	now := time.Now()
	var out []check.Result
	dirs, _ := filepath.Glob(filepath.Join(s.root, "var/packages/*"))
	sort.Strings(dirs)
	for _, d := range dirs {
		pkg := filepath.Base(d)
		if hidden[pkg] {
			continue
		}
		name := displayName(filepath.Join(d, "INFO"), pkg)
		state := s.state(ctx, pkg)
		r := check.Result{Check: "synology", Target: name, Status: check.OK, Time: now,
			Labels: map[string]string{"package": pkg, "state": state, "kind": "paquet"}}
		switch state {
		case "running":
			r.Message = i18n.T("En marche")
		case "stopped":
			r.Message = i18n.T("Arrêté")
		default:
			r.Message = i18n.T("État inconnu")
		}
		out = append(out, r)
	}
	out = append(out, s.backups(now)...)
	return out, nil
}

// state : en marche ou arrêté (synopkg, DSM 6 et 7).
func (s *Synology) state(ctx context.Context, pkg string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := s.run(ctx, "/usr/syno/bin/synopkg", "status", pkg)
	var j struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(b, &j) == nil && j.Status != "" { // DSM 7
		if j.Status == "running" {
			return "running"
		}
		return "stopped"
	}
	txt := strings.ToLower(string(b))
	switch {
	case strings.Contains(txt, "started") || strings.Contains(txt, "running"):
		return "running"
	case strings.Contains(txt, "stop"):
		return "stopped"
	case err == nil:
		return "running"
	}
	return "unknown"
}

func displayName(info, def string) string {
	f, err := os.Open(info)
	if err != nil {
		return def
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	name := def
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch k {
		case "displayname_fre":
			return v
		case "displayname":
			name = v
		}
	}
	return name
}

// Journal d'Hyper Backup : « … [Local][Photos vers cloud] Backup task finished successfully. … »
var reTask = regexp.MustCompile(`\[([^\]]*)\]\[([^\]]+)\]\s+(.*)`)

// backups lit le résultat de la dernière exécution de chaque tâche Hyper Backup.
func (s *Synology) backups(now time.Time) []check.Result {
	f, err := os.Open(filepath.Join(s.root, "var/log/synolog/synobackup.log"))
	if err != nil {
		return nil
	}
	defer f.Close()
	last := map[string]check.Result{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		m := reTask.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		task, msg := m[2], m[3]
		low := strings.ToLower(msg)
		var st check.Status
		switch {
		case strings.Contains(low, "finished successfully") || strings.Contains(low, "terminée avec succès"):
			st = check.OK
		case strings.Contains(low, "failed") || strings.Contains(low, "échec") || strings.Contains(low, "error"):
			st = check.Critical
		case strings.Contains(low, "partially") || strings.Contains(low, "partiellement") || strings.Contains(low, "warning"):
			st = check.Warning
		default:
			continue // démarrage, progression…
		}
		last[task] = check.Result{Check: "synology", Target: "Sauvegarde « " + task + " »", Status: st, Time: now,
			Message: strings.TrimSpace(msg), Labels: map[string]string{"kind": "sauvegarde", "task": task}}
	}
	out := make([]check.Result, 0, len(last))
	for _, r := range last {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

var reStamp = regexp.MustCompile(`(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2})`)

// BackupPoints : chaque exécution d'Hyper Backup terminée, avec sa durée (contrôle
// approfondi, offre Entreprise). Une exécution réussie compte comme un point.
func (s *Synology) BackupPoints(_ context.Context) ([]backups.Point, error) {
	f, err := os.Open(filepath.Join(s.root, "var/log/synolog/synobackup.log"))
	if err != nil {
		return nil, nil // pas d'Hyper Backup
	}
	defer f.Close()
	started := map[string]time.Time{}
	var out []backups.Point
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		m, ts := reTask.FindStringSubmatch(line), reStamp.FindString(line)
		if m == nil || ts == "" {
			continue
		}
		at, err := time.ParseInLocation("2006/01/02 15:04:05", ts, time.Local)
		if err != nil {
			continue
		}
		task, low := m[2], strings.ToLower(m[3])
		pt := backups.Point{Target: "Sauvegarde « " + task + " »", Source: "Hyper Backup", Time: at}
		switch {
		case strings.Contains(low, "started") || strings.Contains(low, "démarr"):
			started[task] = at
			continue
		case strings.Contains(low, "finished successfully") || strings.Contains(low, "terminée avec succès") ||
			strings.Contains(low, "partially") || strings.Contains(low, "partiellement"):
			pt.OK = true
		case strings.Contains(low, "failed") || strings.Contains(low, "échec") || strings.Contains(low, "error"):
		default:
			continue
		}
		if st, ok := started[task]; ok && !st.After(at) {
			pt.Duration = at.Sub(st)
			delete(started, task)
		}
		out = append(out, pt)
	}
	return out, nil
}
