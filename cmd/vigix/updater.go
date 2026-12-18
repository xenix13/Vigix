package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/stack"
	"github.com/xenix13/vigix/internal/update"
)

// exitForRestart : code de sortie après une mise à jour. systemd
// (Restart=on-failure) et le gestionnaire de services Windows (actions de
// récupération) relancent alors l'agent avec la nouvelle version.
const exitForRestart = 75

// updater met la pile à jour depuis l'appli : les agents de secours un par un,
// puis le maître en dernier, pour ne jamais perdre la surveillance.
type updater struct {
	pile *pile

	mu      sync.Mutex
	latest  *update.Release
	checked time.Time
	state   updateState
}

type updateStep struct {
	ID    string `json:"id"`
	Host  string `json:"host"`
	From  string `json:"from"`
	State string `json:"state"` // waiting | updating | done | failed | skipped
	Error string `json:"error,omitempty"`
}

type updateState struct {
	Running bool         `json:"running"`
	Target  string       `json:"target,omitempty"`
	Steps   []updateStep `json:"steps,omitempty"`
	Error   string       `json:"error,omitempty"`
}

// Latest : dernière version publiée (vérifiée au plus toutes les 30 minutes).
func (u *updater) Latest(ctx context.Context) (*update.Release, error) {
	u.mu.Lock()
	if u.latest != nil && time.Since(u.checked) < 30*time.Minute {
		r := u.latest
		u.mu.Unlock()
		return r, nil
	}
	u.mu.Unlock()
	r, err := update.Latest(ctx)
	if err != nil {
		return nil, err
	}
	u.mu.Lock()
	u.latest, u.checked = r, time.Now()
	u.mu.Unlock()
	return r, nil
}

// Refresh oublie la dernière version connue pour la redemander, au plus une
// fois par minute (limite d'appels de GitHub sans compte : 60 par heure).
func (u *updater) Refresh() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if time.Since(u.checked) >= time.Minute {
		u.latest = nil
	}
}

// memberInfo : version d'un agent de la pile.
func memberInfo(ctx context.Context, m federation.Member) (api.Info, error) {
	var info api.Info
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, m.URL+"/api/info", nil)
	req.Header.Set("Authorization", "Bearer "+m.Token)
	resp, err := federation.PinnedClient(m.Fingerprint, 6*time.Second).Do(req)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return info, json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info)
}

// View : versions de la pile et dernière version disponible (pour l'appli).
func (u *updater) View(ctx context.Context) any {
	type agent struct {
		ID      string `json:"id"`
		Host    string `json:"host"`
		Version string `json:"version"`
		Online  bool   `json:"online"`
		Self    bool   `json:"self"`
	}
	agents := []agent{{ID: u.pile.id, Host: api.Hostname(), Version: version, Online: true, Self: true}}
	if h := u.pile.ownHub; h != nil {
		members := h.Accepted()
		out := make([]agent, len(members))
		var wg sync.WaitGroup
		for i, m := range members {
			wg.Add(1)
			go func() {
				defer wg.Done()
				info, err := memberInfo(ctx, m)
				out[i] = agent{ID: m.ID, Host: m.Host, Version: info.Version, Online: err == nil}
			}()
		}
		wg.Wait()
		agents = append(agents, out...)
	}
	res := map[string]any{"current": version, "agents": agents, "can_update": u.pile.ownHub != nil && u.pile.isMaster()}
	if rel, err := u.Latest(ctx); err == nil {
		res["latest"] = rel.Version
		res["url"] = rel.URL
		res["notes"] = rel.Notes
		outdated := false
		for _, a := range agents {
			outdated = outdated || (a.Online && update.Compare(a.Version, rel.Version) < 0)
		}
		res["available"] = outdated
	} else {
		res["check_error"] = err.Error()
	}
	u.mu.Lock()
	res["update"] = u.state
	u.mu.Unlock()
	return res
}

// Start lance la mise à jour de la pile (sur le hub maître).
func (u *updater) Start(ctx context.Context) error {
	if u.pile.ownHub == nil || !u.pile.isMaster() {
		return errors.New(i18n.T("la mise à jour se lance depuis le hub du site, quand il est maître"))
	}
	rel, err := update.Latest(ctx)
	if err != nil {
		return err
	}
	u.mu.Lock()
	if u.state.Running {
		u.mu.Unlock()
		return errors.New(i18n.T("mise à jour déjà en cours"))
	}
	u.latest, u.checked = rel, time.Now()
	// Ordre : les agents de secours du moins prioritaire au plus prioritaire, le maître en dernier.
	var steps []updateStep
	members := u.pile.ownHub.Accepted()
	slices.SortFunc(members, func(a, b federation.Member) int {
		return stack.Rank(stack.Peer{ID: b.ID, Priority: u.pile.priority(b.ID, false), Joined: b.Requested},
			stack.Peer{ID: a.ID, Priority: u.pile.priority(a.ID, false), Joined: a.Requested})
	})
	for _, m := range members {
		steps = append(steps, updateStep{ID: m.ID, Host: m.Host, State: "waiting"})
	}
	steps = append(steps, updateStep{ID: u.pile.id, Host: api.Hostname(), From: version, State: "waiting"})
	u.state = updateState{Running: true, Target: rel.Version, Steps: steps}
	u.mu.Unlock()

	go u.run(context.WithoutCancel(ctx), rel, members)
	return nil
}

