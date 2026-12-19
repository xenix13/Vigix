package agentself

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/selfstat"
)

func TestRun(t *testing.T) {
	start := time.Now()
	s := New()
	s.at = start
	clock := start.Add(30 * time.Second)
	s.now = func() time.Time { return clock }
	s.read = func() selfstat.Usage {
		return selfstat.Usage{Own: 150 * time.Millisecond, Children: 450 * time.Millisecond, RSS: 48 << 20,
			ByCmd: map[string]time.Duration{"powershell": 420 * time.Millisecond, "ping": 30 * time.Millisecond}}
	}
	rs, _ := s.Run(context.Background())
	if len(rs) != 2 {
		t.Fatal(rs)
	}
	cpu, mem := rs[0], rs[1]
	for _, r := range rs {
		if _, ok := r.Labels["agent"]; ok {
			t.Fatal("l'étiquette « agent » désigne la machine d'origine : interdite ici")
		}
	}
	// 0,6 s en 30 s : 2 % d'un cœur, dont 1,5 % pour les commandes.
	if cpu.Value != 2 || cpu.Status != check.OK || !strings.HasPrefix(cpu.Message, "2,0 % d'un cœur (agent 0,5 %, commandes 1,5 %) · powershell 1,4 %, ping 0,1 %") {
		t.Fatalf("%v %q", cpu.Value, cpu.Message)
	}
	if mem.Value != 48 || mem.Message != "48 Mo utilisés par l'agent" {
		t.Fatalf("%+v", mem)
	}
	// Collecte suivante : seule la différence compte.
	clock = clock.Add(30 * time.Second)
	rs, _ = s.Run(context.Background())
	if rs[0].Value != 0 || !strings.Contains(rs[0].Message, "commandes 0,0 %") {
		t.Fatalf("%q", rs[0].Message)
	}
}

func TestWarnOnSustainedLoad(t *testing.T) {
	start := time.Now()
	s := New()
	s.at, s.started = start, start.Add(-time.Hour) // agent démarré depuis longtemps
	clock := start
	used := time.Duration(0)
	s.now = func() time.Time { return clock }
	s.read = func() selfstat.Usage { return selfstat.Usage{Own: used} }
	var last check.Result
	for i := 0; i < 25; i++ { // 12 min à 30 % d'un cœur
		clock = clock.Add(30 * time.Second)
		used += 9 * time.Second
		rs, _ := s.Run(context.Background())
		last = rs[0]
		if i < 18 && last.Status != check.OK {
			t.Fatalf("alerte avant 10 min (%d) : %q", i, last.Message)
		}
	}
	if last.Status != check.Warning || !strings.HasPrefix(last.Message, "consomme beaucoup : 30 %") {
		t.Fatalf("%v %q", last.Status, last.Message)
	}
}

// Démarrage coûteux (premier inventaire, téléchargements) puis calme : pas d'alerte.
// Une charge qui dure au-delà du démarrage est signalée, à partir de 15 min.
func TestNoWarnForStartup(t *testing.T) {
	start := time.Now()
	s := New()
	s.at, s.started = start, start
	clock := start
	used := time.Duration(0)
	s.now = func() time.Time { return clock }
	s.read = func() selfstat.Usage { return selfstat.Usage{Own: used} }
	run := func(cost time.Duration) check.Result {
		clock = clock.Add(30 * time.Second)
		used += cost
		rs, _ := s.Run(context.Background())
		return rs[0]
	}
	for i := 0; i < 8; i++ { // 4 min à 100 % d'un cœur
		if r := run(30 * time.Second); r.Status != check.OK {
			t.Fatalf("alerte pendant le démarrage : %q", r.Message)
		}
	}
	for i := 0; i < 40; i++ { // puis 20 min calmes
		if r := run(300 * time.Millisecond); r.Status != check.OK {
			t.Fatalf("alerte après un démarrage coûteux (%d) : %q", i, r.Message)
		}
	}

	// Autre agent : charge qui ne retombe pas après le démarrage.
	s = New()
	s.at, s.started = clock, clock
	s.now = func() time.Time { return clock }
	s.read = func() selfstat.Usage { return selfstat.Usage{Own: used} }
	var last check.Result
	for i := 0; i < 32; i++ { // 16 min à 50 %
		last = run(15 * time.Second)
	}
	if last.Status != check.Warning {
		t.Fatalf("charge durable non signalée : %q", last.Message)
	}
}
