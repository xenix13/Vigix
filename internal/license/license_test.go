package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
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
	in := Info{V: 1, AccountID: "acc", Email: "moi@exemple.fr", Plan: "complete", Features: []string{"network", "protect", "stack"},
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