func (u *updater) step(i int, state, msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Steps[i].State, u.state.Steps[i].Error = state, msg
}

func (u *updater) run(ctx context.Context, rel *update.Release, members []federation.Member) {
	log.Printf(i18n.T("mise à jour de la pile vers %s"), rel.Version)
	for i, m := range members {
		info, err := memberInfo(ctx, m)
		u.mu.Lock()
		u.state.Steps[i].From = info.Version
		u.mu.Unlock()
		switch {
		case err != nil:
			u.step(i, "skipped", "hors ligne")
			continue
		case update.Compare(info.Version, rel.Version) >= 0:
			u.step(i, "done", "")
			continue
		}
		u.step(i, "updating", "")
		if err := askSelfUpdate(ctx, m, rel.Version); err != nil {
			u.fail(i, err)
			return
		}
		// L'agent se relance : on attend qu'il revienne avec la nouvelle version.
		deadline := time.Now().Add(4 * time.Minute)
		for {
			time.Sleep(5 * time.Second)
			if info, err := memberInfo(ctx, m); err == nil && update.Compare(info.Version, rel.Version) >= 0 {
				u.step(i, "done", "")
				break
			}
			if time.Now().After(deadline) {
				u.fail(i, errors.New(i18n.T("l'agent n'est pas revenu avec la nouvelle version en 4 minutes")))
				return
			}
		}
	}
	// Le maître en dernier : pendant son redémarrage, un secours à jour prend le relais.
	last := len(u.state.Steps) - 1
	if update.Compare(version, rel.Version) >= 0 {
		u.step(last, "done", "")
		u.mu.Lock()
		u.state.Running = false
		u.mu.Unlock()
		return
	}
	u.step(last, "updating", "")
	if err := selfUpdate(ctx, rel); err != nil {
		u.fail(last, err)
		return
	}
	restartSoon()
}

func (u *updater) fail(i int, err error) {
	log.Printf(i18n.T("mise à jour interrompue : %v"), err)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Steps[i].State, u.state.Steps[i].Error = "failed", err.Error()
	u.state.Running, u.state.Error = false, i18n.T("Mise à jour interrompue : les agents suivants n'ont pas été touchés.")
}

func askSelfUpdate(ctx context.Context, m federation.Member, target string) error {
	b, _ := json.Marshal(map[string]string{"version": target})
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, m.URL+"/api/update/self", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+m.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := federation.PinnedClient(m.Fingerprint, 3*time.Minute).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return fmt.Errorf("%s : %s", m.Host, e.Error)
	}
	return nil
}

// selfUpdate télécharge, vérifie et installe la version rel (sans relancer).
func selfUpdate(ctx context.Context, rel *update.Release) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	bin, err := update.Fetch(ctx, rel)
	if err != nil {
		return err
	}
	if err := update.Install(bin); err != nil {
		return err
	}
	log.Printf(i18n.T("version %s installée, redémarrage"), rel.Version)
	return nil
}

// restartSoon quitte l'agent pour qu'il soit relancé avec la nouvelle version.
func restartSoon() {
	go func() {
		time.Sleep(1500 * time.Millisecond) // le temps de répondre à la requête
		os.Exit(exitForRestart)
	}()
}

// Self : un agent de la pile se met à jour à la demande du maître.
func (u *updater) Self(ctx context.Context, target string) error {
	rel, err := update.Latest(ctx)
	if err != nil {
		return err
	}
	if target != "" && update.Compare(rel.Version, target) != 0 {
		return fmt.Errorf(i18n.T("version %s introuvable (dernière : %s)"), target, rel.Version)
	}
	if update.Compare(version, rel.Version) >= 0 {
		return nil
	}
	if err := selfUpdate(ctx, rel); err != nil {
		return err
	}
	restartSoon()
	return nil
}

// runUpdate : « vigix update » en ligne de commande.
func runUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	check := fs.Bool("check", false, i18n.T("afficher la dernière version sans installer"))
	fs.Parse(args)
	ctx := context.Background()
	rel, err := update.Latest(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "✘", err)
		os.Exit(1)
	}
	fmt.Printf(i18n.T("Version installée : %s · dernière : %s\n"), version, rel.Version)
	if *check || update.Compare(version, rel.Version) >= 0 {
		if update.Compare(version, rel.Version) >= 0 {
			fmt.Println(i18n.T("✔ Déjà à jour."))
		}
		return
	}
	if err := selfUpdate(ctx, rel); err != nil {
		fmt.Fprintln(os.Stderr, "✘", err)
		os.Exit(1)
	}
	fmt.Println("✔ Version", rel.Version, i18n.T("installée."))
	restartService()
}
