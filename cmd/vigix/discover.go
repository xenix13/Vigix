package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/discover"
)

// runDiscover implémente « vigix discover ».
func runDiscover(args []string) int {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	subnet := fs.String("subnet", "", "réseau(x) à scanner, ex. 192.168.1.0/24 (défaut : réseaux de l'hôte)")
	output := fs.String("output", "", "écrire la config générée dans ce fichier (ex. vigix.yaml)")
	timeout := fs.Duration("timeout", 500*time.Millisecond, "délai par connexion")
	workers := fs.Int("workers", 256, "connexions simultanées")
	ouiFile := fs.String("oui-file", discover.DefaultOUIPath(), "base des fabricants (préfixes MAC)")
	updateOUI := fs.Bool("update-oui", false, "télécharger la base des fabricants depuis l'IEEE puis quitter")
	fs.Parse(args)

	if *updateOUI {
		fmt.Println("Téléchargement de la base IEEE des fabricants…")
		n, err := discover.UpdateOUI(*ouiFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "échec :", err)
			return 1
		}
		fmt.Printf("%d fabricants enregistrés dans %s\n", n, *ouiFile)
		return 0
	}
	oui, err := discover.LoadOUI(*ouiFile)
	if err != nil {
		fmt.Println("(Base des fabricants absente : lance « vigix discover --update-oui » pour identifier les marques.)")
	}

	var nets []*net.IPNet
	if *subnet != "" {
		for _, s := range strings.Split(*subnet, ",") {
			_, n, err := net.ParseCIDR(strings.TrimSpace(s))
			if err != nil {
				fmt.Fprintf(os.Stderr, "réseau invalide %q : %v\n", s, err)
				return 1
			}
			nets = append(nets, n)
		}
	} else {
		var err error
		if nets, err = discover.LocalSubnets(); err != nil || len(nets) == 0 {
			fmt.Fprintln(os.Stderr, "aucun réseau détecté, précise --subnet 192.168.1.0/24")
			return 1
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for _, n := range nets {
		fmt.Printf("Scan de %s…\n", n)
	}
	start := time.Now()
	hosts, err := discover.Scan(ctx, discover.Options{Subnets: nets, Timeout: *timeout, Workers: *workers, OUI: oui})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan interrompu :", err)
	}

	fmt.Printf("\n%d appareil(s) trouvé(s) en %s\n\n", len(hosts), time.Since(start).Round(time.Second))
	fmt.Printf("%-16s %-18s %-22s %-16s %-26s %s\n", "IP", "MAC", "TYPE", "FABRICANT", "NOM", "PORTS")
	for _, h := range hosts {
		ports := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(h.Ports)), ","), "[]")
		fmt.Printf("%-16s %-18s %-22s %-16s %-26s %s\n", h.IP, dash(h.MAC), h.Role, cut(dash(h.Vendor), 16), cut(dash(h.Name), 26), ports)
		if len(h.Hints) > 0 {
			fmt.Printf("%16s ↳ %s\n", "", strings.Join(h.Hints, " · "))
		}
	}

	if *output != "" {
		// 0600 : le fichier contiendra des mots de passe (SMTP, jetons)
		f, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "écriture impossible :", err)
			return 1
		}
		defer f.Close()
		if err := discover.WriteConfig(f, hosts, discover.Settings{}); err != nil {
			fmt.Fprintln(os.Stderr, "écriture impossible :", err)
			return 1
		}
		fmt.Printf("\nConfig écrite dans %s — relis-la et supprime ce que tu ne veux pas surveiller.\n", *output)
	}
	return 0
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
