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
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/p2p"
)

// startAPI lance le serveur HTTPS de l'API en arrière-plan.
func startAPI(cfg *config.Config, cert tls.Certificate, fp string, active []check.Check, store *api.Store, opts api.Options) http.Handler {
	var modules []string
	for _, c := range active {
		modules = append(modules, c.Name())
	}
	info := api.Info{Version: version, Site: cfg.Site, Host: api.Hostname(), OS: runtime.GOOS,
		Modules: modules, Started: time.Now().Format(time.RFC3339)}
	handler := api.Handler(cfg.API.Token, info, store, opts)
	srv := &http.Server{
		Addr:              cfg.API.Listen,
		Handler:           handler,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf(i18n.T("API locale : https://%s (empreinte %s…)"), cfg.API.Listen, fp[:23])
		if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Printf(i18n.T("API locale arrêtée : %v"), err)
		}
	}()
	return handler
}

// remote ouvre l'accès distant pair-à-pair : l'appli dehors, sans VPN ni
// port ouvert. La demande de connexion passe chiffrée par le canal de
// notifications de l'appli, puis la liaison est directe (WebRTC). Dans une
// pile, seul le maître répond : le canal suit le rôle de l'agent.
type remote struct {
	ctx     context.Context
	handler http.Handler
	off     bool // api.no_remote

	mu     sync.Mutex
	topic  string
	cancel context.CancelFunc
}

// Start écoute sur le canal donné (sans effet s'il est déjà ouvert).
func (r *remote) Start(push config.AppPush) {
	if r == nil || r.off || push.Topic == "" || push.Key == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil && r.topic == push.Topic {
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	key, err := alert.DecodeKey(push.Key)
	if err != nil {
		log.Printf(i18n.T("accès distant désactivé : clé app_push invalide : %v"), err)
		return
	}
	ctx, cancel := context.WithCancel(r.ctx)
	r.topic, r.cancel = push.Topic, cancel
	s := &p2p.Server{
		Key: key, TopicIn: push.Topic + "-h", TopicOut: push.Topic + "-a",
		Sig: &p2p.Ntfy{Server: push.Server}, Handler: r.handler,
	}
	go func() {
		log.Print(i18n.T("accès distant pair-à-pair prêt (appli hors du réseau local)"))
		if err := s.Run(ctx); err != nil && ctx.Err() == nil {
			log.Printf(i18n.T("accès distant arrêté : %v"), err)
		}
	}()
}

// Stop ferme l'accès distant.
func (r *remote) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
		r.cancel, r.topic = nil, ""
	}
}

// runAPIInfo implémente « vigix api » : ce qu'il faut pour connecter l'appli.
func runAPIInfo(args []string) int {
	fs := flag.NewFlagSet("api", flag.ExitOnError)
	path := fs.String("config", defaultConfig, i18n.T("fichier de configuration"))
	fs.Parse(args)
	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if cfg.API.Token == "" {
		fmt.Println(i18n.T("API locale désactivée : ajoute un jeton api.token (ou relance « vigix setup »)."))
		return 1
	}
	_, fp, err := api.EnsureCert(filepath.Dir(*path))
	if err != nil {
		fmt.Println(i18n.T("✘ certificat :"), err)
		return 1
	}
	_, port, _ := net.SplitHostPort(cfg.API.Listen)
	fmt.Println(i18n.T("Connexion de l'appli Vigix à cet agent :"))
	for _, ip := range addrs() {
		fmt.Printf(i18n.T("  Adresse    https://%s:%s\n"), ip, port)
	}
	fmt.Printf(i18n.T("  Jeton      %s\n"), cfg.API.Token)
	fmt.Printf(i18n.T("  Empreinte  %s\n"), fp)
	fmt.Println(i18n.T("\nTest : curl -k -H \"Authorization: Bearer <jeton>\" https://<adresse>/api/status"))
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
