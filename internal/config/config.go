// Package config lit le fichier vigix.yaml.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/xenix13/vigix/internal/i18n"
)

// Config est le contenu de vigix.yaml.
type Config struct {
	Site       string     `yaml:"site"`     // nom du site ou du client, préfixe des alertes
	Language   string     `yaml:"language"` // langue des messages, alertes et rapports : fr (défaut) ou en
	Interval   Duration   `yaml:"interval"` // intervalle entre deux collectes (défaut 30s)
	Ntfy       Ntfy       `yaml:"ntfy"`
	Email      Email      `yaml:"email"`
	Telegram   Telegram   `yaml:"telegram"`
	AppPush    AppPush    `yaml:"app_push"`
	Webhooks   []Webhook  `yaml:"webhooks"`
	AlertAfter int        `yaml:"alert_after"` // échecs consécutifs avant alerte (défaut 3)
	Muted      []string   `yaml:"muted"`       // éléments sans alerte : « module|élément » (réglés depuis l'appli)
	Proxmox    Proxmox    `yaml:"proxmox"`
	Windows    Windows    `yaml:"windows"`
	API        API        `yaml:"api"`
	Hub        Hub        `yaml:"hub"`
	Center     CenterOpts `yaml:"center"`
	Federation Federation `yaml:"federation"`
	Targets    []Target   `yaml:"targets"`
	Map        Map        `yaml:"map"`
	Stack      Stack      `yaml:"stack"`
	Logs       Logs       `yaml:"logs"`
	Flows      Flows      `yaml:"flows"`
	Protect    Protect    `yaml:"protect"`
	Backups    Backups    `yaml:"backups"`
	Reports    Reports    `yaml:"reports"`
}

// Flows règle la mesure des échanges réseau (points animés de la carte).
// Protect : surveillance du réseau local (sur le hub uniquement).
type Protect struct {
	Disabled bool `yaml:"disabled"`
	// NewDeviceAlert : un nouvel appareil sur le réseau déclenche une alerte
	// (par défaut : simple information, visible dans l'écran Sécurité).
	NewDeviceAlert bool `yaml:"new_device_alert,omitempty"`
}

type Flows struct {
	Disabled bool   `yaml:"disabled"`
	NetFlow  string `yaml:"netflow,omitempty"` // écoute NetFlow v5/v9/IPFIX (ex. « :2055 ») envoyé par la passerelle
	// GeoIP : base DB-IP Lite téléchargée chaque mois pour la carte du monde (défaut : activée).
	NoGeoIP bool `yaml:"no_geoip,omitempty"`
	// NoConntrackRule : ne pas ajouter la règle de comptage nftables / iptables qui
	// active la table de connexions de Linux (sans elle, flux de la machine invisibles
	// si aucun pare-feu ne l'utilise déjà).
	NoConntrackRule bool `yaml:"no_conntrack_rule,omitempty"`
	// Location : position du site « latitude,longitude » (sinon déduite de l'adresse publique).
	Location string `yaml:"location,omitempty"`
	// LocationName : nom affiché pour cette position (ex. « Rennes »).
	LocationName string `yaml:"location_name,omitempty"`
}

// Logs règle la collecte des journaux (journald, journaux Windows, syslog reçu).
type Logs struct {
	Disabled      bool     `yaml:"disabled"`
	RetentionDays int      `yaml:"retention_days"`             // défaut 7
	MaxMB         int      `yaml:"max_mb"`                     // place maximale sur disque, défaut 256
	Syslog        string   `yaml:"syslog,omitempty"`           // écoute syslog UDP (ex. « :514 ») pour les box, switchs, NAS
	Windows       []string `yaml:"windows_channels,omitempty"` // défaut System, Application, Security
	Debug         bool     `yaml:"debug"`                      // garder aussi les messages de débogage
	// Alerts : règles d'alerte sur les journaux. Absentes : règles par défaut
	// (message critique, échecs de connexion répétés, sauvegarde échouée).
	Alerts []LogAlert `yaml:"alerts,omitempty"`
	// Forward : copie des journaux vers un serveur syslog ou Graylog.
	Forward *LogForward `yaml:"forward,omitempty"`
	// Categories : règles de classement ajoutées par l'utilisateur (avant le classement automatique).
	Categories []LogCategory `yaml:"categories,omitempty"`
}

// LogCategory : range dans Category les lignes qui correspondent à chaque critère
// renseigné (au moins un mot clé, un des numéros d'événement, une des sources).
type LogCategory struct {
	Category string   `yaml:"category" json:"category"`
	Keywords []string `yaml:"keywords,omitempty" json:"keywords,omitempty"`
	EventIDs []string `yaml:"event_ids,omitempty" json:"event_ids,omitempty"`
	Sources  []string `yaml:"sources,omitempty" json:"sources,omitempty"`
}

