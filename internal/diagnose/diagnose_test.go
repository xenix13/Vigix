package diagnose

import (
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/logs"
)

func res(target string, st check.Status) check.Result {
	return check.Result{Check: "cible", Target: target, Status: st}
}

func TestUpstreamCause(t *testing.T) {
	now := time.Date(2026, 12, 4, 14, 1, 0, 0, time.UTC)
	e := New(func() map[string]string {
		return map[string]string{"NAS": "Switch bureau", "PC1": "Switch bureau", "Imprimante": "Switch bureau",
			"Switch bureau": "Box"}
	})
	e.Loc = time.UTC
	e.Now = func() time.Time { return now }
	e.AddLog(logs.Entry{T: now.Add(-30 * time.Second).UnixMilli(), L: 6, H: "switch bureau",
		M: "System reboot requested by watchdog"})
	e.AddLog(logs.Entry{T: now.UnixMilli(), L: 6, H: "nas", M: "tout va bien"}) // ni erreur ni indice : ignoré

	e.Observe([]check.Result{res("Switch bureau", check.Critical), res("NAS", check.OK), res("Box", check.OK)})
	now = now.Add(time.Minute)
	e.Observe([]check.Result{res("Switch bureau", check.Critical), res("NAS", check.Critical),
		res("PC1", check.Critical), res("Imprimante", check.OK), res("Box", check.OK)})

	got := e.Explain("NAS")
	for _, want := range []string{"NAS ne répond plus depuis 14 h 02", "cause probable : Switch bureau, dont il dépend, est tombé à 14 h 01",
		"dernier journal de Switch bureau à 14 h 00 : « System reboot requested by watchdog »",
		"2 appareils derrière Switch bureau sont touchés"} {
		if !strings.Contains(got, want) {
			t.Errorf("phrase sans %q :\n%s", want, got)
		}
	}
	inc := e.Incidents()
	if len(inc) != 3 || inc[0].Target != "Switch bureau" || inc[0].Cause != "" || inc[0].Impact != 2 {
		t.Fatalf("incidents : %+v", inc)
	}
	if e.Explain("Imprimante") != "" {
		t.Error("un appareil qui répond n'a pas de diagnostic")
	}

	// Tout revient : plus rien.
	e.Observe([]check.Result{res("Switch bureau", check.OK), res("NAS", check.OK), res("PC1", check.OK)})
	if len(e.Incidents()) != 0 {
		t.Error("incidents restés après le retour")
	}
}

func TestAloneAndAgent(t *testing.T) {
	now := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	e := New(nil)
	e.Loc = time.UTC
	e.Now = func() time.Time { return now }
	e.AddLog(logs.Entry{T: now.Add(-2 * time.Minute).UnixMilli(), L: 3, H: "srv-web", M: "Out of memory: Killed process 812 (java)"})
	e.Observe([]check.Result{{Check: "agent", Target: "agent srv-web", Status: check.Critical}})
	got := e.Explain("agent srv-web")
	want := "srv-web ne répond plus depuis 09 h 30 ; dernier journal à 09 h 28 : « Out of memory: Killed process 812 (java) »."
	if got != want {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestLogPruning(t *testing.T) {
	now := time.Now()
	e := New(nil)
	e.Now = func() time.Time { return now }
	e.AddLog(logs.Entry{T: now.Add(-time.Hour).UnixMilli(), L: 2, M: "vieux"})
	e.AddLog(logs.Entry{T: now.UnixMilli(), L: 2, M: "récent"})
	if len(e.recent) != 1 || e.recent[0].M != "récent" {
		t.Fatalf("journaux retenus : %+v", e.recent)
	}
}

func TestUnwatchedIgnored(t *testing.T) {
	e := New(nil)
	e.Observe([]check.Result{{Check: "cible", Target: "PC-compta", Status: check.Critical,
		Labels: map[string]string{check.LabelNoAlert: "true"}}})
	if len(e.Incidents()) != 0 || e.Explain("PC-compta") != "" {
		t.Fatal("un poste non surveillé ne doit pas apparaître dans le diagnostic")
	}
}
