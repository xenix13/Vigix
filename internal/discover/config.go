package discover

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// alertTemplate propose tous les canaux d'alerte, commentés.
const alertTemplate = `# Nom du site ou du client, affiché au début de chaque alerte :
# site: "Maison"

# alert_after: 3   # échecs consécutifs avant d'alerter

# Proxmox VE : jeton d'API en lecture seule (voir README).
# proxmox:
#   url: https://192.168.1.10:8006
#   token_id: "vigix@pve!monitoring"
#   token_secret: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
#   insecure_tls: true   # certificat auto-signé par défaut sur Proxmox

# --- Canaux d'alerte : décommente ceux que tu veux (plusieurs possibles) ---

# Appli ntfy (Android / iOS) : choisis un nom de sujet long et secret.
# ntfy:
#   url: https://ntfy.sh/vigix-change-moi-par-un-nom-secret

# E-mail par ton serveur SMTP (587 = STARTTLS, 465 = TLS).
# email:
#   host: smtp.exemple.fr
#   port: 587
#   username: alertes@exemple.fr
#   password: "mot-de-passe-d-application"
#   to: [admin@exemple.fr]

# Telegram : crée un bot avec @BotFather, puis récupère ton chat_id.
# telegram:
#   token: "123456:ABC..."
#   chat_id: "123456789"

# Webhooks : Discord, Slack ou JSON générique (Home Assistant, n8n...).
# webhooks:
#   - url: https://discord.com/api/webhooks/...
#     format: discord

`

// alertTemplateEN : alertTemplate en anglais.
const alertTemplateEN = `# Site or client name, shown at the start of every alert:
# site: "Home"

# alert_after: 3   # consecutive failures before alerting

# Proxmox VE: read-only API token (see the documentation).
# proxmox:
#   url: https://192.168.1.10:8006
#   token_id: "vigix@pve!monitoring"
#   token_secret: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
#   insecure_tls: true   # self-signed certificate by default on Proxmox

# --- Alert channels: uncomment the ones you want (several allowed) ---

# ntfy app (Android / iOS): choose a long, secret topic name.
# ntfy:
#   url: https://ntfy.sh/vigix-replace-me-with-a-secret-name

# Email through your SMTP server (587 = STARTTLS, 465 = TLS).
# email:
#   host: smtp.example.com
#   port: 587
#   username: alerts@example.com
#   password: "app-password"
#   to: [admin@example.com]

# Telegram: create a bot with @BotFather, then get your chat_id.
# telegram:
#   token: "123456:ABC..."
#   chat_id: "123456789"

# Webhooks: Discord, Slack or generic JSON (Home Assistant, n8n...).
# webhooks:
#   - url: https://discord.com/api/webhooks/...
#     format: discord

`

// Settings sont les réglages déjà connus (fournis par « vigix setup »).
// Ce qui est vide reste proposé en commentaire.
type Settings struct {
	Site                     string
	Language                 string // langue des messages : fr ou en
	NtfyURL                  string
	Proxmox                  *config.Proxmox
	APIToken                 string
	AppPushTopic, AppPushKey string // notifications chiffrées vers l'appli
	Hub                      bool   // cet agent devient le hub du site
}

// WriteConfig écrit une config vigix.yaml listant les appareils trouvés.
// Chaque cible est surveillée par ping et, si des ports sont ouverts, par TCP.
func WriteConfig(w io.Writer, hosts []Host, s Settings) error {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("# Généré par Vigix le %s\n"), time.Now().Format("02/01/2006 15:04"))
	b.WriteString(i18n.T("# Supprime les cibles à ne pas surveiller et renomme-les à ta convenance.\n"))
	b.WriteString(i18n.T("# Chaque cible est vérifiée sur ses ports TCP (ou par ping si aucun port),\n"))
	b.WriteString(i18n.T("# et tu peux ajouter des pages à tester : urls: [\"https://192.168.1.10:8006\"]\n\n"))
	if s.Site != "" {
		fmt.Fprintf(&b, "site: %s\n", strconv.Quote(s.Site))
	}
	if s.Language != "" {
		fmt.Fprintf(&b, i18n.T("language: %s   # langue des messages, alertes et rapports (fr ou en)\n"), s.Language)
	}
	if s.NtfyURL != "" {
		fmt.Fprintf(&b, "ntfy:\n  url: %s\n", strconv.Quote(s.NtfyURL))
	}
	if p := s.Proxmox; p != nil {
		fmt.Fprintf(&b, "proxmox:\n  url: %s\n  token_id: %s\n  token_secret: %s\n  insecure_tls: %t\n",
			strconv.Quote(p.URL), strconv.Quote(p.TokenID), strconv.Quote(p.TokenSecret), p.InsecureTLS)
	}
	if s.APIToken != "" {
		fmt.Fprintf(&b, i18n.T("api:\n  listen: \"0.0.0.0:9100\"\n  token: %s   # accès de l'appli Vigix : garde-le secret\n"), strconv.Quote(s.APIToken))
	}
	if s.AppPushTopic != "" {
		fmt.Fprintf(&b, i18n.T("app_push:   # notifications chiffrées vers l'appli Vigix\n  server: \"https://ntfy.sh\"\n  topic: %s\n  key: %s\n"),
			strconv.Quote(s.AppPushTopic), strconv.Quote(s.AppPushKey))
	}
	if s.Hub {
		b.WriteString(i18n.T("hub:\n  enabled: true   # cet agent rassemble les autres agents du site\n"))
	}
	if s.Site != "" || s.NtfyURL != "" || s.Proxmox != nil || s.APIToken != "" || s.Hub || s.AppPushTopic != "" {
		b.WriteString("\n")
	}
	if i18n.Lang() == "en" {
		b.WriteString(alertTemplateEN)
	} else {
		b.WriteString(alertTemplate)
	}
	b.WriteString("targets:\n")
	for _, h := range hosts {
		name := h.Name
		if name == "" {
			name = h.Role + " " + h.IP
		}
		fmt.Fprintf(&b, "  - name: %s\n", strconv.Quote(name))
		fmt.Fprintf(&b, "    address: %s\n", h.IP)
		if h.MAC != "" {
			fmt.Fprintf(&b, "    mac: %s\n", strconv.Quote(h.MAC))
		}
		fmt.Fprintf(&b, "    role: %s\n", strconv.Quote(h.Role))
		if h.Vendor != "" {
			fmt.Fprintf(&b, "    vendor: %s\n", strconv.Quote(h.Vendor))
		}
		if len(h.Hints) > 0 {
			fmt.Fprintf(&b, i18n.T("    # indices : %s\n"), strings.Join(h.Hints, " · "))
		}
		switch {
		case Nomadic(h):
			b.WriteString(i18n.T("    alert: false   # appareil souvent éteint ou absent : surveillé, sans alerte\n"))
		case !config.HostRole(h.Role):
			b.WriteString(i18n.T("    alert: false   # pas un hôte : surveillé, sans alerte (activable dans l'appli)\n"))
		}
		if len(h.Ports) > 0 {
			ps := make([]string, len(h.Ports))
			for i, p := range h.Ports {
				ps[i] = strconv.Itoa(p)
			}
			fmt.Fprintf(&b, "    ports: [%s]\n", strings.Join(ps, ", "))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
