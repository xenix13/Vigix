package p2p

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/alert"
)

// TestLiveAgent : comme l'appli hors du réseau local, contre un vrai agent.
// VIGIX_P2P_AGENT="sujet|clé|jeton" go test -run LiveAgent ./internal/p2p/
func TestLiveAgent(t *testing.T) {
	env := os.Getenv("VIGIX_P2P_AGENT")
	if env == "" {
		t.Skip("VIGIX_P2P_AGENT non défini")
	}
	f := strings.Split(env, "|")
	key, err := alert.DecodeKey(f[1])
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Now()
	pc, dc, resps := clientTopics(t, ctx, &Ntfy{Server: "https://ntfy.sh"}, key, f[0]+"-h", f[0]+"-a")
	defer pc.Close()
	t.Logf("connecté en %v", time.Since(start))
	for i, path := range []string{"/api/status", "/api/stack", "/api/logs", "/api/flows"} {
		b, _ := json.Marshal(Request{ID: i + 1, Method: "GET", Path: path, Token: f[2]})
		dc.SendText(string(b))
		var body strings.Builder
		for {
			r := <-resps
			body.WriteString(r.Body)
			if !r.More {
				t.Logf("%s → %d (%d octets)", path, r.Status, body.Len())
				if r.Status != 200 {
					t.Errorf("%s : %d %s", path, r.Status, body.String())
				}
				break
			}
		}
	}
}
