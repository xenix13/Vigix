package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/xenix13/vigix/internal/center"
	"github.com/xenix13/vigix/internal/i18n"
)

// centerDir : dossier de Vigix Center (état chiffré et sa clé).
var centerDir = func() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Vigix Center")
	}
	return "/var/lib/vigix-center"
}()

// runCenterCmd implémente « vigix center login|logout|run|sites|service ».
func runCenterCmd(args []string) int {
	if len(args) == 0 {
		args = []string{"help"}
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("center", flag.ExitOnError)
	dir := fs.String("dir", centerDir, i18n.T("dossier de Vigix Center"))
	listen := fs.String("listen", "127.0.0.1:9200", i18n.T("adresse de l'interface web"))
	server := fs.String("server", center.AccountsURL, i18n.T("serveur de comptes Vigix"))
	lang := fs.String("lang", "", i18n.T("langue de Center : fr ou en"))
	fs.Parse(rest)

	store, err := center.OpenStore(*dir)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	c, err := center.New(store, "Vigix Center "+center.Hostname())
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if l := c.Language(); l != "" {
		i18n.Set(l)
	}
	if *lang != "" {
		c.SetLanguage(*lang)
	}

	switch sub {
	case "login":
		if *server == "" {
			fmt.Println(i18n.T("✘ Serveur de comptes inconnu : précise --server https://…"))
			return 1
		}
		in := bufio.NewReader(os.Stdin)
		fmt.Print(i18n.T("E-mail du compte Vigix : "))
		email, _ := in.ReadString('\n')
		fmt.Print(i18n.T("Mot de passe : "))
		var pw []byte
		if term.IsTerminal(int(os.Stdin.Fd())) {
			pw, err = term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
		} else {
			var line string
			line, err = in.ReadString('\n')
			pw = []byte(strings.TrimRight(line, "\r\n"))
		}
		if err != nil && len(pw) == 0 {
			fmt.Println("✘", err)
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		acc, err := center.Login(ctx, *server, email, string(pw))
		if err != nil {
			fmt.Println("✘", err)
			return 1
		}
		if err := c.SetAccount(acc); err != nil {
			fmt.Println("✘", err)
			return 1
		}
		fmt.Printf(i18n.T("✔ Center relié au compte %s.\n"), acc.Email)
		c.Sync(ctx)
		for _, v := range c.Views() {
			if v.Error != "" {
				fmt.Printf("  ✘ %s : %s\n", v.Name, v.Error)
			} else {
				fmt.Printf(i18n.T("  ✔ %s suivi\n"), v.Name)
			}
		}
		return 0
	case "logout":
		c.SetAccount(nil)
		fmt.Println(i18n.T("✔ Center délié du compte. Les jetons de Center restent sur les hubs : retire-les avec « vigix hub revoke-center » sur chaque site si besoin."))
		return 0
	case "sites":
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		c.Sync(ctx)
		c.PollAll(ctx)
		views := c.Views()
		if len(views) == 0 {
			fmt.Println(i18n.T("Aucun site suivi. Relie Center au compte : vigix center login"))
		}
		for _, v := range views {
			msg := v.Error
			if msg == "" {
				msg = fmt.Sprintf("%d OK · %d ⚠ · %d ✘", v.OK, v.Warn, v.Crit)
			}
			fmt.Printf("%-10s %-28s %s\n", v.State, v.Name, msg)
		}
		return 0
	case "run":
		if c.Account() == nil {
			fmt.Println(i18n.T("✘ Center n'est relié à aucun compte : vigix center login"))
			return 1
		}
		return runCenter(c, *listen)
	case "service":
		return runCenterService(rest)
	}
	fmt.Println(i18n.T("usage : vigix center [login | logout | sites | run | service install|uninstall] [--listen 127.0.0.1:9200] [--lang en]"))
	return 1
}

func runCenter(c *center.Center, listen string) int {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		// Étape 1 : pas encore de comptes dans l'interface, elle reste sur cette machine.
		fmt.Println(i18n.T("✘ Pour l'instant, l'interface de Center n'écoute que sur cette machine (127.0.0.1) : les comptes et la double authentification arrivent à l'étape suivante."))
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: listen, Handler: c.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	go c.Run(ctx)
	log.Printf(i18n.T("Vigix Center : interface sur http://%s"), listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
		return 1
	}
	return 0
}

const centerUnit = `[Unit]
Description=Vigix Center
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=%s center run
Restart=on-failure
RestartSec=5
User=vigix-center
Group=vigix-center
ReadWritePaths=/var/lib/vigix-center
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
`

// runCenterService installe Center en service systemd, sans droits d'administration.
func runCenterService(args []string) int {
	if runtime.GOOS != "linux" {
		fmt.Println(i18n.T("Le service Windows de Vigix Center arrive à l'étape suivante ; en attendant : vigix center run"))
		return 1
	}
	const unit = "/etc/systemd/system/vigix-center.service"
	action := ""
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "install":
		exe, _ := os.Executable()
		// Compte de service dédié, sans connexion ni droits d'administration.
		if _, err := exec.Command("id", "-u", "vigix-center").Output(); err != nil {
			if out, err := exec.Command("useradd", "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", "vigix-center").CombinedOutput(); err != nil {
				fmt.Println("✘ useradd :", strings.TrimSpace(string(out)))
				return 1
			}
		}
		os.MkdirAll(centerDir, 0o700)
		exec.Command("chown", "-R", "vigix-center:vigix-center", centerDir).Run()
		if err := os.WriteFile(unit, []byte(fmt.Sprintf(centerUnit, exe)), 0o644); err != nil {
			fmt.Println("✘", err)
			return 1
		}
		fmt.Println(i18n.T("✔ Service vigix-center créé (compte de service sans droits, état dans /var/lib/vigix-center)."))
		fmt.Println(i18n.T("  Relie-le au compte, puis démarre-le : sudo vigix center login && sudo systemctl enable --now vigix-center"))
		return 0
	case "uninstall":
		os.Remove(unit)
		fmt.Println(i18n.T("✔ Service vigix-center supprimé : sudo systemctl daemon-reload"))
		return 0
	}
	fmt.Println(i18n.T("usage : vigix center service install|uninstall"))
	return 1
}
