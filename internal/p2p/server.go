package p2p

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// STUN publics et gratuits : ils indiquent à chaque appareil son adresse vue d'Internet.
var STUN = []string{"stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"}

// Server accepte les connexions pair-à-pair de l'appli et exécute ses requêtes
// sur l'API locale (même jeton exigé que sur le réseau local).
type Server struct {
	Key      []byte       // clé AES-256 partagée par le QR code
	TopicIn  string       // demandes de l'appli → hub
	TopicOut string       // réponses du hub → appli
	Sig      Signaler     // transport de la signalisation
	Handler  http.Handler // API locale
	MaxPeers int          // connexions simultanées (défaut 8)
	Idle     time.Duration

	mu    sync.Mutex
	peers map[string]*webrtc.PeerConnection
	seen  map[string]time.Time // SID déjà traités (anti-rejeu)
}

// Run écoute les demandes de connexion jusqu'à l'arrêt de ctx.
func (s *Server) Run(ctx context.Context) error {
	if s.MaxPeers == 0 {
		s.MaxPeers = 8
	}
	if s.Idle == 0 {
		s.Idle = 3 * time.Minute
	}
	s.peers = map[string]*webrtc.PeerConnection{}
	s.seen = map[string]time.Time{}
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		for _, pc := range s.peers {
			pc.Close()
		}
		s.mu.Unlock()
	}()
	return s.Sig.Subscribe(ctx, s.TopicIn, func(sealed string) {
		env, err := Open(s.Key, sealed)
		if err != nil || env.Type != "offer" || env.SID == "" {
			return // pas pour nous, ou falsifié : ignoré sans bruit
		}
		if time.Since(time.Unix(env.T, 0)) > MaxAge || time.Until(time.Unix(env.T, 0)) > MaxAge {
			return
		}
		s.mu.Lock()
		if _, dup := s.seen[env.SID]; dup || len(s.peers) >= s.MaxPeers {
			s.mu.Unlock()
			return
		}
		s.seen[env.SID] = time.Now()
		for sid, t := range s.seen {
			if time.Since(t) > 2*MaxAge {
				delete(s.seen, sid)
			}
		}
		s.mu.Unlock()
		go func() {
			if err := s.answer(ctx, env); err != nil {
				log.Printf("accès distant : connexion refusée : %v", err)
			}
		}()
	})
}

func (s *Server) answer(ctx context.Context, offer Envelope) error {
	var se webrtc.SettingEngine
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled) // inutile hors du LAN, et bruyant
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: []webrtc.ICEServer{{URLs: STUN}}})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.peers[offer.SID] = pc
	s.mu.Unlock()
	cleanup := func() {
		pc.Close()
		s.mu.Lock()
		delete(s.peers, offer.SID)
		s.mu.Unlock()
	}

	activity := make(chan struct{}, 1)
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		switch st {
		case webrtc.PeerConnectionStateConnected:
			log.Printf("accès distant : appli connectée en pair-à-pair")
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			cleanup()
		}
	})
	pc.OnDataChannel(func(d *webrtc.DataChannel) {
		var sendMu sync.Mutex
		d.OnMessage(func(m webrtc.DataChannelMessage) {
			select {
			case activity <- struct{}{}:
			default:
			}
			go s.serve(d, &sendMu, m.Data)
		})
	})
	// Fermeture après une période sans requête.
	go func() {
		t := time.NewTimer(s.Idle)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				cleanup()
				return
			case <-activity:
				if !t.Stop() {
					<-t.C
				}
				t.Reset(s.Idle)
			case <-t.C:
				cleanup()
				return
			}
		}
	}()

	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		cleanup()
		return err
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		cleanup()
		return err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(ans); err != nil {
		cleanup()
		return err
	}
	select { // toutes les adresses candidates dans une seule réponse
	case <-gathered:
	case <-time.After(5 * time.Second):
	}
	sealed, err := Seal(s.Key, Envelope{Type: "answer", SID: offer.SID, SDP: pc.LocalDescription().SDP, T: time.Now().Unix()})
	if err != nil {
		cleanup()
		return err
	}
	if err := s.Sig.Publish(ctx, s.TopicOut, sealed); err != nil {
		cleanup()
		return err
	}
	return nil
}

// Request / Response : protocole des requêtes dans le canal de données.
type Request struct {
	ID     int    `json:"id"`
	Method string `json:"m"`
	Path   string `json:"p"`
	Body   string `json:"b,omitempty"`
	Token  string `json:"a"`
}

type Response struct {
	ID     int    `json:"id"`
	Status int    `json:"s"`
	Body   string `json:"b"`
	More   bool   `json:"more,omitempty"` // la suite du corps arrive dans les messages suivants
}

// ChunkSize : taille maximale d'un morceau de réponse (sous les limites SCTP courantes).
const ChunkSize = 15000

func (s *Server) serve(d *webrtc.DataChannel, sendMu *sync.Mutex, raw []byte) {
	var req Request
	if json.Unmarshal(raw, &req) != nil || !strings.HasPrefix(req.Path, "/api/") {
		return
	}
	hr := httptest.NewRequest(req.Method, req.Path, strings.NewReader(req.Body))
	hr.Header.Set("Authorization", "Bearer "+req.Token)
	if req.Body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.Handler.ServeHTTP(rec, hr)
	body := rec.Body.String()

	sendMu.Lock()
	defer sendMu.Unlock()
	for {
		part := body
		more := false
		if len(part) > ChunkSize {
			part, more = body[:ChunkSize], true
		}
		b, _ := json.Marshal(Response{ID: req.ID, Status: rec.Code, Body: part, More: more})
		if err := d.SendText(string(b)); err != nil {
			return
		}
		if !more {
			return
		}
		body = body[ChunkSize:]
	}
}
