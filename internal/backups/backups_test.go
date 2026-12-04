package backups

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func daily(target string, now time.Time, days int, size int64, dur time.Duration) []Point {
	var out []Point
	for i := days; i >= 1; i-- {
		out = append(out, Point{Target: target, Source: "Proxmox · nas", Time: now.Add(-time.Duration(i) * 24 * time.Hour).Add(2 * time.Hour),
			OK: true, Size: size, Duration: dur})
	}
	return out
}

func find(items []Item, target string) Item {
	for _, it := range items {
		if it.Target == target {
			return it
		}
	}
	return Item{}
}

func TestAnalyze(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	var pts []Point
	pts = append(pts, daily("VM ok (100)", now, 7, 10e9, 20*time.Minute)...)

	// Taille divisée par 5 la dernière nuit.
	small := daily("VM petite (101)", now, 7, 10e9, 0)
	small[len(small)-1].Size = 2e9
	pts = append(pts, small...)

	// Plus rien depuis 4 jours.
	old := daily("VM vieille (102)", now.Add(-4*24*time.Hour), 3, 1e9, 0)
	pts = append(pts, old...)

	// Point valide, puis deux échecs.
	pts = append(pts, daily("VM échecs (103)", now.Add(-2*24*time.Hour), 3, 1e9, 0)...)
	pts = append(pts, Point{Target: "VM échecs (103)", Time: now.Add(-30 * time.Hour)},
		Point{Target: "VM échecs (103)", Time: now.Add(-6 * time.Hour)})

	// Aucun point valide : dernier point à la vérification ratée.
	pts = append(pts, Point{Target: "VM jamais (104)", Time: now.Add(-time.Hour), OK: true, Verified: "failed"})

	// Durée triplée.
	slow := daily("Sauvegarde « Photos »", now, 5, 0, 20*time.Minute)
	slow[len(slow)-1].Duration = 2 * time.Hour
	pts = append(pts, slow...)

	items := Analyze(pts, now, 26*time.Hour)
	if items[0].Status != check.Critical {
		t.Fatalf("les pires d'abord : %+v", items[0])
	}
	cases := map[string]struct {
		st   check.Status
		want string
	}{
		"VM ok (100)":           {check.OK, "7 point(s) depuis le 27/11"},
		"VM petite (101)":       {check.Warning, "taille anormalement faible (2,0 Go, habituellement 10,0 Go)"},
		"VM vieille (102)":      {check.Critical, "trop ancien (4 jours)"},
		"VM échecs (103)":       {check.Warning, "2 échec(s) depuis le dernier point valide"},
		"VM jamais (104)":       {check.Critical, "Aucun point de restauration valide (1 échec(s))"},
		"Sauvegarde « Photos »": {check.Warning, "durée anormale (2 h 00, habituellement 20 min)"},
	}
	for target, c := range cases {
		it := find(items, target)
		if it.Status != c.st || !strings.Contains(it.Message, c.want) {
			t.Errorf("%s : %s %q, attendu %s %q", target, it.Status, it.Message, c.st, c.want)
		}
	}
	if ok := find(items, "VM ok (100)"); ok.Points != 7 || ok.AgeH != 22 || ok.Size != 10e9 {
		t.Errorf("détails : %+v", ok)
	}
}

func TestHistory(t *testing.T) {
	now := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	pts := daily("VM a (1)", now, 3, 1e9, 0)
	path := filepath.Join(t.TempDir(), "backups.json")
	a := New(path, 0, SourceFunc(func(context.Context) ([]Point, error) { return pts, nil }))
	a.Now = func() time.Time { return now }

	// Un échec dans la nuit…
	pts = append(pts, Point{Target: "VM a (1)", Time: now.Add(-time.Hour)})
	if _, err := a.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// …puis une relance réussie le matin : la journée reste marquée.
	now = now.Add(7 * time.Hour)
	pts = append(pts, Point{Target: "VM a (1)", Time: now.Add(-time.Hour), OK: true, Size: 1e9})
	res, _ := a.Run(context.Background())
	if len(res) != 1 || res[0].Status != check.OK {
		t.Fatalf("mesure : %+v", res)
	}
	h := a.Items()[0].History
	if len(h) != 1 || h[0].Date != "2026-12-04" || h[0].Status != check.Warning || h[0].Points != 4 {
		t.Fatalf("historique : %+v", h)
	}

	// Rechargé depuis le disque, tronqué à 90 jours.
	b := New(path, 0)
	if len(b.hist["VM a (1)"]) != 1 {
		t.Fatalf("historique relu : %+v", b.hist)
	}
	b.Sources = []Source{SourceFunc(func(context.Context) ([]Point, error) { return pts, nil })}
	b.Now = func() time.Time { return now.AddDate(0, 0, 91) }
	b.Run(context.Background())
	if h := b.Items()[0].History; len(h) != 1 || h[0].Date != "2027-03-05" {
		t.Fatalf("90 jours : %+v", h)
	}
}

func TestBytes(t *testing.T) {
	for in, want := range map[int64]string{512: "512 o", 1500: "1,5 Ko", 2_300_000_000: "2,3 Go", 4e12: "4,0 To"} {
		if got := Bytes(in); got != want {
			t.Errorf("%d : %q", in, got)
		}
	}
}