// LogForward : copie des journaux vers un serveur syslog (NAS, rsyslog, SIEM…) ou Graylog (GELF).
type LogForward struct {
	// Format : syslog (RFC 5424), syslog-bsd (RFC 3164, serveurs anciens) ou gelf (Graylog).
	// Absent : gelf (réglages enregistrés avant l'arrivée du syslog).
	Format   string `yaml:"format,omitempty" json:"format,omitempty"`
	Host     string `yaml:"host" json:"host"`
	Port     int    `yaml:"port,omitempty" json:"port,omitempty"`         // défaut 514 (syslog), 6514 (syslog TLS), 12201 (GELF)
	Protocol string `yaml:"protocol,omitempty" json:"protocol,omitempty"` // udp (défaut), tcp, tls
	// MinLevel : niveau minimum envoyé : erreur, avertissement, info (défaut), debug.
	MinLevel string `yaml:"min_level,omitempty" json:"min_level,omitempty"`
	Disabled bool   `yaml:"disabled,omitempty" json:"disabled,omitempty"`
}

// LogAlert prévient quand assez de lignes correspondent sur une période.
type LogAlert struct {
	Name      string   `yaml:"name"`
	Query     string   `yaml:"query,omitempty"`     // recherche, comme dans l'appli (niveau:, hôte:, mots…)
	Any       []string `yaml:"any,omitempty"`       // au moins un de ces textes (insensible à la casse)
	Threshold int      `yaml:"threshold,omitempty"` // lignes nécessaires (défaut 1)
	Window    Duration `yaml:"window,omitempty"`    // période observée (défaut 15 min)
	Warning   bool     `yaml:"warning,omitempty"`   // avertissement au lieu de critique
	Disabled  bool     `yaml:"disabled,omitempty"`
}

// Stack règle la pile d'agents (maître et secours, comme un stack de switchs).
type Stack struct {
	// NoPreempt : quand le maître revient après une panne, il reste en attente
	// au lieu de reprendre la main (défaut : il la reprend).
	NoPreempt bool `yaml:"no_preempt"`
}

// Hub : cet agent rassemble les autres agents du site et envoie les alertes pour tous.
type Hub struct {
	Enabled bool `yaml:"enabled"`
}

// CenterOpts : ce que ce site permet aux Vigix Center qui le suivent.
type CenterOpts struct {
	ReadOnly bool `yaml:"read_only"` // Center ne peut que lire
	Disabled bool `yaml:"disabled"`  // aucun Center admis
}

// Map complète la carte du réseau dessinée par l'appli.
type Map struct {
	// Uplinks : « appareil: équipement sur lequel il est branché » (vue physique).
	// Les switchs ne disent pas qui est branché où : c'est toi qui l'indiques,
	// depuis l'appli ou ici. Les noms sont ceux affichés dans l'appli.
	Uplinks map[string]string `yaml:"uplinks,omitempty"`
}

// Federation règle l'adhésion de cet agent à un hub.
type Federation struct {
	Disabled bool   `yaml:"disabled"` // true : agent autonome, ni annonce ni adhésion
	Hub      string `yaml:"hub"`      // adresse du hub (ip:port) s'il est dans un autre réseau
	Silent   bool   `yaml:"silent"`   // true : pas d'annonces UDP sur le réseau (hub joint par son adresse)
}

// API expose l'état de l'agent à l'appli Vigix (HTTPS + jeton).
// Sans jeton, l'API est désactivée.
type API struct {
	Listen string `yaml:"listen"` // adresse d'écoute (défaut 0.0.0.0:9100)
	Token  string `yaml:"token"`  // jeton d'accès, généré par « vigix setup »
	// NoRemote coupe l'accès distant pair-à-pair (l'appli hors du réseau local).
	NoRemote bool `yaml:"no_remote"`
}

// Windows règle les modules propres à Windows.
type Windows struct {
	// Services à démarrage automatique qu'il est normal de voir arrêtés
	// (nom court du service, ex. "gupdate"). S'ajoute à la liste intégrée.
	IgnoreServices []string `yaml:"ignore_services"`
}

// Proxmox décrit l'accès à l'API Proxmox VE (jeton en lecture seule).
type Proxmox struct {
	URL         string `yaml:"url"`          // ex. https://192.168.1.10:8006
	TokenID     string `yaml:"token_id"`     // ex. vigix@pve!monitoring
	TokenSecret string `yaml:"token_secret"` // UUID affiché à la création du jeton
	InsecureTLS bool   `yaml:"insecure_tls"` // accepter le certificat auto-signé de Proxmox
}

