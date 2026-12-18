package main

import (
	"context"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/flows"
	"github.com/xenix13/vigix/internal/geo"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/logs"
)

// startLogs ouvre le stockage des journaux et lance les collecteurs
// (journald, journaux Windows, syslog reçu si configuré).
func startLogs(ctx context.Context, cfg *config.Config, dir string) *logs.Store {
	lc := cfg.Logs
	if lc.Disabled {
		log.Print(i18n.T("journaux : collecte désactivée (logs.disabled)"))
		return nil
	}
	opt := logs.Options{
		Retention: time.Duration(lc.RetentionDays) * 24 * time.Hour,
		MaxBytes:  int64(lc.MaxMB) << 20,
	}
	if lc.Debug {
		opt.MinLevel = logs.Debug
	}
	opt.Classifier = &logs.Classifier{}
	opt.Classifier.Set(lc.Categories)
	st, err := logs.Open(filepath.Join(dir, "logs"), opt)
	if err != nil {
		log.Printf(i18n.T("journaux : stockage impossible : %v"), err)
		return nil
	}
	go func() {
		<-ctx.Done()
		st.Close()
	}()
	go logs.FollowJournal(ctx, filepath.Join(dir, "logs"), st, log.Printf)
	go logs.FollowEventLog(ctx, filepath.Join(dir, "logs"), lc.Windows, st, log.Printf)
	if lc.Syslog != "" {
		names := map[string]string{}
		for _, t := range cfg.Targets {
			if t.Name != "" {
				names[strings.TrimSpace(t.Address)] = t.Name
			}
		}
		if err := logs.ListenSyslog(ctx, lc.Syslog, st, func(ip string) string { return names[ip] }, log.Printf); err != nil {
			log.Printf(i18n.T("journaux : écoute syslog sur %s impossible : %v"), lc.Syslog, err)
		} else {
			log.Printf(i18n.T("journaux : réception syslog sur %s (UDP)"), lc.Syslog)
		}
	}
	return st
}

// logRules : règles de la configuration, ou celles par défaut.
func logRules(cfg []config.LogAlert) []logs.Rule {
	if len(cfg) == 0 {
		return logs.DefaultRules()
	}
	var out []logs.Rule
	for _, a := range cfg {
		if a.Disabled || a.Name == "" {
			continue
		}
		out = append(out, logs.Rule{Name: a.Name, Query: a.Query, Any: a.Any, Threshold: a.Threshold,
			Window: a.Window.Duration, Warning: a.Warning})
	}
	return out
}

// startFlows lance la mesure des échanges réseau : table de connexions de la
// machine (Linux) et, si configuré, NetFlow / IPFIX envoyé par la passerelle.
func startFlows(ctx context.Context, cfg *config.Config) *flows.Collector {
	if cfg.Flows.Disabled {
		return nil
	}
	c := flows.NewCollector()
	c.NoConntrackRule = cfg.Flows.NoConntrackRule
	go c.FollowConntrack(ctx, log.Printf)
	if addr := cfg.Flows.NetFlow; addr != "" {
		if err := c.ListenNetFlow(ctx, addr, log.Printf); err != nil {
			log.Printf(i18n.T("flux : écoute NetFlow sur %s impossible : %v"), addr, err)
		} else {
			log.Printf(i18n.T("flux : réception NetFlow / IPFIX sur %s (UDP)"), addr)
		}
	}
	return c
}

// homeFromConfig lit « latitude,longitude » (flows.location).
func homeFromConfig(v string) *geo.Place {
	lat, lon, ok := strings.Cut(v, ",")
	if !ok {
		return nil
	}
	la, err1 := strconv.ParseFloat(strings.TrimSpace(lat), 64)
	lo, err2 := strconv.ParseFloat(strings.TrimSpace(lon), 64)
	if err1 != nil || err2 != nil || la < -90 || la > 90 || lo < -180 || lo > 180 {
		log.Printf(i18n.T("flux : position flows.location illisible (« latitude,longitude » attendu) : %q"), v)
		return nil
	}
	return &geo.Place{Lat: la, Lon: lo}
}
