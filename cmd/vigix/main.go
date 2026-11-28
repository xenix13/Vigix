// Vigix — agent de supervision.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/checks/docker"
	"github.com/xenix13/vigix/internal/checks/resources"
)

var version = "0.1.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "discover" {
		os.Exit(runDiscover(os.Args[2:]))
	}

	interval := flag.Duration("interval", 30*time.Second, "intervalle entre deux collectes")
	once := flag.Bool("once", false, "faire une seule collecte puis quitter")
	asJSON := flag.Bool("json", false, "sortie JSON au lieu du texte")
	dockerSock := flag.String("docker-socket", "", "chemin du socket Docker (défaut /var/run/docker.sock)")
	showVersion := flag.Bool("version", false, "afficher la version")
	flag.Parse()

	if *showVersion {
		fmt.Println("vigix", version)
		return
	}

	// Modules disponibles : on ne garde que ceux détectés sur l'hôte.
	all := []check.Check{
		resources.New("/"),
		docker.New(*dockerSock),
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	collect(ctx, active, *asJSON)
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
			collect(ctx, active, *asJSON)
		}
	}
}

func collect(ctx context.Context, checks []check.Check, asJSON bool) {
	var results []check.Result
	for _, c := range checks {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := c.Run(cctx)
		cancel()
		if err != nil {
			results = append(results, check.Result{Check: c.Name(), Target: c.Name(), Status: check.Unknown,
				Message: err.Error(), Time: time.Now()})
			continue
		}
		results = append(results, res...)
	}

	if asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(results)
		return
	}
	fmt.Printf("\n— Vigix %s —\n", time.Now().Format("15:04:05"))
	for _, r := range results {
		fmt.Printf("%s [%-8s] %-10s %-22s %s\n", icon(r.Status), r.Status, r.Check, r.Target, r.Message)
	}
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
