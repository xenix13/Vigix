package logs

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Envoi au format syslog, pour tout serveur syslog (NAS Synology ou QNAP, rsyslog,
// syslog-ng, Graylog, SIEM…). RFC 5424 par défaut ; RFC 3164 (« BSD ») pour les
// serveurs anciens. En TCP, une ligne par message (retour à la ligne) ; en TLS,
// longueur en tête (RFC 5425).

// facilityCode : code d'une facilité d'origine (champ « facility »), sinon user (1).
func facilityCode(name string) int {
	if name == "" {
		return 1
	}
	for i := 0; i < 24; i++ {
		if facility(i) == name {
			return i
		}
	}
	return 1
}

// sdEnterprise : numéro d'entreprise des données structurées (32473 : réservé à la documentation, RFC 5612).
const sdEnterprise = "vigix@32473"

// encodeSyslog met une ligne au format syslog. maxLen : taille maximale (UDP).
func (f *Forwarder) encodeSyslog(e Entry, bsd bool, maxLen int) []byte {
	lvl := e.L
	if lvl < 0 || lvl > 7 {
		lvl = Info
	}
	pri := facilityCode(e.F["facility"])*8 + lvl
	host := token(e.H, 255)
	if host == "-" {
		host = token(f.Agent, 255)
	}
	app := token(e.S, 48)
	// Les messages sur plusieurs lignes (événements Windows) restent sur une seule.
	msg := strings.Join(strings.Fields(strings.ReplaceAll(e.M, "\r", "")), " ")
	t := time.UnixMilli(e.T)

	var head string
	if bsd {
		tag := app
		if tag == "-" {
			tag = "vigix"
		}
		if len(tag) > 32 {
			tag = tag[:32]
		}
		head = fmt.Sprintf("<%d>%s %s %s: ", pri, t.Local().Format(time.Stamp), host, tag)
	} else {
		sd := "-"
		var parts []string
		if f.Site != "" {
			parts = append(parts, `site="`+sdEscape(f.Site)+`"`)
		}
		if f.Agent != "" {
			parts = append(parts, `agent="`+sdEscape(f.Agent)+`"`)
		}
		if len(parts) > 0 {
			sd = "[" + sdEnterprise + " " + strings.Join(parts, " ") + "]"
		}
		procid := token(e.F["pid"], 128)
		msgid := token(e.F["event_id"], 32)
		head = fmt.Sprintf("<%d>1 %s %s %s %s %s %s ", pri, t.UTC().Format("2006-01-02T15:04:05.000Z"),
			host, app, procid, msgid, sd)
	}
	out := head + msg
	if maxLen > 0 && len(out) > maxLen {
		out = cutUTF8(out, maxLen-len("…")) + "…"
	}
	return []byte(out)
}

// token : champ d'en-tête syslog (ASCII imprimable sans espace), « - » s'il est vide.
func token(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= max {
			break
		}
		switch {
		case r > 32 && r < 127:
			b.WriteRune(r)
		case r == ' ' || r == '\t':
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}

func sdEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, `]`, `\]`).Replace(s)
}

func cutUTF8(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 { // pas au milieu d'un caractère
		n--
	}
	return s[:n]
}

// octetCount : préfixe de longueur (RFC 5425 / 6587).
func octetCount(msg []byte) []byte {
	return append([]byte(strconv.Itoa(len(msg))+" "), msg...)
}
