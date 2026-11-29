package main

import (
	"flag"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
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
	host, port, _ := net.SplitHostPort(cfg.API.Listen)
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {
		fmt.Printf("✘ L'API n'écoute que sur cette machine (api.listen: %s) : le téléphone ne pourra pas la joindre.\n", cfg.API.Listen)
		fmt.Println("  Mets « listen: \"0.0.0.0:" + port + "\" » dans la configuration, puis redémarre le service.")
		return 1
	}

	// L'API doit tourner, sinon l'appli tombera sur « connection refused ».
	if !apiAlive(port, fp) {
		fmt.Println("✘ L'API de Vigix ne répond pas sur cette machine : le service ne tourne pas,")
		fmt.Println("  ou il a démarré avant la création du jeton. Redémarre-le puis relance « vigix pair » :")
		if runtime.GOOS == "windows" {
			fmt.Println("     vigix service restart")
		} else {
			fmt.Println("     sudo systemctl restart vigix")
			fmt.Println("  En cas d'échec, le journal donne la raison : journalctl -u vigix -n 30")
		}
		return 1
	}

	ip := *addr
	ips := addrs()
	if ip == "" {
		ip = defaultRouteIP() // adresse de la carte qui porte la route par défaut (vmbr0 sur Proxmox)
		if ip == "" && len(ips) > 0 {
			ip = ips[0]
		}
		if ip == "" {
			fmt.Println("✘ Aucune adresse réseau trouvée : précise --address")
			return 1
		}
	}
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
	var others []string
	for _, o := range ips {
		if o != ip {
			others = append(others, o)
		}
	}
	if len(others) > 0 && *addr == "" {
		fmt.Printf("Autres adresses de cette machine : %s (choisir avec --address)\n", strings.Join(others, ", "))
	}
	fmt.Println("\nSur un PC, colle plutôt ce code dans l'appli :")
	fmt.Println(code)
	fmt.Println("\n⚠ Ce code donne accès à l'état de ton infrastructure : ne le partage pas.")
	return 0
}

// apiAlive vérifie que l'API locale répond (certificat attendu compris).
func apiAlive(port, fp string) bool {
	resp, err := federation.PinnedClient(fp, 5*time.Second).Get("https://127.0.0.1:" + port + "/api/health")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

// defaultRouteIP renvoie l'adresse locale utilisée pour sortir du réseau
// (aucun paquet n'est envoyé : seule la table de routage est consultée).
func defaultRouteIP() string {
	conn, err := net.Dial("udp4", "192.0.2.1:9") // adresse de documentation, jamais contactée
	if err != nil {
		return ""
	}
	defer conn.Close()
	ip := conn.LocalAddr().(*net.UDPAddr).IP
	if ip.IsLoopback() {
		return ""
	}
	return ip.String()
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
