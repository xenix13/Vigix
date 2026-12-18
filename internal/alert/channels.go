package alert

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// FromConfig construit la liste des canaux configurés.
func FromConfig(c *config.Config) Multi {
	var m Multi
	if c.Ntfy.URL != "" {
		m = append(m, &Ntfy{URL: c.Ntfy.URL, Token: c.Ntfy.Token})
	}
	if c.Email.Host != "" {
		m = append(m, &Email{Cfg: c.Email})
	}
	if c.AppPush.Topic != "" {
		if key, err := DecodeKey(c.AppPush.Key); err == nil {
			m = append(m, &AppPush{Server: c.AppPush.Server, Topic: c.AppPush.Topic, Key: key})
		}
	}
	if c.Telegram.Token != "" {
		m = append(m, &Telegram{Token: c.Telegram.Token, ChatID: c.Telegram.ChatID})
	}
	for _, w := range c.Webhooks {
		m = append(m, &Webhook{URL: w.URL, Format: w.Format})
	}
	return m
}

// Multi envoie sur tous les canaux ; l'échec d'un canal n'empêche pas les autres.
type Multi []Notifier

func (m Multi) Notify(ctx context.Context, n Notification) error {
	var errs []error
	for _, c := range m {
		if err := c.Notify(ctx, n); err != nil {
			errs = append(errs, fmt.Errorf("%s : %w", channelName(c), err))
		}
	}
	return errors.Join(errs...)
}

// Names liste les canaux actifs.
func (m Multi) Names() []string {
	out := make([]string, len(m))
	for i, c := range m {
		out[i] = channelName(c)
	}
	return out
}

func channelName(n Notifier) string {
	switch n.(type) {
	case *Ntfy:
		return "ntfy"
	case *AppPush:
		return i18n.T("appli Vigix")
	case *Email:
		return "e-mail"
	case *Telegram:
		return "telegram"
	case *Webhook:
		return "webhook"
	default:
		return "canal"
	}
}

// ---------- E-mail (SMTP) ----------

// Email envoie par le serveur SMTP du client (STARTTLS sur 587, TLS direct sur 465).
type Email struct {
	Cfg config.Email
}

func (e *Email) Notify(ctx context.Context, n Notification) error {
	return e.send(ctx, buildEmail(e.Cfg.From, e.Cfg.To, n, time.Now()))
}

// SendFile envoie un message avec une pièce jointe (rapport mensuel).
func (e *Email) SendFile(ctx context.Context, subject, body, name, contentType string, data []byte) error {
	return e.send(ctx, buildAttachment(e.Cfg.From, e.Cfg.To, subject, body, name, contentType, data, time.Now()))
}

func buildAttachment(from string, to []string, subject, body, name, contentType string, data []byte, now time.Time) []byte {
	var b bytes.Buffer
	boundary := fmt.Sprintf("vigix-%d", now.UnixNano())
	fmt.Fprintf(&b, "From: Vigix <%s>\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n", boundary)
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	fmt.Fprintf(&b, "\r\n\r\n--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: %s\r\nContent-Transfer-Encoding: base64\r\n", contentType)
	fmt.Fprintf(&b, "Content-Disposition: attachment; filename=%q\r\n\r\n", name)
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func (e *Email) send(ctx context.Context, msg []byte) error {
	addr := net.JoinHostPort(e.Cfg.Host, strconv.Itoa(e.Cfg.Port))
	tlsCfg := &tls.Config{ServerName: e.Cfg.Host}
	d := net.Dialer{Timeout: 15 * time.Second}

	var conn net.Conn
	var err error
	if e.Cfg.Port == 465 {
		conn, err = tls.DialWithDialer(&d, "tcp", addr, tlsCfg)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, e.Cfg.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()

	if e.Cfg.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New(i18n.T("le serveur ne propose pas STARTTLS : envoi refusé pour ne pas transmettre le mot de passe en clair"))
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if e.Cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", e.Cfg.Username, e.Cfg.Password, e.Cfg.Host)); err != nil {
			return fmt.Errorf(i18n.T("authentification refusée : %w"), err)
		}
	}
	if err := c.Mail(e.Cfg.From); err != nil {
		return err
	}
	for _, to := range e.Cfg.To {
		if err := c.Rcpt(to); err != nil {
			return fmt.Errorf(i18n.T("destinataire %s refusé : %w"), to, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func buildEmail(from string, to []string, n Notification, now time.Time) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: Vigix <%s>\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", n.Title))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(n.Message, "\n", "\r\n"))
	fmt.Fprintf(&b, "\r\n\r\n-- \r\nVigix · %s\r\n", now.Format("02/01/2006 15:04:05"))
	return b.Bytes()
}

// ---------- Telegram ----------

// Telegram envoie un message par un bot.
type Telegram struct {
	Token   string
	ChatID  string
	APIBase string // https://api.telegram.org par défaut (modifiable pour les tests)
}

func (t *Telegram) Notify(ctx context.Context, n Notification) error {
	base := t.APIBase
	if base == "" {
		base = "https://api.telegram.org"
	}
	body, _ := json.Marshal(map[string]any{
		"chat_id": t.ChatID,
		"text":    n.Title + "\n" + n.Message,
		// une simple remise en ligne ne fait pas sonner le téléphone
		"disable_notification": n.Recovery,
	})
	return postJSON(ctx, base+"/bot"+t.Token+"/sendMessage", body)
}

// ---------- Webhook ----------

// Webhook appelle une URL : JSON Vigix, ou format Discord, Slack (Mattermost, Rocket.Chat),
// Microsoft Teams (flux « Workflows ») ou Google Chat.
type Webhook struct {
	URL    string
	Format string
}

func (w *Webhook) Notify(ctx context.Context, n Notification) error {
	text := n.Title + "\n" + n.Message
	var payload any
	switch w.Format {
	case "discord":
		payload = map[string]string{"content": text}
	case "slack", "googlechat":
		payload = map[string]string{"text": text}
	case "teams":
		payload = teamsCard(n)
	default:
		status := string(n.Status)
		if n.Recovery {
			status = string(check.OK)
		}
		payload = map[string]any{
			"site": n.Site, "target": n.Target, "title": n.Title, "message": n.Message,
			"status": status, "recovery": n.Recovery, "time": time.Now().Format(time.RFC3339),
		}
	}
	body, _ := json.Marshal(payload)
	return postJSON(ctx, w.URL, body)
}

// teamsCard : message Teams sous forme de carte adaptative, le format qu'attend un flux
// « Workflows » (Publier dans un canal quand une requête webhook est reçue).
func teamsCard(n Notification) any {
	color := "Attention"
	switch {
	case n.Recovery:
		color = "Good"
	case n.Status == check.Warning:
		color = "Warning"
	}
	return map[string]any{
		"type": "message",
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
				"type":    "AdaptiveCard",
				"version": "1.4",
				"body": []any{
					map[string]any{"type": "TextBlock", "text": n.Title, "weight": "Bolder", "size": "Medium", "wrap": true, "color": color},
					map[string]any{"type": "TextBlock", "text": n.Message, "wrap": true},
				},
			},
		}},
	}
}

func postJSON(ctx context.Context, endpoint string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return ue.Err // sans l'URL, qui peut contenir un jeton (Telegram)
		}
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
