package main

import (
	"context"
	"log"
	"net"
	"path/filepath"
	"strconv"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// setupFederation démarre le rôle de l'agent dans le site : hub, membre ou autonome.
// Il renvoie le hub (nil si cet agent n'en est pas un) et les options de l'API.
func setupFederation(ctx context.Context, cfg *config.Config, cfgPath, fp string, store *api.Store,
	notifier alert.Multi, interval time.Duration) (*federation.Hub, api.Options) {

	dir := filepath.Dir(cfgPath)
	id := federation.LoadOrCreateID(dir)
	opts := api.Options{ID: id}
	if cfg.API.Token == "" || fp == "" || cfg.Federation.Disabled {
		if !cfg.Hub.Enabled {
			log.Print(i18n.T("fédération désactivée (agent autonome)"))
		}
		return nil, opts
	}
	_, portStr, _ := net.SplitHostPort(cfg.API.Listen)
	port, _ := strconv.Atoi(portStr)
	ann := federation.Announce{ID: id, Host: api.Hostname(), Site: cfg.Site, Port: port, Fingerprint: fp, Hub: cfg.Hub.Enabled}

	if cfg.Hub.Enabled {
		hub := federation.OpenHub(dir, id)
		opts.Hub = hub
		opts.OnJoin = func(r federation.JoinRequest) {
			title := i18n.T("🆕 Nouvel agent à valider : ") + r.Host
			if cfg.Site != "" {
				title = "[" + cfg.Site + "] " + title
			}
			msg := i18n.T("L'agent ") + r.Host + i18n.T(" demande à rejoindre le hub. Pour l'accepter : vigix hub accept ") + r.ID
			log.Printf(i18n.T("fédération : %s — %s"), title, msg)
			go notifier.Notify(context.Background(), alert.Notification{Site: cfg.Site, Target: r.Host,
				Title: title, Message: msg, Status: check.Warning})
		}
		if !cfg.Federation.Silent {
			go federation.Broadcast(ctx, ann, 30*time.Second)
		}
		log.Printf(i18n.T("fédération : cet agent est le hub du site (%d agent(s) connus)"), len(hub.List()))
		return hub, opts
	}

	// Membre : s'annonce, cherche le hub et lui demande l'adhésion.
	self := federation.JoinRequest{ID: id, Host: ann.Host, Site: cfg.Site, Fingerprint: fp, Token: cfg.API.Token}
	joiner := federation.NewJoiner(dir, self, port, func() bool { return store.Managed(3 * interval) })
	if !cfg.Federation.Silent {
		go federation.Broadcast(ctx, ann, 30*time.Second)
	}
	go func() {
		if cfg.Federation.Silent {
			return
		}
		err := federation.Listen(ctx, id, func(a federation.Announce, from net.IP) { joiner.Consider(ctx, a, from) })
		if err != nil {
			log.Printf(i18n.T("fédération : écoute des annonces impossible : %v"), err)
		}
	}()
	if cfg.Federation.Hub != "" {
		go func() {
			for {
				joiner.TryAddr(ctx, cfg.Federation.Hub)
				select {
				case <-ctx.Done():
					return
				case <-time.After(federation.Every):
				}
			}
		}()
	}
	log.Print(i18n.T("fédération : recherche du hub du site"))
	return nil, opts
}
