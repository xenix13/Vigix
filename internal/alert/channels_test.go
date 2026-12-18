package alert

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func capture(t *testing.T, status int) (*httptest.Server, *string, *map[string]any) {
	var path string
	got := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &path, &got
}

var crit = Notification{Site: "Maison", Target: "NAS", Title: "[Maison] 🔴 NAS : problème critique", Message: "Injoignable", Status: check.Critical}

func TestTelegram(t *testing.T) {
	srv, path, got := capture(t, 200)
	tg := &Telegram{Token: "123:ABC", ChatID: "42", APIBase: srv.URL}
	if err := tg.Notify(context.Background(), crit); err != nil {
		t.Fatal(err)
	}
	if *path != "/bot123:ABC/sendMessage" || (*got)["chat_id"] != "42" || !strings.Contains((*got)["text"].(string), "Injoignable") {
		t.Fatalf("requête inattendue : %s %v", *path, *got)
	}
}

func TestWebhookFormats(t *testing.T) {
	srv, _, got := capture(t, 204)
	for format, key := range map[string]string{"discord": "content", "slack": "text", "googlechat": "text", "teams": "attachments", "": "site"} {
		*got = map[string]any{}
		if err := (&Webhook{URL: srv.URL, Format: format}).Notify(context.Background(), crit); err != nil {
			t.Fatal(err)
		}
		if _, ok := (*got)[key]; !ok {
			t.Errorf("format %q : clé %q absente de %v", format, key, *got)
		}
	}
}

func TestMultiContinuesOnFailure(t *testing.T) {
	bad, _, _ := capture(t, 500)
	good, _, got := capture(t, 200)
	m := Multi{&Webhook{URL: bad.URL}, &Webhook{URL: good.URL}}
	err := m.Notify(context.Background(), crit)
	if err == nil || (*got)["target"] != "NAS" {
		t.Fatalf("le 2e canal doit recevoir l'alerte malgré l'échec du 1er (err=%v, reçu=%v)", err, *got)
	}
}

func TestBuildEmail(t *testing.T) {
	msg := string(buildEmail("vigix@exemple.fr", []string{"a@exemple.fr", "b@exemple.fr"}, crit, time.Now()))
	for _, want := range []string{"From: Vigix <vigix@exemple.fr>", "To: a@exemple.fr, b@exemple.fr", "Subject: =?utf-8?q?", "charset=UTF-8", "\r\n\r\nInjoignable"} {
		if !strings.Contains(msg, want) {
			t.Errorf("e-mail sans %q :\n%s", want, msg)
		}
	}
}

func TestSitePrefix(t *testing.T) {
	tr := NewTracker(1)
	tr.Site = "Boulangerie Martin"
	tr.Update(res(check.OK))
	n := tr.Update(res(check.Critical))
	if len(n) != 1 || !strings.HasPrefix(n[0].Title, "[Boulangerie Martin] 🔴") {
		t.Fatalf("titre inattendu : %+v", n)
	}
}
