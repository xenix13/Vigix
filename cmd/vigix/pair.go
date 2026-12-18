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

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/federation"
	"github.com/xenix13/vigix/internal/i18n"
)

// runPair implémente « vigix pair » : affiche le QR code à scanner avec l'appli.
func runPair(args []string) int {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	path := fs.String("config", defaultConfig, i18n.T("fichier de configuration"))
	addr := fs.String("address", "", i18n.T("adresse IP à utiliser dans le code (défaut : première adresse du réseau local)"))
	fs.Parse(args)

	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Println("✘", err)
		return 1
	}
	if cfg.API.Token == "" {
		fmt.Println(i18n.T("API locale désactivée : relance « vigix setup » pour générer un jeton."))
		return 1
	}
	_, fp, err := api.EnsureCert(filepath.Dir(*path))
	if err != nil {
		fmt.Println(i18n.T("✘ certificat :"), err)
		return 1
	}
	// Canal de notifications chiffrées vers l'appli : créé au premier appairage s'il manque.
	if cfg.AppPush.Topic == "" {
		created, err := config.EnsureAppPush(*path, alert.RandomTopic(), alert.RandomKey())
		if err != nil {
			fmt.Println(i18n.T("✘ Activation des notifications de l'appli impossible :"), err)
			return 1
		}
		if created {
			fmt.Println(i18n.T("✔ Notifications vers l'appli Vigix activées (canal chiffré)."))
			restartService()
			time.Sleep(3 * time.Second) // laisse l'API redémarrer avant la vérification
		}
		if cfg, err = config.Load(*path); err != nil {
			fmt.Println("✘", err)
			return 1
		}
	}

	host, port, _ := net.SplitHostPort(cfg.API.Listen)
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {
		fmt.Printf(i18n.T("✘ L'API n'écoute que sur cette machine (api.listen: %s) : le téléphone ne pourra pas la joindre.\n"), cfg.API.Listen)
		fmt.Println(i18n.T("  Mets « listen: \"0.0.0.0:") + port + i18n.T("\" » dans la configuration, puis redémarre le service."))
		return 1
	}

	// L'API doit tourner, sinon l'appli tombera sur « connection refused ».
	if !apiAlive(port, fp) {
		fmt.Println(i18n.T("✘ L'API de Vigix ne répond pas sur cette machine : le service ne tourne pas,"))
		fmt.Println(i18n.T("  ou il a démarré avant la création du jeton. Redémarre-le puis relance « vigix pair » :"))
		if runtime.GOOS == "windows" {
			fmt.Println("     vigix service restart")
		} else {
			fmt.Println("     sudo systemctl restart vigix")
			fmt.Println(i18n.T("  En cas d'échec, le journal donne la raison : journalctl -u vigix -n 30"))
		}
		return 1
	}

	ip := *addr
	cands := pairCandidates()
	if ip == "" {
		ip = defaultRouteIP() // adresse de la carte qui porte la route par défaut (vmbr0 sur Proxmox)
		if ip == "" && len(cands) > 0 {
			ip = cands[0].IP
		}
		if ip == "" {
			fmt.Println(i18n.T("✘ Aucune adresse réseau trouvée : précise --address"))
			return 1
		}
	}
	// Adresses de secours : l'appli les essaie si la principale ne répond pas (VPN, autre réseau).
	var alts []string
	var altLabels []string
	for _, c := range cands {
		if c.IP != ip {
			alts = append(alts, "https://"+net.JoinHostPort(c.IP, port))
			altLabels = append(altLabels, c.IP+" ("+c.Label+")")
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
	if len(alts) > 0 {
		q.Set("a", strings.Join(alts, ","))
	}
	q.Set("ps", cfg.AppPush.Server)
	q.Set("pt", cfg.AppPush.Topic)
	q.Set("pk", cfg.AppPush.Key)
	code := "vigix://pair?" + q.Encode()

	c, err := qr.Encode(code, qr.M)
	if err != nil {
		fmt.Println(i18n.T("✘ QR code :"), err)
		return 1
	}
	fmt.Println(i18n.T("Scanne ce QR code avec l'appli Vigix (« Connecter mon Vigix ») :"))
	fmt.Println()
	printQR(c)
	fmt.Printf(i18n.T("\nSite : %s · adresse : https://%s\n"), name, net.JoinHostPort(ip, port))
	if len(altLabels) > 0 {
		fmt.Printf(i18n.T("Adresses de secours incluses : %s\n"), strings.Join(altLabels, ", "))
		fmt.Println(i18n.T("(l'appli les essaie si l'adresse principale ne répond pas, par exemple hors de chez toi via le VPN)"))
	}
	fmt.Println(i18n.T("\nSur un PC, colle plutôt ce code dans l'appli :"))
	fmt.Println(code)
	fmt.Println(i18n.T("\n⚠ Ce code donne accès à l'état de ton infrastructure : ne le partage pas."))
	return 0
}

type candidate struct{ IP, Label string }

// Interfaces internes, inutiles pour joindre le hub depuis l'appli.
var skipPairIfaces = []string{"docker", "br-", "veth", "virbr", "lxcbr", "cni", "flannel", "fwbr", "fwln", "fwpr", "tap"}

// pairCandidates liste les adresses IPv4 utiles de la machine, VPN repérés.
func pairCandidates() []candidate {
	var out []candidate
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		skip := false
		for _, p := range skipPairIfaces {
			if strings.HasPrefix(ifc.Name, p) {
				skip = true
			}
		}
		if skip {
			continue
		}
		label := i18n.T("réseau local, ") + ifc.Name
		switch {
		case ifc.Name == "wt0" || strings.HasPrefix(ifc.Name, "netbird"):
			label = "VPN NetBird"
		case strings.HasPrefix(ifc.Name, "tailscale"):
			label = "VPN Tailscale"
		case strings.HasPrefix(ifc.Name, "wg") || strings.HasPrefix(ifc.Name, "tun"):
			label = "VPN " + ifc.Name
		}
		as, _ := ifc.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				out = append(out, candidate{n.IP.String(), label})
			}
		}
	}
	return out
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
