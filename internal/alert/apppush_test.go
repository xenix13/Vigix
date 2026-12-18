package alert

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xenix13/vigix/internal/check"
)

func TestSealOpen(t *testing.T) {
	key, _ := DecodeKey(RandomKey())
	s, err := Seal(key, []byte("bonjour"))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := Open(key, s); err != nil || string(p) != "bonjour" {
		t.Fatalf("aller-retour : %q %v", p, err)
	}
	other, _ := DecodeKey(RandomKey())
	if _, err := Open(other, s); err == nil {
		t.Fatal("une autre clé ne doit pas déchiffrer")
	}
}

func TestAppPushSendsOnlyCiphertext(t *testing.T) {
	var path, body string
	var headers http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, headers = r.URL.Path, r.Header
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	defer srv.Close()
	key, _ := DecodeKey(RandomKey())
	p := &AppPush{Server: srv.URL, Topic: "vgx-test", Key: key}
	err := p.Notify(context.Background(), Notification{Site: "Maison", Target: "NAS du salon", Title: "[Maison] 🔴 NAS du salon : problème critique",
		Message: "Injoignable depuis 5 min", Status: check.Critical})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/vgx-test" || strings.Contains(body, "NAS du salon") || strings.Contains(body, "Injoignable depuis") || // espaces : jamais dans du base64
		headers.Get("Title") != "" {
		t.Fatalf("contenu en clair envoyé au serveur : %s %q %v", path, body, headers)
	}
	plain, err := Open(key, body)
	if err != nil {
		t.Fatal(err)
	}
	var m AppMessage
	json.Unmarshal(plain, &m)
	if m.Target != "NAS du salon" || m.Status != "critical" || m.Site != "Maison" {
		t.Fatalf("message déchiffré inattendu : %+v", m)
	}
}
