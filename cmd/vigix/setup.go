package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/discover"
	"github.com/xenix13/vigix/internal/federation"
)

// runSetup implémente « vigix setup » : configuration guidée, sans rien éditer à la main.
func runSetup(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	out := fs.String("config", defaultConfig, "fichier de configuration à écrire")
	yes := fs.Bool("yes", false, "accepter les choix par défaut sans poser de question")
	site := fs.String("site", "", "nom du site ou du client")
	fs.Parse(args)

	in := bufio.NewReader(os.Stdin)
	ask := func(q, def string) string {
		if *yes {
			return def
		}
		if def != "" {
			fmt.Printf("%s [%s] : ", q, def)
		} else {
			fmt.Printf("%s : ", q)
		}
		line, _ := in.ReadString('\n')
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
		return def
	}
	yesNo := func(q string, def bool) bool {
		d := "O/n"
		if !def {
			d = "o/N"
		}
		r := strings.ToLower(ask(q+" ("+d+")", ""))
		if r == "" {
			return def
		}
		return r == "o" || r == "oui" || r == "y" || r == "yes"
	}

	fmt.Println("\n=== Configuration de Vigix ===")
	if _, err := os.Stat(*out); err == nil {
		if !yesNo("Une configuration existe déjà ("+*out+"). La remplacer ? Une copie .bak sera gardée", false) {
			fmt.Println("Configuration existante conservée.")
			return 0
		}
		os.Rename(*out, *out+".bak")
	}

	// 1. Nom du site
	s := discover.Settings{Site: *site}
	if s.Site == "" {
		host, _ := os.Hostname()
		s.Site = ask("Nom du site ou du client (affiché dans les alertes)", host)
	}

	// 2. Rôle dans le site : rejoindre un hub existant, ou devenir le hub
	fmt.Println("\n→ Recherche d'un hub Vigix sur le réseau (5 s)…")
	if hubHost, ok := findHub(5 * time.Second); ok {
		fmt.Printf("  ✔ Hub trouvé : %s. Cet agent lui demandera à le rejoindre au démarrage.\n", hubHost)
		fmt.Println("    Valide-le ensuite sur le hub : vigix hub list, puis vigix hub accept <agent>")
	} else {
		fmt.Println("  Aucun hub trouvé : cet agent devient le hub du site.")
		fmt.Println("  Les prochains agents installés sur le réseau viendront s'y présenter.")
		s.Hub = true
	}

	// 3. Proxmox local : création automatique d'un jeton en lecture seule
	if isProxmoxHost() {
		fmt.Println("\n→ Proxmox VE détecté sur cette machine.")
		if yesNo("Créer automatiquement un accès en lecture seule pour Vigix", true) {
			p, err := createProxmoxToken()
			if err != nil {
				fmt.Println("  ✘ Échec :", err)
				fmt.Println("    Tu pourras l'ajouter plus tard (voir README, section Proxmox).")
			} else {
				s.Proxmox = p
				fmt.Println("  ✔ Utilisateur vigix@pve (rôle PVEAuditor) et jeton créés.")
			}
		}
	}

	// 4. Découverte du réseau
	var hosts []discover.Host
	if yesNo("\nScanner le réseau local pour trouver les appareils à surveiller", true) {
		nets, err := discover.LocalSubnets()
		if err != nil || len(nets) == 0 {
			fmt.Println("  ✘ Aucun réseau détecté, scan ignoré.")
		} else {
			for _, n := range nets {
				fmt.Printf("  Scan de %s…\n", n)
			}
			oui, _ := discover.LoadOUI(discover.DefaultOUIPath())
			if oui == nil {
				if n, err := discover.UpdateOUI(discover.DefaultOUIPath()); err == nil {
					fmt.Printf("  Base des fabricants téléchargée (%d entrées).\n", n)
					oui, _ = discover.LoadOUI(discover.DefaultOUIPath())
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			hosts, _ = discover.Scan(ctx, discover.Options{Subnets: nets, OUI: oui})
			cancel()
			fmt.Printf("  ✔ %d appareil(s) trouvé(s).\n", len(hosts))
			for _, h := range hosts {
				fmt.Printf("     %-16s %-22s %s\n", h.IP, h.Role, dash(h.Name))
			}
		}
	}

	// 5. Notifications : dans l'appli Vigix (canal chiffré), et en option dans l'appli ntfy
	s.AppPushTopic, s.AppPushKey = alert.RandomTopic(), alert.RandomKey()
	if yesNo("\nEnvoyer aussi les alertes vers l'appli ntfy (en plus de l'appli Vigix)", false) {
		s.NtfyURL = "https://ntfy.sh/vigix-" + randomTopic()
	}

	// 6. Jeton de l'API locale (accès de l'appli Vigix)
	s.APIToken = randomToken()

	// 7. Écriture
	os.MkdirAll(filepath.Dir(*out), 0o755)
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "écriture impossible :", err)
		return 1
	}
	err = discover.WriteConfig(f, hosts, s)
	f.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "écriture impossible :", err)
		return 1
	}
	if _, err := config.Load(*out); err != nil {
		fmt.Fprintln(os.Stderr, "configuration générée invalide :", err)
		return 1
	}
	fmt.Printf("\n✔ Configuration écrite dans %s\n", *out)
	restartService()

	if s.NtfyURL != "" {
		topic := strings.TrimPrefix(s.NtfyURL, "https://ntfy.sh/")
		fmt.Println("\n📱 Pour recevoir les alertes :")
		fmt.Println("   1. Installe l'appli « ntfy » (Play Store / App Store)")
		fmt.Println("   2. Appuie sur « + » et abonne-toi au sujet :")
		fmt.Printf("\n        %s\n\n", topic)
		fmt.Println("   Garde ce nom secret : quiconque le connaît peut lire tes alertes.")
		if yesNo("Envoyer une notification de test maintenant (abonne-toi d'abord)", true) {
			err := (&alert.Ntfy{URL: s.NtfyURL}).Notify(context.Background(), alert.Notification{
				Title: "[" + s.Site + "] 🔔 Vigix est prêt", Status: check.OK, Recovery: true,
				Message: "Les alertes de " + s.Site + " arriveront ici.",
			})
			if err != nil {
				fmt.Println("  ✘ Envoi impossible :", err)
			} else {
				fmt.Println("  ✔ Notification envoyée.")
			}
		}
	}
	fmt.Println("\n📱 Appli Vigix : lance « vigix pair » et scanne le QR code affiché.")
	fmt.Println("\nPour ajouter l'e-mail, Telegram ou un webhook : modèles commentés dans", *out)
	return 0
}