// Backups règle le contrôle approfondi des sauvegardes (offre Entreprise).
type Backups struct {
	MaxAge   Duration `yaml:"max_age,omitempty"` // âge maximal du dernier point valide (défaut 26h)
	Disabled bool     `yaml:"disabled,omitempty"`
}

// Reports règle le rapport mensuel en PDF (offre Entreprise), envoyé le 1er du mois
// par le serveur SMTP de la section email.
type Reports struct {
	Logo     string   `yaml:"logo,omitempty"` // image PNG ou JPEG du client, en tête du rapport
	To       []string `yaml:"to,omitempty"`   // destinataires (défaut : ceux de la section email)
	Disabled bool     `yaml:"disabled,omitempty"`
}

// Email décrit le serveur SMTP du client.
type Email struct {
	Host     string   `yaml:"host"`     // ex. smtp.office365.com, smtp.gmail.com
	Port     int      `yaml:"port"`     // 587 (STARTTLS) par défaut, 465 (TLS direct)
	Username string   `yaml:"username"` // souvent l'adresse e-mail
	Password string   `yaml:"password"` // mot de passe d'application de préférence
	From     string   `yaml:"from"`
	To       []string `yaml:"to"`
}

// AppPush : notifications chiffrées vers l'appli Vigix (créé par « vigix setup » ou « vigix pair »).
type AppPush struct {
	Server string `yaml:"server"` // serveur ntfy servant de boîte aux lettres (défaut https://ntfy.sh)
	Topic  string `yaml:"topic"`  // canal secret
	Key    string `yaml:"key"`    // clé AES-256 en base64url, partagée avec l'appli par le QR code
}

// Telegram décrit un bot Telegram.
type Telegram struct {
	Token  string `yaml:"token"`   // fourni par @BotFather
	ChatID string `yaml:"chat_id"` // conversation ou groupe destinataire
}

// Webhook décrit un appel HTTP sortant.
type Webhook struct {
	URL    string `yaml:"url"`
	Format string `yaml:"format"` // json (défaut), discord, slack, teams, googlechat
}

// Ntfy décrit où envoyer les notifications.
type Ntfy struct {
	URL   string `yaml:"url"`   // ex. https://ntfy.sh/mon-sujet-secret
	Token string `yaml:"token"` // jeton d'accès (serveur ntfy privé), optionnel
}

// Target est un appareil à surveiller.
type Target struct {
	Name    string   `yaml:"name"`
	Address string   `yaml:"address"`
	MAC     string   `yaml:"mac,omitempty"`
	Role    string   `yaml:"role,omitempty"`
	Vendor  string   `yaml:"vendor,omitempty"`
	Ports   []int    `yaml:"ports,omitempty"` // ports TCP à vérifier
	URLs    []string `yaml:"urls,omitempty"`  // pages HTTP(S) à vérifier
	Timeout Duration `yaml:"timeout,omitempty"`
	Alert   *bool    `yaml:"alert,omitempty"` // false : surveillé et affiché, mais jamais d'alerte
	SNMP    *SNMP    `yaml:"snmp,omitempty"`  // équipement réseau interrogé en SNMP (ports, débits, adresses MAC)
}

// SNMP : accès en lecture seule à un switch, un routeur ou une borne.
type SNMP struct {
	Version   string `yaml:"version,omitempty"`    // "2c" (défaut) ou "3"
	Community string `yaml:"community,omitempty"`  // v2c (défaut « public »)
	User      string `yaml:"user,omitempty"`       // v3
	AuthProto string `yaml:"auth_proto,omitempty"` // v3 : SHA (défaut), SHA256, MD5
	AuthPass  string `yaml:"auth_pass,omitempty"`
	PrivProto string `yaml:"priv_proto,omitempty"` // v3 : AES (défaut), DES ; vide sans mot de passe
	PrivPass  string `yaml:"priv_pass,omitempty"`
	Port      int    `yaml:"port,omitempty"` // défaut 161
}

// Alerts indique si la cible doit déclencher des alertes (oui par défaut).
// Alerts indique si la cible prévient quand elle tombe. Sans choix explicite
// (alert: true/false, réglable depuis l'appli), seuls les hôtes et les
// équipements réseau alertent : un téléphone ou un PC qui s'éteint, c'est normal.
func (t Target) Alerts() bool {
	if t.Alert != nil {
		return *t.Alert
	}
	if t.Role == "" {
		// Ajoutée à la main (sans adresse MAC) : on veut savoir si elle tombe. Trouvée par
		// le scan sans rôle reconnu : téléphone, objet connecté… pas d'alerte.
		return t.MAC == ""
	}
	return HostRole(t.Role)
}

