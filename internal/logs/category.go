package logs

import (
	"strings"
	"sync"

	"github.com/xenix13/vigix/internal/config"
)

// Catégories affichées dans l'appli, dans l'ordre.
var Categories = []string{"Sécurité", "Système", "Réseau", "Sauvegardes", "Matériel", "Mises à jour", "Applications", "Autres"}

// CatRule : règle de classement ajoutée par l'utilisateur. Elle s'applique si chaque
// critère renseigné correspond (au moins un mot clé, un des numéros d'événement,
// une des sources) ; elle passe avant le classement automatique.
type CatRule = config.LogCategory

// ValidRule : une catégorie et au moins un critère.
func ValidRule(r CatRule) bool {
	return strings.TrimSpace(r.Category) != "" && (len(r.Keywords)+len(r.EventIDs)+len(r.Sources)) > 0
}

func matchRule(r CatRule, e *Entry, hay string) bool {
	if len(r.EventIDs) > 0 && !eqAny(e.F["événement"], r.EventIDs) {
		return false
	}
	if len(r.Sources) > 0 && !eqAny(e.S, r.Sources) {
		return false
	}
	if len(r.Keywords) > 0 {
		ok := false
		for _, k := range r.Keywords {
			if k = strings.ToLower(strings.TrimSpace(k)); k != "" && strings.Contains(hay, k) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// Classifier range les lignes : règles de l'utilisateur, puis classement automatique.
// Le classement se fait à la lecture : une nouvelle règle s'applique aussi au passé.
type Classifier struct {
	mu    sync.RWMutex
	rules []CatRule
}

func (c *Classifier) Set(rules []CatRule) {
	var ok []CatRule
	for _, r := range rules {
		if ValidRule(r) {
			r.Category = strings.TrimSpace(r.Category)
			ok = append(ok, r)
		}
	}
	c.mu.Lock()
	c.rules = ok
	c.mu.Unlock()
}

func (c *Classifier) Rules() []CatRule {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]CatRule{}, c.rules...)
}

// Classify renvoie la catégorie d'une ligne.
func (c *Classifier) Classify(e *Entry) string {
	hay := strings.ToLower(e.M + " " + e.S + " " + e.F["détail"])
	if c != nil {
		c.mu.RLock()
		for _, r := range c.rules {
			if matchRule(r, e, hay) {
				c.mu.RUnlock()
				return r.Category
			}
		}
		c.mu.RUnlock()
	}
	return builtin(e, hay)
}

// Numéros d'événement Windows bien connus.
var winIDs = map[string]string{
	// Sécurité : ouvertures de session, verrouillages, comptes, groupes, journal effacé
	"4624": "Sécurité", "4625": "Sécurité", "4634": "Sécurité", "4648": "Sécurité", "4672": "Sécurité",
	"4720": "Sécurité", "4722": "Sécurité", "4724": "Sécurité", "4725": "Sécurité", "4726": "Sécurité",
	"4728": "Sécurité", "4732": "Sécurité", "4740": "Sécurité", "4756": "Sécurité", "4767": "Sécurité",
	"4771": "Sécurité", "4776": "Sécurité", "1102": "Sécurité", "4697": "Sécurité", "4698": "Sécurité",
	// Système : démarrage, arrêt, arrêt brutal, services
	"6005": "Système", "6006": "Système", "6008": "Système", "6009": "Système", "1074": "Système",
	"41": "Système", "7031": "Système", "7034": "Système", "7036": "Système", "7040": "Système", "7045": "Système",
	"1001": "Système",
}

// Sources (programmes, services, fournisseurs Windows) → catégorie.
var srcRules = []struct{ cat, prefix string }{
	{"Sécurité", "sshd"}, {"Sécurité", "sudo"}, {"Sécurité", "su"}, {"Sécurité", "login"}, {"Sécurité", "fail2ban"},
	{"Sécurité", "microsoft-windows-security-auditing"}, {"Sécurité", "pam"}, {"Sécurité", "polkit"}, {"Sécurité", "ufw"},
	{"Sécurité", "crowdsec"}, {"Sécurité", "microsoft-windows-windows defender"}, {"Sécurité", "auditd"},
	{"Sauvegardes", "vzdump"}, {"Sauvegardes", "proxmox-backup"}, {"Sauvegardes", "veeam"}, {"Sauvegardes", "microsoft-windows-backup"},
	{"Sauvegardes", "borg"}, {"Sauvegardes", "restic"}, {"Sauvegardes", "rsnapshot"}, {"Sauvegardes", "duplicati"},
	{"Sauvegardes", "bacula"}, {"Sauvegardes", "synobackup"}, {"Sauvegardes", "hyper backup"},
	{"Mises à jour", "apt"}, {"Mises à jour", "dpkg"}, {"Mises à jour", "unattended-upgrade"}, {"Mises à jour", "dnf"},
	{"Mises à jour", "yum"}, {"Mises à jour", "packagekit"}, {"Mises à jour", "microsoft-windows-windowsupdateclient"},
	{"Mises à jour", "microsoft-windows-servicing"}, {"Mises à jour", "msiinstaller"},
	{"Matériel", "smartd"}, {"Matériel", "disk"}, {"Matériel", "ntfs"}, {"Matériel", "upsd"}, {"Matériel", "upsmon"},
	{"Matériel", "apcupsd"}, {"Matériel", "nut-"}, {"Matériel", "mdadm"}, {"Matériel", "zed"}, {"Matériel", "storahci"},
	{"Matériel", "stornvme"}, {"Matériel", "microsoft-windows-whea"}, {"Matériel", "ipmi"},
	{"Réseau", "networkmanager"}, {"Réseau", "dhclient"}, {"Réseau", "dhcpcd"}, {"Réseau", "dnsmasq"}, {"Réseau", "named"},
	{"Réseau", "unbound"}, {"Réseau", "pihole"}, {"Réseau", "openvpn"}, {"Réseau", "wireguard"}, {"Réseau", "wg-quick"},
	{"Réseau", "hostapd"}, {"Réseau", "wpa_supplicant"}, {"Réseau", "systemd-networkd"}, {"Réseau", "systemd-resolved"},
	{"Réseau", "tcpip"}, {"Réseau", "dhcp-client"}, {"Réseau", "microsoft-windows-dhcp"}, {"Réseau", "microsoft-windows-dns"},
	{"Réseau", "e1iexpress"}, {"Réseau", "netwtw"}, {"Réseau", "chronyd"}, {"Réseau", "ntpd"},
	{"Applications", "docker"}, {"Applications", "dockerd"}, {"Applications", "containerd"}, {"Applications", "nginx"},
	{"Applications", "apache"}, {"Applications", "httpd"}, {"Applications", "mysql"}, {"Applications", "mariadb"},
	{"Applications", "postgres"}, {"Applications", "php"}, {"Applications", "nextcloud"}, {"Applications", "plex"},
	{"Applications", "jellyfin"}, {"Applications", "homeassistant"}, {"Applications", "home-assistant"},
	{"Applications", "mssql"}, {"Applications", "msexchange"}, {"Applications", "iis"}, {"Applications", "w3svc"},
	{"Applications", "redis"}, {"Applications", "mosquitto"}, {"Applications", "smbd"}, {"Applications", "nmbd"},
	{"Système", "kernel"}, {"Système", "systemd"}, {"Système", "cron"}, {"Système", "anacron"}, {"Système", "rsyslogd"},
	{"Système", "microsoft-windows-kernel"}, {"Système", "eventlog"}, {"Système", "service control manager"},
	{"Système", "user32"}, {"Système", "microsoft-windows-hyper-v"}, {"Système", "pve"}, {"Système", "qemu"},
	{"Système", "libvirtd"}, {"Système", "lxc"},
}

// Mots clés dans le message (après les sources : « kernel » + « link is down » = Réseau).
var wordRules = []struct{ cat, word string }{
	{"Sécurité", "authentication failure"}, {"Sécurité", "failed password"}, {"Sécurité", "invalid user"},
	{"Sécurité", "accepted password"}, {"Sécurité", "accepted publickey"}, {"Sécurité", "ouverture de session"},
	{"Sécurité", "login failed"}, {"Sécurité", "échec de connexion"}, {"Sécurité", "brute force"},
	{"Sécurité", "port scan"}, {"Sécurité", "intrusion"}, {"Sécurité", "unauthorized"}, {"Sécurité", "denied"},
	{"Sauvegardes", "backup"}, {"Sauvegardes", "sauvegarde"}, {"Sauvegardes", "snapshot"},
	{"Mises à jour", "windows update"}, {"Mises à jour", "upgrade"}, {"Mises à jour", "mise à jour"},
	{"Matériel", "i/o error"}, {"Matériel", "failed command"}, {"Matériel", "fpdma"}, {"Matériel", "medium error"},
	{"Matériel", "sense key"}, {"Matériel", "blk_update_request"}, {"Matériel", "hard resetting link"}, {"Matériel", "smart"}, {"Matériel", "temperature"}, {"Matériel", "température"},
	{"Matériel", "thermal"}, {"Matériel", "fan "}, {"Matériel", "ventilateur"}, {"Matériel", "power supply"},
	{"Matériel", "alimentation"}, {"Matériel", "bad sector"}, {"Matériel", "ata"}, {"Matériel", "nvme"},
	{"Matériel", "machine check"}, {"Matériel", "edac"}, {"Matériel", "ups"}, {"Matériel", "onduleur"},
	{"Réseau", "link is down"}, {"Réseau", "link is up"}, {"Réseau", "link down"}, {"Réseau", "link up"},
	{"Réseau", "carrier"}, {"Réseau", "dhcp"}, {"Réseau", "dns"}, {"Réseau", "vpn"}, {"Réseau", "interface"},
	{"Réseau", "port "}, {"Réseau", "vlan"}, {"Réseau", "spanning"}, {"Réseau", "stp"}, {"Réseau", "wifi"},
	{"Réseau", "wi-fi"}, {"Réseau", "wlan"}, {"Réseau", "ssid"}, {"Réseau", "arp"}, {"Réseau", "ip address"},
	{"Système", "out of memory"}, {"Système", "oom"}, {"Système", "segfault"}, {"Système", "panic"},
	{"Système", "watchdog"}, {"Système", "reboot"}, {"Système", "redémarr"}, {"Système", "shutdown"},
	{"Système", "started"}, {"Système", "stopped"}, {"Système", "service"},
}

func builtin(e *Entry, hay string) string {
	if c, ok := winIDs[e.F["événement"]]; ok && e.F["journal"] != "Application" {
		return c
	}
	src := strings.ToLower(e.S)
	if src != "" {
		for _, r := range srcRules {
			if src == r.prefix || strings.HasPrefix(src, r.prefix+"[") || strings.HasPrefix(src, r.prefix+"-") ||
				strings.HasPrefix(src, r.prefix+".") || (len(r.prefix) > 4 && strings.HasPrefix(src, r.prefix)) {
				// Le noyau parle aussi du réseau et des disques : le message tranche.
				if r.cat == "Système" {
					if c := byWords(hay, "Réseau", "Matériel"); c != "" {
						return c
					}
				}
				return r.cat
			}
		}
	}
	if c := byWords(hay); c != "" {
		return c
	}
	return "Autres"
}

// byWords : catégorie d'après les mots du message (limitée à only si renseigné).
func byWords(hay string, only ...string) string {
	for _, r := range wordRules {
		if len(only) > 0 && !contains(only, r.cat) {
			continue
		}
		if hasWord(hay, r.word) {
			return r.cat
		}
	}
	return ""
}

// hasWord : les mots courts (« ata », « ups », « oom »…) doivent être des mots entiers,
// pour ne pas trouver « ups » dans « groups » ou « ata » dans « data ».
func hasWord(hay, w string) bool {
	if len([]rune(strings.TrimSpace(w))) > 4 {
		return strings.Contains(hay, w)
	}
	w = strings.TrimSpace(w)
	for i := 0; ; {
		j := strings.Index(hay[i:], w)
		if j < 0 {
			return false
		}
		j += i
		before := j == 0 || !isAlnum(hay[j-1])
		end := j + len(w)
		after := end >= len(hay) || !isAlnum(hay[end])
		if before && after {
			return true
		}
		i = j + 1
	}
}

func isAlnum(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b >= 0x80 }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Classifier : le classement utilisé par ce stockage.
func (s *Store) Classifier() *Classifier { return s.opt.Classifier }
