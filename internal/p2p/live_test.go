package p2p

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/alert"
)

// TestLiveNtfy : VIGIX_P2P_LIVE=1 go test -run Live ./internal/p2p/
func TestLiveNtfy(t *testing.T) {
	if os.Getenv("VIGIX_P2P_LIVE") == "" {
		t.Skip("VIGIX_P2P_LIVE non défini")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	key, _ := alert.DecodeKey(alert.RandomKey())
	topic := alert.RandomTopic()
	sig := &Ntfy{Server: "https://ntfy.sh"}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true}`)) })
	srv := &Server{Key: key, TopicIn: topic + "-h", TopicOut: topic + "-a", Sig: sig, Handler: h}
	go srv.Run(ctx)
	time.Sleep(2 * time.Second)
	start := time.Now()
	pc, dc, resps := clientTopics(t, ctx, sig, key, topic+"-h", topic+"-a")
	defer pc.Close()
	t.Logf("connecté en %v", time.Since(start))
	b, _ := json.Marshal(Request{ID: 1, Method: "GET", Path: "/api/status", Token: "x"})
	dc.SendText(string(b))
	if r := <-resps; r.Status != 200 {
		t.Fatalf("%+v", r)
	}
}
