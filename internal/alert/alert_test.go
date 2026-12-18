package alert

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func res(s check.Status) []check.Result {
	return []check.Result{{Check: "cible", Target: "NAS", Status: s, Message: "msg"}}
}

func TestTracker(t *testing.T) {
	tr := NewTracker(3)
	steps := []struct {
		status check.Status
		alerts int
		why    string
	}{
		{check.OK, 0, "référence"},
		{check.Critical, 0, "1er échec"},
		{check.Critical, 0, "2e échec"},
		{check.Critical, 1, "3e échec : alerte"},
		{check.Critical, 0, "déjà annoncé"},
		{check.OK, 1, "retour à la normale"},
		{check.Critical, 0, "nouvelle panne, 1er échec"},
		{check.OK, 0, "panne trop courte : pas d'alerte"},
	}
	for _, s := range steps {
		if got := len(tr.Update(res(s.status))); got != s.alerts {
			t.Fatalf("%s : attendu %d alerte(s), obtenu %d", s.why, s.alerts, got)
		}
	}
}

func TestTrackerReferenceDown(t *testing.T) {
	tr := NewTracker(1)
	if n := tr.Update(res(check.Critical)); len(n) != 0 {
		t.Fatal("la première collecte ne doit rien envoyer")
	}
	if n := tr.Update(res(check.OK)); len(n) != 1 || !n[0].Recovery {
		t.Fatal("le rétablissement d'une cible en panne au démarrage doit être annoncé")
	}
}

func TestNoAlertLabel(t *testing.T) {
	tr := NewTracker(1)
	pc := func(s check.Status) []check.Result {
		return []check.Result{{Check: "cible", Target: "PC", Status: s, Labels: map[string]string{check.LabelNoAlert: "true"}}}
	}
	tr.Update(pc(check.OK))
	if n := tr.Update(pc(check.Critical)); len(n) != 0 {
		t.Fatal("une cible alert: false ne doit jamais alerter")
	}
}

func TestNtfy(t *testing.T) {
	var title, prio, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		title, prio = r.Header.Get("Title"), r.Header.Get("Priority")
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	defer srv.Close()

	n := &Ntfy{URL: srv.URL}
	err := n.Notify(context.Background(), Notification{Title: "🔴 NAS : problème critique", Message: "Injoignable", Status: check.Critical})
	if err != nil {
		t.Fatal(err)
	}
	if title != "🔴 NAS : problème critique" || prio != "5" || body != "Injoignable" {
		t.Fatalf("reçu title=%q priority=%q body=%q", title, prio, body)
	}
}

func TestSinceIsFirstBadCollection(t *testing.T) {
	now := time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)
	tr := NewTracker(3)
	tr.Now = func() time.Time { return now }
	r := func(s check.Status) []check.Result { return []check.Result{{Check: "cible", Target: "NAS", Status: s}} }
	tr.Update(r(check.OK))
	first := now.Add(time.Minute)
	var got []Notification
	for i := 1; i <= 3; i++ {
		now = now.Add(time.Minute)
		got = tr.Update(r(check.Critical))
	}
	if len(got) != 1 || !got[0].Since.Equal(first) || got[0].Check != "cible" {
		t.Fatalf("%+v", got)
	}
	now = now.Add(time.Minute)
	if got = tr.Update(r(check.OK)); len(got) != 1 || !got[0].Recovery || !got[0].Since.Equal(now) {
		t.Fatalf("%+v", got)
	}
}
