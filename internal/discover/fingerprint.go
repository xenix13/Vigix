package discover

import (
	"context"
	"crypto/tls"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// webInfo résume ce qu'expose la page d'accueil d'un appareil.
type webInfo struct {
	Title  string
	Server string
	Text   string // titre + en-tête + début de page, en minuscules
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// fetchWeb lit la page d'accueil (HTTP puis HTTPS). Les certificats ne sont pas
// vérifiés : les interfaces d'admin locales sont presque toujours auto-signées,
// et on ne fait que lire la page publique, sans rien envoyer.
func fetchWeb(ctx context.Context, h Host) *webInfo {
	client := &http.Client{
		Timeout:   4 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	var urls []string
	for _, p := range h.Ports {
		switch p {
		case 80:
			urls = append(urls, "http://"+h.IP+"/")
		case 8080:
			urls = append(urls, "http://"+h.IP+":8080/")
		case 443:
			urls = append(urls, "https://"+h.IP+"/")
		}
	}
	for _, u := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Vigix network discovery)")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
		resp.Body.Close()
		w := &webInfo{Server: resp.Header.Get("Server")}
		if m := titleRe.FindSubmatch(body); m != nil {
			w.Title = strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " ")
		}
		w.Text = strings.ToLower(w.Title + " " + w.Server + " " + string(body))
		return w
	}
	return nil
}

// signatures web : motif → type d'appareil (testées dans l'ordre).
var webSignatures = []struct {
	re   *regexp.Regexp
	role string
}{
	{regexp.MustCompile(`\bilo\s?\d?\b|integrated lights-out|idrac|integrated dell remote access|\bipmi\b|supermicro bmc|\bbmc\b|xclarity|megarac`), "Carte de gestion (iLO / iDRAC / IPMI)"},
	{regexp.MustCompile(`access point|point d'acc[eè]s|\bwax\d{3}|\bwac\d{3}|\beap\d{3}|\buap-|unifi ap|aruba instant|ruckus`), "Borne Wi-Fi"},
	{regexp.MustCompile(`freebox|livebox|\bbbox\b|sfr box|fritz!box|internet gateway|\brouter\b|\brouteur\b|edgerouter|mikrotik|routeros|opnsense|pfsense`), "Routeur / box"},
	{regexp.MustCompile(`\bswitch\b|smart managed|\bgs\d{3}[a-z]*\b|\bjgs\d{3}|procurve|catalyst`), "Switch"},
	{regexp.MustCompile(`diskstation|synology|qnap|truenas|unraid|openmediavault|readynas`), "NAS"},
	{regexp.MustCompile(`printer|imprimante|laserjet|officejet|deskjet|epson|brother|lexmark|kyocera|xerox`), "Imprimante"},
	{regexp.MustCompile(`camera|caméra|\bnvr\b|hikvision|dahua|reolink|\bipcam`), "Caméra"},
	{regexp.MustCompile(`rd web access|remote desktop web|rdweb`), "Serveur RDS (RD Web)"},
	{regexp.MustCompile(`proxmox virtual environment`), "Proxmox"},
	{regexp.MustCompile(`home assistant`), "Home Assistant"},
	{regexp.MustCompile(`\bups\b|onduleur|powerchute|network management card`), "Onduleur"},
}

func roleFromWeb(w *webInfo) string {
	if w == nil {
		return ""
	}
	for _, s := range webSignatures {
		if s.re.MatchString(w.Text) {
			return s.role
		}
	}
	return ""
}

// fingerprintAll lit la page web des appareils qui en exposent une.
func fingerprintAll(ctx context.Context, hosts []Host) map[string]*webInfo {
	out := map[string]*webInfo{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	for _, h := range hosts {
		wg.Add(1)
		go func(h Host) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if w := fetchWeb(ctx, h); w != nil {
				mu.Lock()
				out[h.IP] = w
				mu.Unlock()
			}
		}(h)
	}
	wg.Wait()
	return out
}
