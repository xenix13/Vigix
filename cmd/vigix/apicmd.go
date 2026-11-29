package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/p2p"
)

// startAPI lance le serveur HTTPS de l'API en arrière-plan.
func startAPI(ctx context.Context, cfg *config.Config, cert tls.Certificate, fp string, active []check.Check, store *api.Store, opts api.Options) {
	var modules []string
	for _, c := range active {
		modules = append(modules, c.Name())
	}
	info := api.Info{Version: version, Site: cfg.Site, Host: api.Hostname(), OS: runtime.GOOS,
		Modules: modules, Started: time.Now().Format(time.RFC3339)}
	handler := api.Handler(cfg.API.Token, info, store, opts)
	startRemote(ctx, cfg, handler)
	srv := &http.Server{
		Addr:              cfg.API.Listen,
		Handler:           handler,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("API locale : https://%s (empreinte %s…)", cfg.API.Listen, fp[:23])
		if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Printf("API locale arrêtée : %v", err)
		}
	}()
}

// startRemote ouvre l'accès distant pair-à-pair : l'appli dehors, sans VPN
// ni port ouvert. La demande de connexion passe chiffrée par le canal de
// notifications de l'appli, puis la liaison est directe (WebRTC).
func startRemote(ctx context.Context, cfg *config.Config, handler http.Handler) {
	if cfg.API.NoRemote || cfg.AppPush.Topic == "" || cfg.AppPush.Key == "" {
		return
	}
	key, err := alert.DecodeKey(cfg.AppPush.Key)
	if err != nil {
		log.Printf("accès distant désactivé : clé app_push invalide : %v", err)
		return
	}
	s := &p2p.Server{
		Key: key, TopicIn: cfg.AppPush.Topic + "-h", TopicOut: cfg.AppPush.Topic + "-a",
		Sig: &p2p.Ntfy{Server: cfg.AppPush.Server}, Handler: handler,
	}
	go func() {
		log.Printf("accès distant pair-à-pair prêt (appli hors du réseau local)")
		if err := s.Run(ctx); err != nil && ctx.Err() == nil {
			log.Printf("accès distant arrêté : %v", err)
		}
	}()
}

// runAPIInfo implémente « vigix api » : ce qu'il faut pour connecter l'appli.
func runAPIInfo(args []string) int {
	fs := flag.NewFlagSet("api", flag.ExitOnError)
	path := fs.String("config", defaultConfig, "fichier de configuration")
	fs.Parse(args)
	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if cfg.API.Token == "" {
		fmt.Println("API locale désactivée : ajoute un jeton api.token (ou relance « vigix setup »).")
		return 1
	}
	_, fp, err := api.EnsureCert(filepath.Dir(*path))
	if err != nil {
		fmt.Println("✘ certificat :", err)
		return 1
	}
	_, port, _ := net.SplitHostPort(cfg.API.Listen)
	fmt.Println("Connexion de l'appli Vigix à cet agent :")
	for _, ip := range addrs() {
		fmt.Printf("  Adresse    https://%s:%s\n", ip, port)
	}
	fmt.Printf("  Jeton      %s\n", cfg.API.Token)
	fmt.Printf("  Empreinte  %s\n", fp)
	fmt.Println("\nTest : curl -k -H \"Authorization: Bearer <jeton>\" https://<adresse>/api/status")
	return 0
}

func addrs() []string {
	var out []string
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			out = append(out, n.IP.String())
		}
	}
	return out
}
