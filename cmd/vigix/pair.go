package main

import (
	"flag"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"

	"rsc.io/qr"

	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/config"
)

// runPair implémente « vigix pair » : affiche le QR code à scanner avec l'appli.
func runPair(args []string) int {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	path := fs.String("config", defaultConfig, "fichier de configuration")
	addr := fs.String("address", "", "adresse IP à utiliser dans le code (défaut : première adresse du réseau local)")
	fs.Parse(args)

	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if cfg.API.Token == "" {
		fmt.Println("API locale désactivée : relance « vigix setup » pour générer un jeton.")
		return 1
	}
	_, fp, err := api.EnsureCert(filepath.Dir(*path))
	if err != nil {
		fmt.Println("✘ certificat :", err)
		return 1
	}
	ip := *addr
	ips := addrs()
	if ip == "" {
		if len(ips) == 0 {
			fmt.Println("✘ Aucune adresse réseau trouvée : précise --address")
			return 1
		}
		ip = ips[0]
	}
	_, port, _ := net.SplitHostPort(cfg.API.Listen)
	name := cfg.Site
	if name == "" {
		name = api.Hostname()
	}
	q := url.Values{}
	q.Set("u", "https://"+net.JoinHostPort(ip, port))
	q.Set("t", cfg.API.Token)
	q.Set("f", strings.ReplaceAll(fp, ":", ""))
	q.Set("n", name)
	code := "vigix://pair?" + q.Encode()

	c, err := qr.Encode(code, qr.M)
	if err != nil {
		fmt.Println("✘ QR code :", err)
		return 1
	}
	fmt.Println("Scanne ce QR code avec l'appli Vigix (« Connecter mon Vigix ») :")
	fmt.Println()
	printQR(c)
	fmt.Printf("\nSite : %s · adresse : https://%s\n", name, net.JoinHostPort(ip, port))
	if len(ips) > 1 && *addr == "" {
		fmt.Printf("Autres adresses de cette machine : %s (choisir avec --address)\n", strings.Join(ips[1:], ", "))
	}
	fmt.Println("\nSur un PC, colle plutôt ce code dans l'appli :")
	fmt.Println(code)
	fmt.Println("\n⚠ Ce code donne accès à l'état de ton infrastructure : ne le partage pas.")
	return 0
}

// printQR dessine le QR code avec des demi-blocs Unicode (2 modules par caractère en hauteur),
// en clair sur fond sombre comme sur fond clair grâce à une marge blanche.
func printQR(c *qr.Code) {
	const quiet = 2
	n := c.Size
	dark := func(x, y int) bool {
		if x < 0 || y < 0 || x >= n || y >= n {
			return false
		}
		return c.Black(x, y)
	}
	for y := -quiet; y < n+quiet; y += 2 {
		var b strings.Builder
		b.WriteString("  ")
		for x := -quiet; x < n+quiet; x++ {
			top, bottom := dark(x, y), dark(x, y+1)
			switch {
			case !top && !bottom:
				b.WriteString("█")
			case top && !bottom:
				b.WriteString("▄")
			case !top && bottom:
				b.WriteString("▀")
			default:
				b.WriteString(" ")
			}
		}
		fmt.Println(b.String())
	}
}
