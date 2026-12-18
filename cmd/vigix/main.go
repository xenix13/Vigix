// Vigix — agent de supervision.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/xenix13/vigix/internal/backups"
	"github.com/xenix13/vigix/internal/checks/hyperv"
	"github.com/xenix13/vigix/internal/checks/snmp"
	"github.com/xenix13/vigix/internal/checks/synology"
	"github.com/xenix13/vigix/internal/diagnose"
	"github.com/xenix13/vigix/internal/discover"
	"github.com/xenix13/vigix/internal/events"
	"github.com/xenix13/vigix/internal/geo"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/license"
	"github.com/xenix13/vigix/internal/logs"
	"github.com/xenix13/vigix/internal/protect"
	"github.com/xenix13/vigix/internal/report"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/checks/agentself"
	"github.com/xenix13/vigix/internal/checks/docker"
	"github.com/xenix13/vigix/internal/checks/hostinfo"
	"github.com/xenix13/vigix/internal/checks/proxmox"
	"github.com/xenix13/vigix/internal/checks/resources"
	"github.com/xenix13/vigix/internal/checks/smart"
	"github.com/xenix13/vigix/internal/checks/targets"
	"github.com/xenix13/vigix/internal/checks/updates"
	"github.com/xenix13/vigix/internal/checks/winsvc"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/history"
)

var version = "0.0.0-dev" // fixé à la compilation (make dist VERSION=…) ; 1.0.0 = sortie officielle

// defaultConfig : /etc/vigix/vigix.yaml sous Linux, C:\ProgramData\Vigix\vigix.yaml sous Windows.
var defaultConfig = func() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Vigix", "vigix.yaml")
	}
	return "/etc/vigix/vigix.yaml"
}()

func main() {
	// Langue des commandes : celle de la configuration (ou VIGIX_LANG).
	i18n.Set(config.PeekLanguage(configArg(os.Args[1:])))
	// Lancé par le gestionnaire de services Windows : boucle de l'agent sous son contrôle.
	if isWindowsService() {
		runAsService(runAgent)
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "discover":
			os.Exit(runDiscover(os.Args[2:]))
		case "test-alert":
			os.Exit(runTestAlert(os.Args[2:]))
		case "setup":
			os.Exit(runSetup(os.Args[2:]))
		case "check-config":
			os.Exit(runCheckConfig(os.Args[2:]))
		case "api":
			os.Exit(runAPIInfo(os.Args[2:]))
		case "update":
			runUpdate(os.Args[2:])
			return
		case "pair":
			os.Exit(runPair(os.Args[2:]))
		case "center":
			os.Exit(runCenterCmd(os.Args[2:]))
		case "hub":
			os.Exit(runHubCmd(os.Args[2:]))
		case "service":
			os.Exit(runServiceCmd(os.Args[2:]))
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runAgent(ctx, os.Args[1:])
}

// configArg : chemin passé par -config / --config, sinon le fichier par défaut.
func configArg(args []string) string {
	for i, a := range args {
		a = strings.TrimLeft(a, "-")
		if a == "config" && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, "config="); ok {
			return v
		}
	}
	return defaultConfig
}

