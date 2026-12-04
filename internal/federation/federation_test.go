package federation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func fpOf(srv *httptest.Server) string {
	sum := sha256.Sum256(srv.Certificate().Raw)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var p []string
	for i := 0; i < len(h); i += 2 {
		p = append(p, h[i:i+2])
	}
	return strings.Join(p, ":")
}

// agent simule l'API /api/status d'un agent.
func agent(t *testing.T, token string, seenHub *string) *httptest.Server {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(401)
			return
		}
		*seenHub = r.Header.Get(HeaderHub)
		json.NewEncoder(w).Encode(map[string]any{"results": []check.Result{{Check: "resources", Target: "cpu", Status: check.OK}}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

const tok = "abcdefghijklmnopqrstuvwxyz0123"

func TestJoinAcceptPoll(t *testing.T) {
	var seen string
	srv := agent(t, tok, &seen)
	h := OpenHub(t.TempDir(), "hub-0001")

	req := JoinRequest{ID: "agent-0001", Host: "srv-docker", URL: srv.URL, Fingerprint: fpOf(srv), Token: tok}
	if pending, err := h.Join(req); err != nil || !pending {
		t.Fatalf("adhésion : pending=%v err=%v", pending, err)
	}
	if res := h.Poll(context.Background()); len(res) != 0 {
		t.Fatal("un agent non validé ne doit pas être interrogé")
	}
	if _, err := h.Accept("srv-docker"); err != nil { // par nom de machine
		t.Fatal(err)
	}
	res := h.Poll(context.Background())
	if len(res) != 2 || res[0].Target != "[srv-docker] cpu" || res[1].Status != check.OK || seen != "hub-0001" {
		t.Fatalf("collecte inattendue : %+v (en-tête hub %q)", res, seen)
	}
	if h.List()[0].Token != "" {
		t.Fatal("la liste ne doit pas exposer les jetons")
	}

	// Même identité renvoyée : reste validé. Jeton changé : repasse en attente.
	if pending, _ := h.Join(req); pending {
		t.Fatal("une demande identique ne doit pas remettre l'agent en attente")
	}
	req.Token = tok + "X"
	if pending, _ := h.Join(req); !pending {
		t.Fatal("un jeton changé doit exiger une nouvelle validation")
	}
}

func TestPollDetectsWrongCertificate(t *testing.T) {
	var seen string
	real := agent(t, tok, &seen)
	wrong := strings.Repeat("AB:", 31) + "AB" // empreinte d'un autre certificat
	h := OpenHub(t.TempDir(), "hub-0001")
	h.Join(JoinRequest{ID: "agent-0001", Host: "nas", URL: real.URL, Fingerprint: wrong, Token: tok})
	h.Accept("nas")
	res := h.Poll(context.Background())
	if len(res) != 1 || res[0].Status != check.Critical || !strings.Contains(res[0].Message, "certificat") {
		t.Fatalf("un certificat inattendu doit être signalé : %+v", res)
	}
}

func TestHubPersistence(t *testing.T) {
	dir := t.TempDir()
	h := OpenHub(dir, "hub-0001")
	h.Join(JoinRequest{ID: "agent-0001", Host: "pve", URL: "https://10.0.0.2:9100", Fingerprint: strings.Repeat("AB:", 31) + "AB", Token: tok})
	h.Accept("agent-0001")
	if l := OpenHub(dir, "hub-0001").List(); len(l) != 1 || !l[0].Accepted {
		t.Fatalf("hub.json non relu : %+v", l)
	}
}

func TestParse(t *testing.T) {
	good := `{"vigix":"1","id":"0123456789abcdef","host":"pve","port":9100,"fp":"` + strings.Repeat("AB:", 31) + `AB","hub":true}`
	if a, ok := Parse([]byte(good)); !ok || !a.Hub {
		t.Fatal("annonce valide refusée")
	}
	for _, bad := range []string{`{}`, `pas du json`, `{"vigix":"1","id":"x","port":9100}`} {
		if _, ok := Parse([]byte(bad)); ok {
			t.Errorf("annonce invalide acceptée : %s", bad)
		}
	}
}

func TestPollLimit(t *testing.T) {
	var seen string
	srv := agent(t, tok, &seen)
	h := OpenHub(t.TempDir(), "hub-0001")
	for i, host := range []string{"a-premier", "b-deuxieme", "c-troisieme"} {
		h.Join(JoinRequest{ID: "agent-000" + string(rune('1'+i)), Host: host, URL: srv.URL, Fingerprint: fpOf(srv), Token: tok})
		h.Accept(host)
		time.Sleep(2 * time.Millisecond) // ordre de validation
	}
	h.SetLimit(func() int { return 2 })
	res := h.Poll(context.Background())
	var locked []string
	polled := 0
	for _, r := range res {
		if r.Check == "agent" && r.Labels["locked"] == "true" {
			locked = append(locked, r.Labels["agent"])
		}
		if r.Check == "resources" {
			polled++
		}
	}
	if polled != 2 || len(locked) != 1 || locked[0] != "c-troisieme" {
		t.Fatalf("limite : %d interrogés, hors offre %v", polled, locked)
	}
	h.SetLimit(func() int { return -1 })
	if res := h.Poll(context.Background()); len(res) != 6 {
		t.Fatalf("sans limite : %d", len(res))
	}
}
