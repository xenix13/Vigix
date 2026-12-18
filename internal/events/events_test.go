package events

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/check"
)

func TestIncidents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")
	now := time.Date(2026, 12, 18, 14, 10, 0, 0, time.UTC)
	l := New(path)
	l.Now = func() time.Time { return now }
	start := now.Add(-2 * time.Minute)

	l.Record(alert.Notification{Check: "agent", Target: "agent srv", Status: check.Warning, Message: "lent", Since: start})
	l.Record(alert.Notification{Check: "agent", Target: "agent srv", Status: check.Critical, Message: "injoignable", Since: now})
	l.Record(alert.Notification{Check: "cible", Target: "NAS", Recovery: true, Status: check.OK, Since: now}) // rien d'ouvert
	now = now.Add(33 * time.Minute)
	l.Record(alert.Notification{Check: "agent", Target: "agent srv", Recovery: true, Status: check.OK, Since: now})

	got := New(path) // relu depuis le disque
	got.Now = l.Now
	ev := got.List(30, "")
	if len(ev) != 1 {
		t.Fatalf("%+v", ev)
	}
	e := ev[0]
	if e.Status != check.Critical || e.Message != "injoignable" || !e.Start.Equal(start) || e.End == nil || e.End.Sub(e.Start) != 35*time.Minute {
		t.Fatalf("%+v", e)
	}
	if len(got.List(30, "AGENT SRV")) != 1 || len(got.List(30, "NAS")) != 0 {
		t.Fatal("filtre par élément")
	}
	// 91 jours plus tard : oublié.
	now = now.Add(91 * 24 * time.Hour)
	got.Record(alert.Notification{Check: "cible", Target: "Box", Status: check.Critical, Since: now})
	if ev := got.List(0, ""); len(ev) != 1 || ev[0].Target != "Box" || ev[0].End != nil {
		t.Fatalf("%+v", ev)
	}
}
