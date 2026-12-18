package logs

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// Forwarder recopie les nouvelles lignes vers un serveur syslog (RFC 5424 ou 3164 :
// NAS, rsyslog, syslog-ng, SIEM) ou vers Graylog au format GELF 1.1, en UDP, TCP ou
// TCP chiffré. Le réglage peut changer à chaud depuis l'appli (Set).
type Forwarder struct {
	Site  string // nom du site, ajouté à chaque message (_site)
	Agent string // machine qui envoie (_agent)

	cfg atomic.Pointer[config.LogForward]

	mu      sync.Mutex
	sent    int64
	dropped int64
	lastErr string
	lastOK  time.Time

	dial func(network, addr string, tlsOn bool) (net.Conn, error) // remplaçable dans les tests
}

// ForwardStatus : état de l'envoi, affiché dans l'appli.
type ForwardStatus struct {
	Config  *config.LogForward `json:"config,omitempty"`
	Sent    int64              `json:"sent"`
	Dropped int64              `json:"dropped"`
	Error   string             `json:"error,omitempty"`
	LastOK  int64              `json:"last_ok,omitempty"` // millisecondes Unix
}

// NewForwarder : envoi coupé tant que Set n'a pas reçu de réglage.
func NewForwarder(site, agent string) *Forwarder {
	return &Forwarder{Site: site, Agent: agent, dial: dialGELF}
}

func dialGELF(network, addr string, tlsOn bool) (net.Conn, error) {
	d := &net.Dialer{Timeout: 5 * time.Second}
	if tlsOn {
		return tls.DialWithDialer(d, "tcp", addr, &tls.Config{MinVersion: tls.VersionTLS12})
	}
	return d.Dial(network, addr)
}

// Set change le réglage (nil : arrêt). La connexion suit au prochain message.
func (f *Forwarder) Set(c *config.LogForward) {
	if c != nil && (c.Disabled || strings.TrimSpace(c.Host) == "") {
		c = nil
	}
	f.cfg.Store(c)
	f.mu.Lock()
	f.lastErr = ""
	f.mu.Unlock()
}

// Status : réglage en cours et compteurs.
func (f *Forwarder) Status() ForwardStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := ForwardStatus{Config: f.cfg.Load(), Sent: f.sent, Dropped: f.dropped, Error: f.lastErr}
	if !f.lastOK.IsZero() {
		st.LastOK = f.lastOK.UnixMilli()
	}
	return st
}

