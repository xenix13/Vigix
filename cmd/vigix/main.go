// Vigix — agent de supervision.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/checks/docker"
	"github.com/xenix13/vigix/internal/checks/resources"
	"github.com/xenix13/vigix/internal/checks/targets"
	"github.com/xenix13/vigix/internal/config"
)

var version = "0.1.0-dev"

const defaultConfig = "/etc/vigix/vigix.yaml"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "discover":
			os.Exit(runDiscover(os.Args[2:]))
		case "test-alert":
			os.Exit(runTestAlert(os.Args[2:]))
		}
	}

	interval := flag.Duration("interval", 30*time.Second, "intervalle entre deux collectes")
	once := flag.Bool("once", false, "faire une seule collecte puis quitter")
	asJSON := flag.Bool("json", false, "sortie JSON au lieu du texte")
	dockerSock := flag.String("docker-socket", "", "chemin du socket Docker (défaut /var/run/docker.sock)")
	cfgPath := flag.String("config", defaultConfig, "fichier de configuration (cibles, alertes)")
	showVersion := flag.Bool("version", false, "afficher la version")
	flag.Parse()

	if *showVersion {
		fmt.Println("vigix", version)
		return
	}

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("configuration : %v", err)
	}

	all := []check.Check{
		resources.New("/"),
		docker.New(*dockerSock),
		targets.New(cfg.Targets),
	}
	var active []check.Check
	for _, c := range all {
		if c.Detect() {
			active = append(active, c)
			log.Printf("module actif : %s", c.Name())
		} else {
			log.Printf("module ignoré (non détecté) : %s", c.Name())
		}
	}

	var notifier alert.Notifier
	if cfg.Ntfy.URL != "" {
		notifier = &alert.Ntfy{URL: cfg.Ntfy.URL, Token: cfg.Ntfy.Token}
		log.Printf("alertes ntfy actives (après %d échecs consécutifs)", cfg.AlertAfter)
	} else {
		log.Printf("alertes désactivées : aucune section ntfy dans la configuration")
	}
	tracker := alert.NewTracker(cfg.AlertAfter)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cycle := func() {
		results := collect(ctx, active)
		print(results, *asJSON)
		for _, n := range tracker.Update(results) {
			log.Printf("alerte : %s — %s", n.Title, n.Message)
			if notifier != nil {
				if err := notifier.Notify(ctx, n); err != nil {
					log.Printf("envoi de l'alerte impossible : %v", err)
				}
			}
		}
	}

	cycle()
	if *once {
		return
	}
	t := time.NewTicker(*interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("arrêt de l'agent")
			return
		case <-t.C:
			cycle()
		}
	}
}

// loadConfig lit la config ; l'absence du fichier par défaut n'est pas une erreur.
func loadConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) && path == defaultConfig {
		return &config.Config{AlertAfter: 3}, nil
	}
	if err == nil {
		log.Printf("configuration : %s (%d cible(s))", path, len(cfg.Targets))
	}
	return cfg, err
}

func collect(ctx context.Context, checks []check.Check) []check.Result {
	var results []check.Result
	for _, c := range checks {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		res, err := c.Run(cctx)
		cancel()
		if err != nil {
			results = append(results, check.Result{Check: c.Name(), Target: c.Name(), Status: check.Unknown,
				Message: err.Error(), Time: time.Now()})
			continue
		}
		results = append(results, res...)
	}
	return results
}

func print(results []check.Result, asJSON bool) {
	if asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(results)
		return
	}
	fmt.Printf("\n— Vigix %s —\n", time.Now().Format("15:04:05"))
	for _, r := range results {
		fmt.Printf("%s [%-8s] %-10s %-26s %s\n", icon(r.Status), r.Status, r.Check, r.Target, r.Message)
	}
}

// runTestAlert implémente « vigix test-alert » : envoie une notification d'essai.
func runTestAlert(args []string) int {
	fset := flag.NewFlagSet("test-alert", flag.ExitOnError)
	cfgPath := fset.String("config", defaultConfig, "fichier de configuration")
	fset.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration :", err)
		return 1
	}
	if cfg.Ntfy.URL == "" {
		fmt.Fprintln(os.Stderr, "aucune URL ntfy dans", *cfgPath)
		return 1
	}
	n := &alert.Ntfy{URL: cfg.Ntfy.URL, Token: cfg.Ntfy.Token}
	err = n.Notify(context.Background(), alert.Notification{
		Title: "🔔 Vigix fonctionne", Status: check.OK, Recovery: true,
		Message: "Ceci est une notification de test. Les alertes arriveront ici.",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "échec :", err)
		return 1
	}
	fmt.Println("Notification envoyée à", cfg.Ntfy.URL)
	return 0
}

func icon(s check.Status) string {
	switch s {
	case check.OK:
		return "🟢"
	case check.Warning:
		return "🟠"
	case check.Critical:
		return "🔴"
	default:
		return "⚪"
	}
}
