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
	fs.Parse(args)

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
	hosts, err := discover.Scan(ctx, discover.Options{Subnets: nets, Timeout: *timeout, Workers: *workers})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan interrompu :", err)
	}

	fmt.Printf("\n%d appareil(s) trouvé(s) en %s\n\n", len(hosts), time.Since(start).Round(time.Second))
	fmt.Printf("%-16s %-18s %-18s %-28s %s\n", "IP", "MAC", "RÔLE", "NOM", "PORTS")
	for _, h := range hosts {
		ports := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(h.Ports)), ","), "[]")
		fmt.Printf("%-16s %-18s %-18s %-28s %s\n", h.IP, dash(h.MAC), h.Role, dash(h.Name), ports)
	}

	if *output != "" {
		f, err := os.Create(*output)
		if err != nil {
			fmt.Fprintln(os.Stderr, "écriture impossible :", err)
			return 1
		}
		defer f.Close()
		if err := discover.WriteConfig(f, hosts); err != nil {
			fmt.Fprintln(os.Stderr, "écriture impossible :", err)
			return 1
		}
		fmt.Printf("\nConfig écrite dans %s — relis-la et supprime ce que tu ne veux pas surveiller.\n", *output)
	}
	return 0
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