// findHub écoute les annonces quelques secondes et renvoie le nom du premier hub entendu.
func findHub(wait time.Duration) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	found := make(chan string, 1)
	go federation.Listen(ctx, "", func(a federation.Announce, from net.IP) {
		if a.Hub {
			select {
			case found <- a.Host + " (" + from.String() + ")":
				cancel()
			default:
			}
		}
	})
	select {
	case h := <-found:
		return h, true
	case <-ctx.Done():
		select {
		case h := <-found:
			return h, true
		default:
			return "", false
		}
	}
}

// restartService recharge l'agent s'il tourne déjà en service, pour qu'il
// prenne la nouvelle configuration (jeton de l'API compris).
func restartService() {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		cmd = exec.Command(exe, "service", "restart")
	} else if _, err := exec.LookPath("systemctl"); err == nil {
		if exec.Command("systemctl", "is-active", "--quiet", "vigix").Run() != nil {
			return // service absent ou arrêté : install.sh le démarrera
		}
		cmd = exec.Command("systemctl", "restart", "vigix")
	} else {
		return
	}
	if cmd.Run() == nil {
		fmt.Println("✔ Service Vigix redémarré avec la nouvelle configuration.")
	}
}

func isProxmoxHost() bool {
	_, err := os.Stat("/etc/pve")
	_, errCmd := exec.LookPath("pveum")
	return err == nil && errCmd == nil
}

// createProxmoxToken crée vigix@pve (rôle PVEAuditor) et un jeton neuf.
// Le secret d'un jeton n'est visible qu'à sa création : un ancien jeton est donc remplacé.
func createProxmoxToken() (*config.Proxmox, error) {
	run := func(args ...string) ([]byte, error) {
		out, err := exec.Command("pveum", args...).CombinedOutput()
		if err != nil {
			return out, fmt.Errorf("pveum %s : %s", strings.Join(args[:2], " "), strings.TrimSpace(string(out)))
		}
		return out, nil
	}
	if out, err := run("user", "add", "vigix@pve", "--comment", "Supervision Vigix"); err != nil &&
		!strings.Contains(string(out), "already exists") {
		return nil, err
	}
	if _, err := run("acl", "modify", "/", "--users", "vigix@pve", "--roles", "PVEAuditor"); err != nil {
		return nil, err
	}
	run("user", "token", "remove", "vigix@pve", "monitoring") // absent la première fois : ignoré
	out, err := run("user", "token", "add", "vigix@pve", "monitoring", "--privsep", "0", "--output-format", "json")
	if err != nil {
		return nil, err
	}
	var tok struct {
		FullID string `json:"full-tokenid"`
		Value  string `json:"value"`
	}
	if err := json.Unmarshal(out, &tok); err != nil || tok.Value == "" {
		return nil, fmt.Errorf("réponse de pveum illisible : %s", strings.TrimSpace(string(out)))
	}
	if tok.FullID == "" {
		tok.FullID = "vigix@pve!monitoring"
	}
	// Accès local : le certificat auto-signé de Proxmox est attendu.
	return &config.Proxmox{URL: "https://127.0.0.1:8006", TokenID: tok.FullID, TokenSecret: tok.Value, InsecureTLS: true}, nil
}

// randomToken génère un jeton d'API de 40 caractères.
func randomToken() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, 40)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// randomTopic génère un nom de sujet ntfy imprévisible (20 caractères).
func randomTopic() string {
	const alphabet = "abcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, 20)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}
