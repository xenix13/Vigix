package logs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func TestAlertesSurLesJournaux(t *testing.T) {
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	w := Watch(context.Background(), nil, DefaultRules())
	w.now = func() time.Time { return now }
	status := func() map[string]check.Result {
		rs, _ := w.Run(context.Background())
		m := map[string]check.Result{}
		for _, r := range rs {
			m[r.Target] = r
		}
		return m
	}
	if s := status(); len(s) != 3 || s["Message critique"].Status != check.OK {
		t.Fatalf("au départ : %+v", s)
	}
	at := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	// Vieille ligne critique (rattrapage au démarrage) : ignorée.
	w.Observe(Entry{T: at(2 * time.Hour), L: Crit, H: "NAS", M: "md2 dégradé"})
	// 9 échecs : pas encore assez.
	for i := 0; i < 9; i++ {
		w.Observe(Entry{T: at(time.Minute), L: Err, H: "DC01", S: "Security", M: "Échec d'ouverture de session pour « administrateur »"})
	}
	w.Observe(Entry{T: at(time.Minute), L: Err, H: "pve", S: "pvedaemon", M: "ERROR: Backup of VM 104 failed - storage not online"})
	w.Observe(Entry{T: at(time.Minute), L: Info, H: "pve", S: "vzdump", M: "INFO: backup job started"}) // info : ignorée
	s := status()
	if s["Message critique"].Status != check.OK || s["Échecs de connexion répétés"].Status != check.OK {
		t.Fatalf("trop tôt : %+v", s)
	}
	if r := s["Sauvegarde échouée"]; r.Status != check.Critical || !strings.Contains(r.Message, "pve") || !strings.Contains(r.Message, "Backup of VM 104") {
		t.Fatalf("sauvegarde : %+v", r)
	}
	w.Observe(Entry{T: at(30 * time.Second), L: Warning, H: "pve", S: "sshd", M: "Failed password for root from 10.0.0.9"})
	if r := status()["Échecs de connexion répétés"]; r.Status != check.Warning || !strings.Contains(r.Message, "10 lignes en 5 min sur DC01, pve") {
		t.Fatalf("échecs : %+v", r)
	}
	w.Observe(Entry{T: at(0), L: Crit, H: "NAS", M: "md2 dégradé"})
	if r := status()["Message critique"]; r.Status != check.Critical {
		t.Fatalf("critique : %+v", r)
	}
	// Plus tard : tout redevient normal (fenêtres dépassées).
	now = now.Add(2 * time.Hour)
	for name, r := range status() {
		if r.Status != check.OK {
			t.Fatalf("%s toujours en alerte : %+v", name, r)
		}
	}
}

func TestAbonnement(t *testing.T) {
	st, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := Watch(ctx, st, []Rule{{Name: "x", Query: "niveau:erreur+"}})
	st.Add(Entry{L: Err, H: "pve", S: "a", M: "boum"})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if rs, _ := w.Run(ctx); rs[0].Status == check.Critical {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ligne jamais vue par la règle")
}
