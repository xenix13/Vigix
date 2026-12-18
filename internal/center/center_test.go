package center

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xenix13/vigix/internal/api"
	"github.com/xenix13/vigix/internal/check"
)

const siteToken = "jeton-complet-du-site-0123456789abcdef"

func seal(t *testing.T, key, clear []byte) string {
	b, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(b)
	nonce := make([]byte, 12)
	rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(g.Seal(nonce, nonce, clear, nil))
}

func fpOf(srv *httptest.Server) string {
	sum := sha256.Sum256(srv.Certificate().Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// accounts simule le serveur de comptes, avec le chiffrement de l'appli.
func accounts(t *testing.T, email, password string, sites func() []VaultSite) *httptest.Server {
	const iter = 100_000
	auth, enc, err := keys(email, password, iter)
	if err != nil {
		t.Fatal(err)
	}
	vault := make([]byte, 32)
	rand.Read(vault)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		json.NewDecoder(r.Body).Decode(&in)
		switch r.URL.Path {
		case "/v1/auth/prelogin":
			json.NewEncoder(w).Encode(map[string]int{"kdf_iter": iter})
		case "/v1/auth/login":
			if in["auth_hash"] != auth {
				w.WriteHeader(401)
				json.NewEncoder(w).Encode(map[string]string{"error": "Adresse ou mot de passe incorrect."})
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"token": "session", "email": email, "wrapped_key": seal(t, enc, vault)})
		case "/v1/vault":
			if r.Header.Get("Authorization") != "Bearer session" {
				w.WriteHeader(401)
				return
			}
			var list []map[string]any
			for _, s := range sites() {
				list = append(list, map[string]any{"site": s, "updated": 1})
			}
			data, _ := json.Marshal(map[string]any{"v": 1, "sites": list})
			json.NewEncoder(w).Encode(map[string]any{"version": 1, "data": seal(t, vault, data)})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// hub : un vrai hub (api.Handler) avec ses jetons de Center.
func hub(t *testing.T, results []check.Result) (*httptest.Server, *api.CenterAuth) {
	store := &api.Store{}
	store.Set(results)
	ca := api.OpenCenterAuth(filepath.Join(t.TempDir(), "center.json"), nil)
	srv := httptest.NewTLSServer(api.Handler(siteToken, api.Info{Host: "pve"}, store, api.Options{Center: ca}))
	t.Cleanup(srv.Close)
	return srv, ca
}

func TestCenterFollowsAccountSites(t *testing.T) {
	h, ca := hub(t, []check.Result{
		{Check: "resources", Target: "cpu", Status: check.OK},
		{Check: "cible", Target: "NAS", Status: check.Critical, Message: "Injoignable <script>alert(1)</script>\x1b[31m"},
	})
	sites := []VaultSite{{ID: "s1", Name: "Cabinet Durand", URL: h.URL, Token: siteToken, Fingerprint: fpOf(h)}}
	acc := accounts(t, "it@exemple.fr", "mot-de-passe-solide", func() []VaultSite { return sites })

	ctx := context.Background()
	if _, err := Login(ctx, acc.URL, "it@exemple.fr", "mauvais"); err == nil {
		t.Fatal("mauvais mot de passe accepté")
	}
	a, err := Login(ctx, acc.URL, " IT@exemple.fr ", "mot-de-passe-solide")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	st, _ := OpenStore(dir)
	c, _ := New(st, "Vigix Center test")
	c.SetAccount(a)
	c.Sync(ctx)
	c.PollAll(ctx)

	v := c.Views()
	if len(v) != 1 || v[0].State != "critical" || v[0].Crit != 1 || v[0].OK != 1 || v[0].Host != "pve" {
		t.Fatalf("%+v", v)
	}
	if strings.ContainsAny(v[0].Problems[0].Message, "\x1b") {
		t.Fatal("caractères de contrôle non retirés")
	}

	// L'état sur disque ne contient pas le jeton complet du site, et il est chiffré.
	c2, _ := New(st, "x")
	if e := c2.state.Sites["s1"]; e == nil || e.CenterToken == "" || strings.Contains(e.CenterToken, siteToken) {
		t.Fatalf("état relu : %+v", e)
	}

	// La page échappe ce qui vient du hub.
	w := httptest.NewRecorder()
	c.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if strings.Contains(w.Body.String(), "<script>alert") || !strings.Contains(w.Body.String(), "Cabinet Durand") {
		t.Fatal("page non échappée")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal("CSP absente")
	}

	// Site retiré sur place : Center ne se réenrôle pas avec le jeton complet.
	ca.RevokeAll()
	c.PollAll(ctx)
	c.Sync(ctx)
	c.PollAll(ctx)
	if v := c.Views(); !v[0].Revoked {
		t.Fatalf("révocation non respectée : %+v", v[0])
	}

	// Site retiré du compte : plus suivi.
	sites = nil
	c.Sync(ctx)
	if len(c.Views()) != 0 {
		t.Fatal("site retiré du compte encore suivi")
	}
}

// Un hub hostile : réponse énorme, redirection, mauvais certificat. Center refuse, sans
// suivre la redirection ni lire au-delà de la limite.
func TestHostileHub(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Store(true) }))
	defer target.Close()
	big := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[`))
		chunk := []byte(strings.Repeat(`{"status":"critical","target":"x","message":"yyyyyyyyyy"},`, 1000))
		for i := 0; i < 200; i++ {
			w.Write(chunk)
		}
	}))
	defer big.Close()
	redir := httptest.NewTLSServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer redir.Close()

	ctx := context.Background()
	for name, e := range map[string]Entry{
		"énorme":      {ID: "x", Name: "big", CenterToken: strings.Repeat("a", 40), Addrs: []Addr{{URL: big.URL, Fingerprint: fpOf(big)}}},
		"redirection": {ID: "x", Name: "redir", CenterToken: strings.Repeat("a", 40), Addrs: []Addr{{URL: redir.URL, Fingerprint: fpOf(redir)}}},
		"certificat":  {ID: "x", Name: "faux", CenterToken: strings.Repeat("a", 40), Addrs: []Addr{{URL: big.URL, Fingerprint: strings.Repeat("A", 64)}}},
	} {
		st, _ := OpenStore(t.TempDir())
		c, _ := New(st, "t")
		c.state.Sites["x"] = &e
		c.PollAll(ctx)
		v := c.Views()
		if v[0].State != "error" {
			t.Errorf("%s : %+v", name, v[0])
		}
	}
	if redirected.Load() {
		t.Fatal("redirection suivie")
	}
}
