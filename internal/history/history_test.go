package history

import (
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func TestAddQuery(t *testing.T) {
	s := New()
	base := time.Now().Add(-3 * time.Hour).Truncate(time.Minute)
	for i := 0; i < 180; i++ { // une mesure par minute pendant 3 h
		at := base.Add(time.Duration(i) * time.Minute)
		s.Add([]check.Result{
			{Check: "resources", Target: "cpu", Value: float64(i % 100), Unit: "%"},
			{Check: "resources", Target: "[nas] ram", Value: 50, Unit: "%", Labels: map[string]string{"agent": "nas"}},
			{Check: "docker", Target: "plex", Status: check.OK}, // pas de valeur chiffrée : ignoré
		}, at)
		s.Add([]check.Result{{Check: "resources", Target: "cpu", Value: 100, Unit: "%"}}, at.Add(30*time.Second))
	}

	all := s.Query("", "", 24*time.Hour, 0)
	if len(all) != 2 {
		t.Fatalf("attendu 2 séries, obtenu %d", len(all))
	}
	hub := s.Query("-", "", 24*time.Hour, 0)
	if len(hub) != 1 || hub[0].Target != "cpu" || len(hub[0].Points) != 180 {
		t.Fatalf("série du hub inattendue : %+v", hub)
	}
	if v := hub[0].Points[10].V; v != 55 { // moyenne de 10 et 100 dans la même minute
		t.Errorf("moyenne par minute : attendu 55, obtenu %v", v)
	}
	if nas := s.Query("nas", "", time.Hour, 0); len(nas) != 1 || len(nas[0].Points) > 61 {
		t.Errorf("filtre agent + période : %+v", nas)
	}
	if small := s.Query("-", "", 24*time.Hour, 60); len(small[0].Points) != 60 {
		t.Errorf("réduction à 60 points : obtenu %d", len(small[0].Points))
	}
}

func TestRetention(t *testing.T) {
	s := New()
	old := time.Now().Add(-30 * time.Hour)
	s.Add([]check.Result{{Check: "c", Target: "t", Value: 1, Unit: "%"}}, old)
	s.Add([]check.Result{{Check: "c", Target: "t", Value: 2, Unit: "%"}}, time.Now())
	if got := s.Query("", "", 48*time.Hour, 0); len(got[0].Points) != 1 {
		t.Fatalf("les points de plus de 24 h doivent être purgés : %+v", got[0].Points)
	}
}