// runAgent est la boucle de l'agent ; elle s'arrête quand ctx est annulé.
func runAgent(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("vigix", flag.ExitOnError)

	interval := fs.Duration("interval", 30*time.Second, i18n.T("intervalle entre deux collectes"))
	once := fs.Bool("once", false, i18n.T("faire une seule collecte puis quitter"))
	asJSON := fs.Bool("json", false, i18n.T("sortie JSON au lieu du texte"))
	dockerSock := fs.String("docker-socket", "", i18n.T("chemin du socket Docker (défaut /var/run/docker.sock)"))
	cfgPath := fs.String("config", defaultConfig, i18n.T("fichier de configuration (cibles, alertes)"))
	showVersion := fs.Bool("version", false, i18n.T("afficher la version"))
	fs.Parse(args)

	if *showVersion {
		fmt.Println("vigix", version)
		return
	}

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf(i18n.T("configuration : %v"), err)
	}
	// L'option --interval l'emporte ; sinon, valeur du fichier (30s par défaut).
	intervalSet := false
	fs.Visit(func(f *flag.Flag) { intervalSet = intervalSet || f.Name == "interval" })
	if !intervalSet {
		*interval = cfg.Interval.Duration
	}

	targetsMod := targets.New(cfg.Targets)
	snmpMod := snmp.New(targetsMod.Snapshot)
	muted := newMuteSet(cfg.Muted)
	pmx, syn := proxmox.New(cfg.Proxmox), synology.New()
	all := []check.Check{
		resources.New("/"),
		docker.New(*dockerSock),
		pmx,
		smart.New(),
		syn,
		updates.New(),
		winsvc.New(cfg.Windows.IgnoreServices),
		hyperv.New(),
		snmpMod,
		targetsMod,
		hostinfo.New(),
		agentself.New(),
	}
	// Contrôle approfondi des sauvegardes (offre Entreprise : le hub filtre selon l'offre).
	var audit *backups.Audit
	if !cfg.Backups.Disabled {
		var srcs []backups.Source
		if pmx.Detect() {
			srcs = append(srcs, backups.SourceFunc(pmx.BackupPoints))
		}
		if syn.Detect() {
			srcs = append(srcs, backups.SourceFunc(syn.BackupPoints))
		}
		if len(srcs) > 0 {
			audit = backups.New(filepath.Join(filepath.Dir(*cfgPath), "backups.json"), cfg.Backups.MaxAge.Duration, srcs...)
			all = append(all, audit)
		}
	}
	// Protect tourne sur l'agent qui répond pour le site (le hub, ou le maître de
	// la pile pendant une relève), pour ne pas recevoir chaque alerte en double.
	var prot *protect.Protect
	var licRef atomic.Pointer[license.Store] // posée plus bas, lue par le module
	hasFeature := func(f string) bool {
		if l := licRef.Load(); l != nil {
			return l.Status(time.Now()).Has(f)
		}
		return license.Unlocked()
	}
	alone := cfg.Federation.Disabled && !cfg.Hub.Enabled // agent autonome : seul à surveiller
	if !cfg.Protect.Disabled {
		oui, _ := discover.LoadOUI(discover.DefaultOUIPath())
		env := protect.SystemEnv(oui)
		env.Allowed = func() bool { l := licRef.Load(); return l != nil && l.Status(time.Now()).Has("protect") }
		prot = protect.New(filepath.Join(filepath.Dir(*cfgPath), "protect.json"), env)
		prot.NewDeviceAlert = cfg.Protect.NewDeviceAlert
		prot.SetActive(func() bool { return alone || cfg.Hub.Enabled }) // jusqu'à ce que la pile démarre
		all = append(all, prot)
	}
	var active []check.Check
	for _, c := range all {
		if c.Detect() {
			active = append(active, c)
			log.Printf(i18n.T("module actif : %s"), c.Name())
		} else {
			log.Printf(i18n.T("module ignoré (non détecté) : %s"), c.Name())
		}
	}

	notifier := alert.FromConfig(cfg)
	if len(notifier) > 0 {
		log.Printf(i18n.T("alertes actives via %v (après %d échecs consécutifs)"), notifier.Names(), cfg.AlertAfter)
	} else {
		log.Print(i18n.T("alertes désactivées : aucun canal (ntfy, email, telegram, webhooks) dans la configuration"))
	}
	tracker := alert.NewTracker(cfg.AlertAfter)
	tracker.Site = cfg.Site
	incidents := events.New(filepath.Join(filepath.Dir(*cfgPath), "events.json")) // incidents, 90 jours
	diag := diagnose.New(nil)                                                     // cause probable des pannes (offres payantes)
	diag.Uplinks = func() map[string]string { return cfg.Map.Uplinks }
	// Registre du mois pour le rapport mensuel (offre Entreprise).
	rec := report.NewRecorder(filepath.Join(filepath.Dir(*cfgPath), "reports"), cfg.Site)
	rec.Explain = diag.Explain
	monthly := &reports{rec: rec, cfg: cfg.Reports, email: cfg.Email, site: cfg.Site,
		allowed: func() bool { return hasFeature("reports") }}
	defer rec.Flush()

	logStore := startLogs(ctx, cfg, filepath.Dir(*cfgPath))
	flowCol := startFlows(ctx, cfg)
	var logForward *logs.Forwarder
	if logStore != nil { // alertes sur les journaux : un module comme les autres
		active = append(active, logs.Watch(ctx, logStore, logRules(cfg.Logs.Alerts)))
		// Copie vers un serveur syslog ou Graylog (réglée dans la config ou depuis l'appli).
		host, _ := os.Hostname()
		logForward = logs.NewForwarder(cfg.Site, host)
		if f := cfg.Logs.Forward; f != nil {
			if err := logs.Validate(f); err != nil {
				log.Printf(i18n.T("journaux : envoi des journaux ignoré : %v"), err)
			} else {
				logForward.Set(f)
			}
		}
		go logForward.Run(ctx, logStore)
		ch, _ := logStore.Subscribe()
		go diag.Follow(ch)
	}

	store := &api.Store{}
	hist := history.New()
	histPath := filepath.Join(filepath.Dir(*cfgPath), "history.json")
	if err := hist.Load(histPath); err != nil {
		log.Printf(i18n.T("historique sur disque illisible, on repart de zéro : %v"), err)
	}
	var pl *pile
	if cfg.API.Token != "" {
		cert, fp, err := api.EnsureCert(filepath.Dir(*cfgPath))
		if err != nil {
			log.Printf(i18n.T("API locale désactivée : certificat impossible à créer : %v"), err)
		} else {
			hub, opts := setupFederation(ctx, cfg, *cfgPath, fp, store, notifier, *interval)
			upGet, upSet := uplinkStore(*cfgPath, cfg.Map.Uplinks)
			lic := license.Open(filepath.Dir(*cfgPath))
			licRef.Store(lic)
			opts.Feature = func(f string) bool { return lic.Status(time.Now()).Has(f) }
			opts.PublicIP = geo.WatchPublic(ctx, 10*time.Minute, nil).Get
			if hub != nil {
				hub.SetLimit(func() int { return memberLimit(lic) })
			}
			pl = newPile(cfg, *cfgPath, opts.ID, fp, store, hist, tracker, hub, notifier, muted, upGet, lic)
			opts.License = lic
			go lic.RenewLoop(ctx, log.Printf)
			opts.History = hist
			opts.Logs = logStore
			opts.SaveLogCategories = func(r []config.LogCategory) error { return config.SetLogCategories(*cfgPath, r) }
			opts.SaveLanguage = func(l string) error { return config.SetLanguage(*cfgPath, l) }
			if !cfg.Center.Disabled {
				readOnly := cfg.Center.ReadOnly
				opts.Center = api.OpenCenterAuth(filepath.Join(filepath.Dir(*cfgPath), "center.json"), func() bool { return readOnly })
			}
			if logForward != nil {
				opts.LogForward = logForward
				opts.SaveLogForward = func(f *config.LogForward) error { return config.SetLogForward(*cfgPath, f) }
			}
			opts.Flows = flowCol
			opts.Addresses = func() []string { return api.LocalURLs(cfg.API.Listen) }
			opts.Protect = prot
			if prot != nil {
				pl.protect = prot
				prot.SetActive(func() bool { return alone || pl.isMaster() })
			}
			opts.ProtectGuard = func() error { return pl.readOnly() }
			if flowCol != nil && !cfg.Flows.NoGeoIP {
				dir := filepath.Join(filepath.Dir(*cfgPath), "geo")
				opts.Geo = geo.New(dir)
				opts.GeoSeen = geo.OpenSeen(filepath.Join(dir, "seen.json"))
				var home atomic.Pointer[geo.Place]
				if h := homeFromConfig(cfg.Flows.Location); h != nil {
					h.City = cfg.Flows.LocationName
					home.Store(h)
				}
				opts.Home = home.Load
				opts.SetHome = func(p *geo.Place) error {
					loc := ""
					if p != nil {
						loc = fmt.Sprintf("%.4f,%.4f", p.Lat, p.Lon)
					}
					var name string
					if p != nil {
						name = p.City
					}
					if err := config.SetLocation(*cfgPath, loc, name); err != nil {
						return err
					}
					home.Store(p)
					return nil
				}
			}
			opts.LogPeers = func() (*federation.Hub, []federation.Member) {
				hub, _, _, _ := pl.Current()
				if hub == nil {
					return nil, nil
				}
				return hub, hub.Accepted()
			}
			opts.SetAlert = func(chk, target string, alert bool) error {
				if err := pl.readOnly(); err != nil {
					return err
				}
				return setAlert(*cfgPath, targetsMod, muted, chk, target, alert)
			}
			opts.Uplinks = pl.relayUplinks(upGet)
			diag.Uplinks = opts.Uplinks
			opts.Diagnose = diag.Incidents
			opts.Backups = audit
			opts.Reports = monthly
			opts.Events = incidents
			opts.SNMP = &snmpCtl{Poller: snmpMod, path: *cfgPath, targets: targetsMod}
			opts.SetUplink = func(node, parent string) error {
				if err := pl.readOnly(); err != nil {
					return err
				}
				return upSet(node, parent)
			}
			opts.ExtraToken = pl.token
			opts.Stack = pl
			opts.Update = &updater{pile: pl}
			handler := startAPI(cfg, cert, fp, active, store, opts)
			pl.remote = &remote{ctx: ctx, handler: handler, off: cfg.API.NoRemote}
			// Accès distant : canal propre à l'agent ; un membre qui prend le relais
			// passe sur celui de la pile.
			pl.remote.Start(cfg.AppPush)
			go pl.Run(ctx)
		}
	} else {
		log.Print(i18n.T("API locale et fédération désactivées (aucun jeton api.token)"))
	}

	cycle := func() {
		hub, notifier, mutedNow, extra := (*federation.Hub)(nil), notifier, muted, []check.Check(nil)
		if pl != nil {
			hub, notifier, mutedNow, extra = pl.Current()
		}
		results := collect(ctx, append(active, extra...))
		if hub != nil { // le maître ajoute les mesures de tous les agents
			results = append(results, hub.Poll(ctx)...)
		}
		// L'agent qui répond pour le site applique l'offre ; un agent interrogé par
		// son hub transmet tout, le hub (qui porte la licence) décide.
		if hub != nil || cfg.Federation.Disabled {
			results = applyPlan(results, licRef.Load())
		}
		mutedNow.apply(results)
		diag.Observe(results)
		store.Set(results)
		hist.Add(results, time.Now())
		if pl != nil {
			pl.Push(ctx) // copie de l'état sur les agents en attente
		}
		print(results, *asJSON)
		// Interrogé par son hub, l'agent laisse le hub alerter (pas de doublon).
		// Si le hub disparaît, l'agent reprend ses propres alertes.
		managed := hub == nil && store.Managed(3**interval)
		monthly.lead.Store(!managed)
		rec.Observe(results)
		monthly.due(ctx)
		for _, n := range tracker.Update(results) {
			if !n.Recovery && hasFeature("diagnostic") {
				if d := diag.Explain(n.Target); d != "" {
					n.Message = strings.TrimSpace("💡 " + d + "\n" + n.Message)
				}
			}
			incidents.Record(n)
			if managed {
				log.Printf(i18n.T("alerte (envoyée par le hub) : %s — %s"), n.Title, n.Message)
				continue
			}
			log.Printf(i18n.T("alerte : %s — %s"), n.Title, n.Message)
			if err := notifier.Notify(ctx, n); err != nil {
				log.Printf(i18n.T("envoi de l'alerte impossible : %v"), err)
			}
		}
	}

	cycle()
	if *once {
		return
	}
	t := time.NewTicker(*interval)
	defer t.Stop()
	lastSave := time.Now()
	for {
		select {
		case <-ctx.Done():
			log.Println(i18n.T("arrêt de l'agent"))
			_ = hist.Save(histPath)
			return
		case <-t.C:
			cycle()
			if time.Since(lastSave) > 5*time.Minute {
				if err := hist.Save(histPath); err != nil {
					log.Printf(i18n.T("sauvegarde de l'historique impossible : %v"), err)
				}
				lastSave = time.Now()
			}
		}
	}
}

