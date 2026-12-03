package license

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sign(t *testing.T, priv ed25519.PrivateKey, in Info) string {
	t.Helper()
	b, _ := json.Marshal(in)
	body := b64.EncodeToString(b)
	return body + "." + b64.EncodeToString(ed25519.Sign(priv, []byte(body)))
}

func keys(t *testing.T) ed25519.PrivateKey {
	pub, priv, _ := ed25519.GenerateKey(nil)
	old := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { PublicKey = old })
	return priv
}

func TestLicence(t *testing.T) {
	priv := keys(t)
	dir := t.TempDir()
	now := time.Unix(1_800_000_000, 0)
	in := Info{V: 2, Renews: true, AccountID: "acc", Email: "moi@exemple.fr", Plan: "complete", Features: []string{"network", "protect", "stack"},
		Issued: now.Unix(), Expires: now.Add(30 * 24 * time.Hour).Unix()}

	s := Open(dir)
	if st := s.Status(now); st.State != "none" || st.Plan != "free" {
		t.Fatalf("sans licence : %+v", st)
	}
	if ok, err := s.Set(sign(t, priv, in)); !ok || err != nil {
		t.Fatalf("Set : %v %v", ok, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "license.json")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("droits %v", fi.Mode().Perm())
	}
	// Rechargée depuis le disque.
	s = Open(dir)
	st := s.Status(now)
	if st.State != "valid" || st.Plan != "complete" || !st.Has("protect") {
		t.Fatalf("valide : %+v", st)
	}
	if st := s.Status(now.Add(35 * 24 * time.Hour)); st.State != "grace" || st.Plan != "complete" {
		t.Fatalf("grâce : %+v", st)
	}
	if st := s.Status(now.Add(45 * 24 * time.Hour)); st.State != "expired" || st.Plan != "free" || st.Has("protect") {
		t.Fatalf("échue : %+v", st)
	}

	// Une copie plus ancienne ne remplace pas la licence en place.
	older := in
	older.Issued--
	older.Plan = "network"
	if ok, _ := s.Set(sign(t, priv, older)); ok {
		t.Fatal("licence plus ancienne acceptée")
	}
	if err := s.Clear(); err != nil || s.Status(now).Plan != "free" {
		t.Fatal("Clear")
	}
}

func TestSignatureRefusee(t *testing.T) {
	priv := keys(t)
	tok := sign(t, priv, Info{V: 1, AccountID: "a", Plan: "complete"})
	// Contenu modifié.
	bad := b64.EncodeToString([]byte(`{"v":1,"account_id":"a","plan":"complete","max_hosts":0}`)) + tok[len(tok)-87:]
	for _, x := range []string{"", "abc", bad, tok + "x"} {
		if _, err := Parse(x); err == nil {
			t.Fatalf("accepté : %q", x)
		}
	}
	// Autre clé.
	_, other, _ := ed25519.GenerateKey(nil)
	if _, err := Parse(sign(t, other, Info{V: 1, AccountID: "a"})); err == nil {
		t.Fatal("clé étrangère acceptée")
	}
	PublicKey = ""
	if _, err := Parse(tok); err == nil {
		t.Fatal("sans clé publique, rien ne doit passer")
	}
}

func TestResilieSansGrace(t *testing.T) {
	priv := keys(t)
	s := Open(t.TempDir())
	now := time.Unix(1_800_000_000, 0)
	in := Info{V: 2, AccountID: "acc", Plan: "network", Features: []string{"network"}, Renews: false,
		Issued: now.Unix(), Expires: now.Add(10 * 24 * time.Hour).Unix()}
	if _, err := s.Set(sign(t, priv, in)); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(now.Add(10*24*time.Hour + time.Second)); st.State != "expired" || st.Plan != "free" {
		t.Fatalf("résilié : %+v", st)
	}
	// Licence v1 : considérée comme renouvelée par l'appli, donc avec grâce.
	in.V, in.Issued = 1, in.Issued+1
	_, _ = s.Set(sign(t, priv, in))
	if st := s.Status(now.Add(11 * 24 * time.Hour)); st.State != "grace" {
		t.Fatalf("v1 : %+v", st)
	}
}

func TestRenouvellementParLAgent(t *testing.T) {
	priv := keys(t)
	dir := t.TempDir()
	issued := time.Now().Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/license" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("k", 43) {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"Session expirée."}`))
			return
		}
		issued++
		tok := sign(t, priv, Info{V: 2, AccountID: "acc", Plan: "complete", Renews: true, Issued: issued, Expires: issued + 86400})
		_ = json.NewEncoder(w).Encode(map[string]string{"license": tok})
	}))
	defer srv.Close()
	srv.URL = strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	s := Open(dir)
	if ok, err := s.Renew(context.Background()); ok || err != nil {
		t.Fatal("sans clé, rien ne doit se passer")
	}
	if err := s.SetRefresh(Refresh{URL: "http://exemple.fr", Key: strings.Repeat("k", 43)}); err == nil {
		t.Fatal("http hors machine locale accepté")
	}
	if err := s.SetRefresh(Refresh{URL: srv.URL, Key: strings.Repeat("k", 43)}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Renew(context.Background()); !ok || err != nil {
		t.Fatalf("renouvellement : %v %v", ok, err)
	}
	// Clé conservée sur disque avec la licence.
	s = Open(dir)
	if st := s.Status(time.Now()); st.Plan != "complete" || !st.AutoRenew {
		t.Fatalf("après rechargement : %+v", st)
	}
	_ = s.SetRefresh(Refresh{URL: srv.URL, Key: strings.Repeat("x", 43)})
	if _, err := s.Renew(context.Background()); err == nil || !strings.Contains(err.Error(), "Session expirée") {
		t.Fatalf("clé refusée : %v", err)
	}
}

func TestUnlockedSansCle(t *testing.T) {
	old := PublicKey
	PublicKey = ""
	t.Cleanup(func() { PublicKey = old })
	st := Open(t.TempDir()).Status(time.Now())
	if st.State != "dev" || st.MaxHosts != 0 || !st.Has("network") || !st.Has("protect") || !st.Has("stack") {
		t.Fatalf("%+v", st)
	}
}

func TestGratuitAvecCle(t *testing.T) {
	keys(t)
	st := Open(t.TempDir()).Status(time.Now())
	if st.Plan != "free" || st.MaxHosts != 3 || st.Has("network") || st.Has("stack") {
		t.Fatalf("%+v", st)
	}
}