// hostRoles : débuts de rôles (tels que le scan les nomme) qui désignent un
// hôte ou un équipement réseau, dont la panne mérite une alerte.
var hostRoles = []string{
	"Passerelle", "Routeur", "Switch", "Borne", "NAS", "Proxmox", "Hyperviseur",
	"Contrôleur", "Carte de gestion", "Serveur", "Partage SMB", "Windows (WinRM)",
	"Windows (bureau à distance)", "Home Assistant", "Plex", "Jellyfin", "Portainer",
	"Broker MQTT", "Hôte", "Contrôleur de domaine", "VM", "Machine virtuelle", "Conteneur", "LXC",
	"Point d'accès", "Pare-feu",
}

// HostRole indique un rôle d'hôte ou d'équipement réseau (alertes par défaut).
func HostRole(role string) bool {
	for _, p := range hostRoles {
		if strings.HasPrefix(role, p) {
			return true
		}
	}
	return false
}

// Duration accepte "2s", "500ms" dans le YAML.
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf(i18n.T("durée invalide %q"), n.Value)
	}
	d.Duration = v
	return nil
}

// PeekLanguage lit seulement la langue d'un fichier de configuration, sans le valider :
// « language » du fichier, sinon VIGIX_LANG (posée par les scripts d'installation), sinon le français.
func PeekLanguage(path string) string {
	var c struct {
		Language string `yaml:"language"`
	}
	if b, err := os.ReadFile(path); err == nil {
		yaml.Unmarshal(b, &c)
	}
	if c.Language == "" {
		c.Language = os.Getenv("VIGIX_LANG")
	}
	return i18n.Normalize(c.Language)
}

// Load lit et valide un fichier de configuration.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	if c.Language != "" {
		c.Language = i18n.Normalize(c.Language)
		i18n.Set(c.Language)
	}
	if c.AlertAfter <= 0 {
		c.AlertAfter = 3
	}
	if c.API.Listen == "" {
		c.API.Listen = "0.0.0.0:9100"
	}
	if c.API.Token != "" && len(c.API.Token) < 24 {
		return nil, fmt.Errorf(i18n.T("%s : api.token trop court (24 caractères minimum)"), path)
	}
	if c.Interval.Duration == 0 {
		c.Interval.Duration = 30 * time.Second
	}
	if c.Interval.Duration < 5*time.Second {
		return nil, fmt.Errorf(i18n.T("%s : interval doit être d'au moins 5s"), path)
	}
	if c.Email.Host != "" {
		if c.Email.Port == 0 {
			c.Email.Port = 587
		}
		if c.Email.From == "" {
			c.Email.From = c.Email.Username
		}
		if len(c.Email.To) == 0 || c.Email.From == "" {
			return nil, fmt.Errorf(i18n.T("%s : email nécessite « from » (ou « username ») et au moins un destinataire « to »"), path)
		}
	}
	if c.Proxmox.URL != "" && (c.Proxmox.TokenID == "" || c.Proxmox.TokenSecret == "") {
		return nil, fmt.Errorf(i18n.T("%s : proxmox nécessite « token_id » et « token_secret »"), path)
	}
	if c.AppPush.Topic != "" && c.AppPush.Server == "" {
		c.AppPush.Server = "https://ntfy.sh"
	}
	if (c.AppPush.Topic == "") != (c.AppPush.Key == "") {
		return nil, fmt.Errorf(i18n.T("%s : app_push nécessite « topic » et « key »"), path)
	}
	if (c.Telegram.Token == "") != (c.Telegram.ChatID == "") {
		return nil, fmt.Errorf(i18n.T("%s : telegram nécessite « token » et « chat_id »"), path)
	}
	for i, w := range c.Webhooks {
		switch w.Format {
		case "", "json", "discord", "slack", "teams", "googlechat":
		default:
			return nil, fmt.Errorf(i18n.T("%s : webhook n°%d, format %q inconnu (json, discord, slack, teams, googlechat)"), path, i+1, w.Format)
		}
	}
	for i, t := range c.Targets {
		if t.Address == "" {
			return nil, fmt.Errorf(i18n.T("%s : la cible n°%d (%q) n'a pas d'adresse"), path, i+1, t.Name)
		}
		if t.Name == "" {
			c.Targets[i].Name = t.Address
		}
		if t.Timeout.Duration == 0 {
			c.Targets[i].Timeout.Duration = 2 * time.Second
		}
	}
	return &c, nil
}
