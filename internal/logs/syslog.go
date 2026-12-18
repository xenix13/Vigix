package logs

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// ParseSyslog lit un message syslog (RFC 5424 ou 3164, les deux formats des
// box, switchs, NAS et pare-feu). from : adresse de l'expéditeur, utilisée
// quand le message ne donne pas de nom d'hôte.
func ParseSyslog(msg string, from string, now time.Time) Entry {
	e := Entry{T: now.UnixMilli(), L: Notice, H: from}
	msg = strings.TrimRight(msg, "\r\n\x00")
	if strings.HasPrefix(msg, "<") {
		if end := strings.IndexByte(msg, '>'); end > 1 && end < 5 {
			if pri, err := strconv.Atoi(msg[1:end]); err == nil {
				e.L = pri % 8
				e.F = map[string]string{"facility": facility(pri / 8)}
				msg = msg[end+1:]
			}
		}
	}
	if strings.HasPrefix(msg, "1 ") { // RFC 5424
		f := strings.SplitN(msg[2:], " ", 6)
		if len(f) >= 5 {
			if t, err := time.Parse(time.RFC3339Nano, f[0]); err == nil {
				e.T = t.UnixMilli()
			}
			if f[1] != "-" {
				e.H = f[1]
			}
			if f[2] != "-" {
				e.S = f[2]
			}
			rest := ""
			if len(f) == 6 {
				rest = f[5]
			}
			if strings.HasPrefix(rest, "-") {
				rest = strings.TrimPrefix(rest, "-")
			} else if strings.HasPrefix(rest, "[") { // données structurées : ignorées
				if i := strings.Index(rest, "] "); i >= 0 {
					rest = rest[i+1:]
				}
			}
			e.M = strings.TrimPrefix(strings.TrimSpace(rest), "\ufeff")
			return e
		}
	}
	// RFC 3164 : « Dec  3 00:41:12 hôte programme[pid]: message » (horodatage souvent absent ou faux).
	if len(msg) > 16 {
		if t, err := time.ParseInLocation("Jan _2 15:04:05", msg[:15], now.Location()); err == nil {
			t = t.AddDate(now.Year(), 0, 0)
			if t.After(now.Add(24 * time.Hour)) {
				t = t.AddDate(-1, 0, 0)
			}
			e.T = t.UnixMilli()
			msg = strings.TrimSpace(msg[15:])
			if h, rest, ok := strings.Cut(msg, " "); ok && !strings.HasSuffix(h, ":") && !strings.Contains(h, "[") {
				e.H, msg = h, rest
			}
		}
	}
	if tag, rest, ok := strings.Cut(msg, ": "); ok && len(tag) < 48 && !strings.Contains(tag, " ") {
		if i := strings.IndexByte(tag, '['); i > 0 {
			if e.F == nil {
				e.F = map[string]string{}
			}
			e.F["pid"] = strings.TrimSuffix(tag[i+1:], "]")
			tag = tag[:i]
		}
		e.S, msg = tag, rest
	}
	e.M = strings.TrimSpace(msg)
	if e.S == "" {
		e.S = "syslog"
	}
	return e
}

func facility(f int) string {
	names := []string{"kern", "user", "mail", "daemon", "auth", "syslog", "lpr", "news", "uucp", "cron", "authpriv", "ftp"}
	if f >= 0 && f < len(names) {
		return names[f]
	}
	if f >= 16 && f <= 23 {
		return "local" + strconv.Itoa(f-16)
	}
	return strconv.Itoa(f)
}

// ListenSyslog reçoit le syslog UDP (ex. « :514 ») et l'enregistre. names
// traduit l'adresse d'un expéditeur en nom connu (équipements de la configuration).
func ListenSyslog(ctx context.Context, addr string, s *Store, names func(ip string) string, logf func(string, ...any)) error {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				if ctx.Err() == nil {
					logf(i18n.T("journaux : réception syslog arrêtée : %v"), err)
				}
				return
			}
			ip := from.String()
			if h, _, err := net.SplitHostPort(ip); err == nil {
				ip = h
			}
			e := ParseSyslog(string(buf[:n]), ip, time.Now())
			if names != nil {
				if n := names(ip); n != "" && (e.H == ip || e.H == "") {
					e.H = n
				}
			}
			if e.F == nil {
				e.F = map[string]string{}
			}
			e.F["expéditeur"] = ip
			s.Add(e)
		}
	}()
	return nil
}
