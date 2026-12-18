package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// runCheckConfig implémente « vigix check-config » : valide le fichier et résume ce qu'il active.
func runCheckConfig(args []string) int {
	fs := flag.NewFlagSet("check-config", flag.ExitOnError)
	path := fs.String("config", defaultConfig, i18n.T("fichier à vérifier"))
	fs.Parse(args)

	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println(i18n.T("✘ Configuration invalide"))
		fmt.Println("  ", err)
		if b, rerr := os.ReadFile(*path); rerr == nil {
			for i, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "\t") {
					fmt.Printf(i18n.T("   → ligne %d : contient une tabulation, remplace-la par des espaces\n"), i+1)
				}
			}
		}
		fmt.Println(i18n.T("\nAstuces : indentation avec des espaces (jamais de tabulation), deux espaces par niveau,"))
		fmt.Println(i18n.T("guillemets autour des valeurs contenant « : », « # » ou des caractères spéciaux."))
		return 1
	}

	fmt.Printf(i18n.T("✔ %s est valide\n\n"), *path)
	fmt.Printf(i18n.T("  Site            %s\n"), orDash(cfg.Site))
	fmt.Printf(i18n.T("  Intervalle      %s\n"), cfg.Interval.Duration)
	fmt.Printf(i18n.T("  Alerte après    %d échec(s) consécutif(s)\n"), cfg.AlertAfter)
	channels := alert.FromConfig(cfg).Names()
	if len(channels) == 0 {
		fmt.Println(i18n.T("  Canaux d'alerte aucun ⚠ (les pannes seront seulement écrites dans le journal)"))
	} else {
		fmt.Printf(i18n.T("  Canaux d'alerte %s\n"), strings.Join(channels, ", "))
	}
	if cfg.Proxmox.URL != "" {
		fmt.Printf("  Proxmox         %s (%s)\n", cfg.Proxmox.URL, cfg.Proxmox.TokenID)
	} else {
		fmt.Println("  Proxmox         -")
	}
	fmt.Printf(i18n.T("  Cibles          %d\n"), len(cfg.Targets))

	if info, err := os.Stat(*path); err == nil && runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		fmt.Printf(i18n.T("\n⚠ Le fichier est lisible par d'autres utilisateurs. Protège-le : sudo chmod 600 %s\n"), *path)
	}
	if runtime.GOOS == "windows" {
		fmt.Println(i18n.T("\nPour appliquer les changements : vigix service restart"))
	} else {
		fmt.Println(i18n.T("\nPour appliquer les changements : sudo systemctl restart vigix"))
	}
	return 0
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