// loadConfig lit la config ; l'absence du fichier par défaut n'est pas une erreur.
func loadConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) && path == defaultConfig {
		return &config.Config{AlertAfter: 3, Interval: config.Duration{Duration: 30 * time.Second}}, nil
	}
	if err == nil {
		log.Printf(i18n.T("configuration : %s (%d cible(s))"), path, len(cfg.Targets))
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
		fmt.Printf("%s [%-8s] %-10s %-26s %s\n", icon(r.Status), r.Status, i18n.T(r.Check), i18n.Target(r.Target), r.Message)
	}
}

// runTestAlert implémente « vigix test-alert » : envoie une notification d'essai.
func runTestAlert(args []string) int {
	fset := flag.NewFlagSet("test-alert", flag.ExitOnError)
	cfgPath := fset.String("config", defaultConfig, i18n.T("fichier de configuration"))
	fset.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("configuration :"), err)
		return 1
	}
	channels := alert.FromConfig(cfg)
	if len(channels) == 0 {
		fmt.Fprintln(os.Stderr, i18n.T("aucun canal d'alerte (ntfy, email, telegram, webhooks) dans"), *cfgPath)
		return 1
	}
	title := i18n.T("🔔 Vigix fonctionne")
	if cfg.Site != "" {
		title = "[" + cfg.Site + "] " + title
	}
	failed := 0
	for i, c := range channels {
		err := c.Notify(context.Background(), alert.Notification{
			Site: cfg.Site, Target: "test", Title: title, Status: check.OK, Recovery: true,
			Message: i18n.T("Ceci est une notification de test. Les alertes arriveront ici."),
		})
		if err != nil {
			failed++
			fmt.Printf(i18n.T("✘ %-9s échec : %v\n"), channels.Names()[i], err)
		} else {
			fmt.Printf(i18n.T("✔ %-9s envoyé\n"), channels.Names()[i])
		}
	}
	if failed > 0 {
		return 1
	}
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