// Validate vérifie un réglage reçu de l'appli.
func Validate(c *config.LogForward) error {
	if c == nil {
		return nil
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" || strings.ContainsAny(c.Host, " /") {
		return errors.New(i18n.T("adresse du serveur invalide"))
	}
	c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	if c.Format == "" {
		c.Format = "gelf" // réglage d'avant le syslog
	}
	if c.Format != "syslog" && c.Format != "syslog-bsd" && c.Format != "gelf" {
		return errors.New(i18n.T("format inconnu : syslog, syslog-bsd ou gelf"))
	}
	c.Protocol = strings.ToLower(c.Protocol)
	if c.Protocol == "" {
		c.Protocol = "udp"
	}
	if c.Protocol != "udp" && c.Protocol != "tcp" && c.Protocol != "tls" {
		return errors.New(i18n.T("protocole inconnu : udp, tcp ou tls"))
	}
	if c.Port == 0 {
		switch {
		case c.Format == "gelf":
			c.Port = 12201
		case c.Protocol == "tls":
			c.Port = 6514
		default:
			c.Port = 514
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New(i18n.T("port invalide"))
	}
	if _, ok := forwardLevels[c.MinLevel]; !ok && c.MinLevel != "" {
		return errors.New(i18n.T("niveau inconnu : erreur, avertissement, info ou debug"))
	}
	return nil
}

var forwardLevels = map[string]int{"erreur": Err, "avertissement": Warning, "info": Info, "debug": Debug}

// Run envoie les lignes de la boutique jusqu'à l'arrêt.
func (f *Forwarder) Run(ctx context.Context, s *Store) {
	ch, stop := s.Subscribe()
	defer stop()
	var conn net.Conn
	var key string // réglage de la connexion ouverte
	var retryAt time.Time
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-ch:
			c := f.cfg.Load()
			if c == nil {
				if conn != nil {
					conn.Close()
					conn, key = nil, ""
				}
				continue
			}
			min := Info
			if l, ok := forwardLevels[c.MinLevel]; ok {
				min = l
			}
			if e.L > min {
				continue
			}
			k := fmt.Sprintf("%s|%s|%s|%d", c.Format, c.Protocol, c.Host, c.Port)
			if conn != nil && k != key {
				conn.Close()
				conn = nil
			}
			if conn == nil {
				if time.Now().Before(retryAt) { // serveur injoignable : on réessaie dans 30 s
					f.count(false, "")
					continue
				}
				network := "udp"
				if c.Protocol != "udp" {
					network = "tcp"
				}
				var err error
				conn, err = f.dial(network, net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), c.Protocol == "tls")
				if err != nil {
					conn, retryAt = nil, time.Now().Add(30*time.Second)
					f.count(false, i18n.T("connexion impossible : ")+err.Error())
					continue
				}
				key = k
			}
			var msg []byte
			switch {
			case c.Format == "syslog" || c.Format == "syslog-bsd":
				max := 64 << 10
				if c.Protocol == "udp" {
					max = maxUDP
				}
				msg = f.encodeSyslog(e, c.Format == "syslog-bsd", max)
				switch c.Protocol {
				case "tls":
					msg = octetCount(msg) // RFC 5425
				case "tcp":
					msg = append(msg, '\n') // une ligne par message (RFC 6587)
				}
			default:
				msg = f.encode(e, c.Protocol == "udp")
				if c.Protocol != "udp" {
					msg = append(msg, 0) // GELF TCP : messages séparés par un octet nul
				}
			}
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := conn.Write(msg); err != nil {
				conn.Close()
				conn, retryAt = nil, time.Now().Add(5*time.Second)
				f.count(false, i18n.T("envoi impossible : ")+err.Error())
				continue
			}
			f.count(true, "")
		}
	}
}

func (f *Forwarder) count(ok bool, errMsg string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ok {
		f.sent++
		f.lastOK = time.Now()
		f.lastErr = ""
		return
	}
	f.dropped++
	if errMsg != "" {
		f.lastErr = errMsg
	}
}

var gelfKey = regexp.MustCompile(`[^\w.\-]`)

// maxUDP : un datagramme GELF non fragmenté (8 Ko) ; au-delà, le message long est raccourci.
const maxUDP = 8000

func (f *Forwarder) encode(e Entry, udp bool) []byte {
	short, full := e.M, ""
	if i := strings.IndexByte(short, '\n'); i >= 0 {
		short, full = short[:i], e.M
	}
	if len(short) > 250 {
		full, short = e.M, short[:250]+"…"
	}
	host := e.H
	if host == "" {
		host = f.Agent
	}
	m := map[string]any{
		"version":       "1.1",
		"host":          host,
		"short_message": short,
		"timestamp":     float64(e.T) / 1000,
		"level":         e.L,
		"_source":       e.S,
		"_vigix_agent":  f.Agent,
	}
	if f.Site != "" {
		m["_site"] = f.Site
	}
	if full != "" {
		m["full_message"] = full
	}
	for k, v := range e.F {
		k = gelfKey.ReplaceAllString(k, "_")
		if k == "" || k == "id" { // « _id » est réservé par Graylog
			k = "field_" + k
		}
		m["_"+k] = v
	}
	b, _ := json.Marshal(m)
	if udp && len(b) > maxUDP {
		delete(m, "full_message")
		for k := range e.F {
			delete(m, "_"+gelfKey.ReplaceAllString(k, "_"))
		}
		m["_truncated"] = true
		b, _ = json.Marshal(m)
	}
	return b
}
