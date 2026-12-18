package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// runHubCmd implémente « vigix hub list|accept|remove » en interrogeant l'API du hub local.
func runHubCmd(args []string) int {
	fs := flag.NewFlagSet("hub", flag.ExitOnError)
	path := fs.String("config", defaultConfig, i18n.T("fichier de configuration"))
	fs.Parse(flagsFirst(args))
	args = fs.Args()
	if len(args) == 0 {
		args = []string{"list"}
	}

	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if args[0] == "revoke-center" {
		n, err := api.OpenCenterAuth(filepath.Join(filepath.Dir(*path), "center.json"), nil).RevokeAll()
		if err != nil {
			fmt.Println("✘", err)
			return 1
		}
		fmt.Printf(i18n.T("✔ Accès retiré à %d Vigix Center. Pour en suivre à nouveau ce site, un Center devra être réenrôlé.\n"), n)
		return 0
	}
	if !cfg.Hub.Enabled || cfg.API.Token == "" {
		fmt.Println(i18n.T("Cet agent n'est pas le hub du site (hub.enabled et api.token nécessaires)."))
		return 1
	}
	_, fp, err := api.EnsureCert(filepath.Dir(*path))
	if err != nil {
		fmt.Println(i18n.T("✘ certificat :"), err)
		return 1
	}
	_, port, _ := net.SplitHostPort(cfg.API.Listen)
	base := "https://127.0.0.1:" + port
	client := federation.PinnedClient(fp, 10*time.Second)
	call := func(method, p string) (*http.Response, error) {
		req, _ := http.NewRequest(method, base+p, nil)
		req.Header.Set("Authorization", "Bearer "+cfg.API.Token)
		return client.Do(req)
	}

	switch args[0] {
	case "list":
		resp, err := call("GET", "/api/agents")
		if err != nil {
			fmt.Println(i18n.T("✘ Hub injoignable (le service Vigix tourne-t-il ?) :"), err)
			return 1
		}
		defer resp.Body.Close()
		var list []federation.Member
		json.NewDecoder(resp.Body).Decode(&list)
		if len(list) == 0 {
			fmt.Println(i18n.T("Aucun agent pour l'instant. Installe Vigix sur une autre machine du réseau : il se présentera ici."))
			return 0
		}
		fmt.Printf("%-18s %-20s %-10s %s\n", i18n.T("IDENTIFIANT"), "MACHINE", i18n.T("ÉTAT"), i18n.T("ADRESSE"))
		for _, m := range list {
			fmt.Println(m.String())
			if m.LastError != "" {
				fmt.Printf("%18s ↳ %s\n", "", m.LastError)
			}
		}
		return 0
	case "accept", "remove":
		if len(args) < 2 {
			fmt.Printf(i18n.T("usage : vigix hub %s <identifiant ou nom de machine>\n"), args[0])
			return 1
		}
		method, p := "POST", "/api/agents/"+args[1]+"/accept"
		if args[0] == "remove" {
			method, p = "DELETE", "/api/agents/"+args[1]
		}
		resp, err := call(method, p)
		if err != nil {
			fmt.Println(i18n.T("✘ Hub injoignable :"), err)
			return 1
		}
		defer resp.Body.Close()
		var m federation.Member
		json.NewDecoder(resp.Body).Decode(&m)
		if resp.StatusCode != http.StatusOK {
			fmt.Printf(i18n.T("✘ Agent %q introuvable (vigix hub list)\n"), args[1])
			return 1
		}
		if args[0] == "accept" {
			fmt.Printf(i18n.T("✔ %s validé : le hub l'interroge dès le prochain cycle.\n"), m.Host)
		} else {
			fmt.Printf(i18n.T("✔ %s retiré du hub.\n"), m.Host)
		}
		return 0
	}
	fmt.Println(i18n.T("usage : vigix hub [list | accept <agent> | remove <agent> | revoke-center]"))
	return 1
}

// flagsFirst place les options avant les arguments, pour accepter
// « vigix hub accept nas --config x » comme « vigix hub --config x accept nas ».
func flagsFirst(args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if !containsEq(a) && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		rest = append(rest, a)
	}
	return append(flags, rest...)
}

func containsEq(s string) bool {
	for _, c := range s {
		if c == '=' {
			return true
		}
	}
	return false
}
