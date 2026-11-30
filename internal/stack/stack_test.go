package stack

import (
	"errors"
	"testing"
	"time"
)

func TestElection(t *testing.T) {
	t0 := time.Now()
	peers := []Peer{
		{ID: "hub", Priority: PriorityHub},
		{ID: "a", Priority: PriorityMember, Joined: t0},
		{ID: "b", Priority: PriorityMember, Joined: t0.Add(time.Hour)},
	}
	e := NewElection("b")
	if m := e.Master(peers, true, false); m != "hub" {
		t.Fatalf("tous joignables : %s, attendu hub", m)
	}
	down := errors.New("pas de réponse")
	for i := 0; i < 2; i++ {
		e.Observe("hub", Status{}, down)
	}
	if m := e.Master(peers, true, false); m != "hub" {
		t.Fatalf("2 échecs ne suffisent pas : %s", m)
	}
	e.Observe("hub", Status{}, down)
	if m := e.Master(peers, true, false); m != "a" {
		t.Fatalf("hub tombé : %s, attendu a (le plus ancien)", m)
	}
	e.Observe("a", Status{}, down)
	e.Observe("a", Status{}, down)
	e.Observe("a", Status{}, down)
	if m := e.Master(peers, true, false); m != "b" {
		t.Fatalf("hub et a tombés : %s, attendu b", m)
	}
	// le hub revient : préemption, il reprend la main
	e.Observe("hub", Status{ID: "hub"}, nil)
	if m := e.Master(peers, true, false); m != "hub" {
		t.Fatalf("retour du hub : %s", m)
	}
	// sans préemption, b (maître déclaré) garde la main — vu depuis a
	ea := NewElection("a")
	ea.Observe("b", Status{ID: "b", Master: true}, nil)
	if m := ea.Master(peers, false, false); m != "b" {
		t.Fatalf("sans préemption : %s, attendu b", m)
	}
	// bascule manuelle : le hub cède sa place
	eh := NewElection("hub")
	if m := eh.Master(peers, true, true); m != "a" {
		t.Fatalf("hub qui cède : %s, attendu a", m)
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	f := OpenFile(dir)
	if f.Get() != nil {
		t.Fatal("état inattendu")
	}
	st := &State{Site: "Maison", Token: "abcdefghijklmnopqrstuvwxyz", Peers: []Peer{{ID: "x"}}}
	if err := f.Put(st); err != nil {
		t.Fatal(err)
	}
	if g := OpenFile(dir).Get(); g == nil || g.Site != "Maison" {
		t.Fatalf("relecture : %+v", g)
	}
}
