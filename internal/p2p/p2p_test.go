package p2p

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/xenix13/vigix/internal/alert"
)

// memSig : signalisation en mémoire pour les tests.
type memSig struct {
	mu   sync.Mutex
	subs map[string][]func(string)
}

func (m *memSig) Publish(_ context.Context, topic, s string) error {
	m.mu.Lock()
	fns := append([]func(string){}, m.subs[topic]...)
	m.mu.Unlock()
	for _, fn := range fns {
		go fn(s)
	}
	return nil
}

func (m *memSig) Subscribe(ctx context.Context, topic string, fn func(string)) error {
	m.mu.Lock()
	if m.subs == nil {
		m.subs = map[string][]func(string){}
	}
	m.subs[topic] = append(m.subs[topic], fn)
	m.mu.Unlock()
	<-ctx.Done()
	return ctx.Err()
}

// client simule l'appli : offre, attend la réponse, ouvre le canal "api".
func client(t *testing.T, ctx context.Context, sig Signaler, key []byte) (*webrtc.PeerConnection, *webrtc.DataChannel, chan Response) {
	return clientTopics(t, ctx, sig, key, "t-h", "t-a")
}

func clientTopics(t *testing.T, ctx context.Context, sig Signaler, key []byte, in, out string) (*webrtc.PeerConnection, *webrtc.DataChannel, chan Response) {
	t.Helper()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	dc, _ := pc.CreateDataChannel("api", nil)
	open := make(chan struct{})
	dc.OnOpen(func() { close(open) })
	resps := make(chan Response, 64)
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		var r Response
		json.Unmarshal(m.Data, &r)
		resps <- r
	})
	offer, _ := pc.CreateOffer(nil)
	g := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(offer)
	<-g
	answers := make(chan Envelope, 1)
	go sig.Subscribe(ctx, out, func(s string) {
		if e, err := Open(key, s); err == nil && e.Type == "answer" && e.SID == "s1" {
			answers <- e
		}
	})
	time.Sleep(1500 * time.Millisecond)
	sealed, _ := Seal(key, Envelope{Type: "offer", SID: "s1", SDP: pc.LocalDescription().SDP, T: time.Now().Unix()})
	sig.Publish(ctx, in, sealed)
	select {
	case a := <-answers:
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: a.SDP}); err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("pas de réponse du hub")
	}
	select {
	case <-open:
	case <-time.After(10 * time.Second):
		t.Fatal("canal non ouvert")
	}
	return pc, dc, resps
}

func TestTunnel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	key, _ := alert.DecodeKey(alert.RandomKey())
	big := strings.Repeat("x", 40000)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bon" {
			http.Error(w, "non", 401)
			return
		}
		if r.URL.Path == "/api/big" {
			w.Write([]byte(big))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	})
	sig := &memSig{}
	srv := &Server{Key: key, TopicIn: "t-h", TopicOut: "t-a", Sig: sig, Handler: h}
	go srv.Run(ctx)
	time.Sleep(50 * time.Millisecond)

	pc, dc, resps := client(t, ctx, sig, key)
	defer pc.Close()

	send := func(id int, path, tok string) {
		b, _ := json.Marshal(Request{ID: id, Method: "GET", Path: path, Token: tok})
		dc.SendText(string(b))
	}
	send(1, "/api/status", "bon")
	if r := <-resps; r.ID != 1 || r.Status != 200 || r.Body != `{"ok":true}` {
		t.Fatalf("réponse inattendue %+v", r)
	}
	send(2, "/api/status", "mauvais")
	if r := <-resps; r.Status != 401 {
		t.Fatalf("jeton non vérifié : %+v", r)
	}
	send(3, "/api/big", "bon")
	var got strings.Builder
	for {
		r := <-resps
		got.WriteString(r.Body)
		if !r.More {
			break
		}
	}
	if got.String() != big {
		t.Fatalf("corps découpé mal reconstitué : %d octets", got.Len())
	}
}

func TestRejectsReplayAndBadKey(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	key, _ := alert.DecodeKey(alert.RandomKey())
	other, _ := alert.DecodeKey(alert.RandomKey())
	sig := &memSig{}
	srv := &Server{Key: key, TopicIn: "t-h", TopicOut: "t-a", Sig: sig, Handler: http.NotFoundHandler()}
	go srv.Run(ctx)
	answers := make(chan string, 4)
	go sig.Subscribe(ctx, "t-a", func(s string) { answers <- s })
	time.Sleep(50 * time.Millisecond)

	pc, _ := webrtc.NewPeerConnection(webrtc.Configuration{})
	defer pc.Close()
	pc.CreateDataChannel("api", nil)
	o, _ := pc.CreateOffer(nil)
	pc.SetLocalDescription(o)

	old, _ := Seal(key, Envelope{Type: "offer", SID: "a", SDP: o.SDP, T: time.Now().Add(-2 * MaxAge).Unix()}) // au-delà de la tolérance d'horloge
	wrong, _ := Seal(other, Envelope{Type: "offer", SID: "b", SDP: o.SDP, T: time.Now().Unix()})
	sig.Publish(ctx, "t-h", old)
	sig.Publish(ctx, "t-h", wrong)
	select {
	case <-answers:
		t.Fatal("le hub a répondu à une demande périmée ou mal chiffrée")
	case <-time.After(1500 * time.Millisecond):
	}
}
