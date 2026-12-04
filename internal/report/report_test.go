package report

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func TestMonth(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 30, 23, 50, 0, 0, time.Local)
	r := NewRecorder(dir, "Boulangerie Martin")
	r.Now = func() time.Time { return now }
	r.Explain = func(target string) string { return target + " ne répond plus ; cause probable : Switch bureau." }
	var closed *Ledger
	r.OnClose = func(l *Ledger) { closed = l }

	tick := func(d time.Duration, res ...check.Result) {
		now = now.Add(d)
		r.Observe(res)
	}
	nas := func(st check.Status) check.Result { return check.Result{Check: "cible", Target: "NAS", Status: st} }
	tel := check.Result{Check: "cible", Target: "Téléphone", Status: check.Critical, Labels: map[string]string{check.LabelNoAlert: "true"}}
	bak := func(st check.Status) check.Result {
		return check.Result{Check: "sauvegardes", Target: "VM srv-ad (100)", Status: st, Message: "Dernier point il y a 8 h"}
	}
	upd := check.Result{Check: "mises à jour", Target: "hôte srv-web", Status: check.Warning, Message: "14 mises à jour, dont 3 de sécurité"}
	dev := check.Result{Check: "protect", Target: "Nouvel appareil aa:bb", Status: check.OK, Message: "Jamais vu avant : 192.168.1.50, Apple, arrivé à 09:12."}

	tick(0, nas(check.OK), tel, bak(check.OK))
	tick(time.Minute, nas(check.OK), tel, bak(check.OK))
	if closed != nil {
		t.Fatal("mois fermé trop tôt")
	}
	// 1er décembre : le mois de novembre se ferme.
	tick(10*time.Minute, nas(check.OK), bak(check.OK))
	if closed == nil || closed.Month != "2026-11" || closed.Avail["NAS"].Up != 60 || closed.Avail["Téléphone"] != nil {
		t.Fatalf("novembre : %+v", closed)
	}
	for i := 0; i < 60; i++ { // 1 h en ligne
		tick(time.Minute, nas(check.OK), bak(check.OK), dev)
	}
	for i := 0; i < 30; i++ { // 30 min en panne, sauvegarde en défaut ce jour-là
		tick(time.Minute, nas(check.Critical), bak(check.Warning), upd)
	}
	tick(time.Minute, nas(check.OK), bak(check.OK), upd)
	tick(time.Hour, nas(check.OK), upd) // trou de plus de 5 min : non compté

	s := Summarize(r.Current(), now)
	if s.Title != "Décembre 2026" || !s.Current || s.Site != "Boulangerie Martin" {
		t.Fatalf("%+v", s)
	}
	if len(s.Devices) != 1 || s.Devices[0].Percent != 67.03 || s.Devices[0].Down != "30 min" {
		t.Fatalf("disponibilité : %+v", s.Devices)
	}
	if len(s.Incidents) != 1 || s.Incidents[0].Duration != "30 min" || !strings.Contains(s.Incidents[0].Text, "Switch bureau") {
		t.Fatalf("incidents : %+v", s.Incidents)
	}
	if len(s.Backups) != 1 || s.Backups[0].BadDays != 1 || s.Backups[0].OKDays != 0 || s.BackupsOK != 0 {
		t.Fatalf("sauvegardes : %+v", s.Backups)
	}
	if len(s.NewDevices) != 1 || len(s.Updates) != 1 || s.Updates[0].Host != "srv-web" {
		t.Fatalf("%+v %+v", s.NewDevices, s.Updates)
	}

	// Sur disque, relu après redémarrage.
	r.Flush()
	if got := Months(dir); len(got) != 2 || got[0] != "2026-12" {
		t.Fatalf("mois : %v", got)
	}
	if err := r.MarkSent("2026-11", now); err != nil {
		t.Fatal(err)
	}
	l, _ := Load(dir, "2026-11")
	if l.Sent == nil {
		t.Fatal("envoi non noté")
	}

	pdf, err := PDF(s, "", now)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("pdf : %v", err)
	}
	if _, err := exec.LookPath("pdftotext"); err == nil {
		path := filepath.Join(dir, "r.pdf")
		os.WriteFile(path, pdf, 0o600)
		out, _ := exec.Command("pdftotext", "-layout", path, "-").Output()
		for _, want := range []string{"Rapport mensuel · Décembre 2026", "67,03 %", "cause probable : Switch bureau", "srv-web", "Apple"} {
			if !strings.Contains(string(out), want) {
				t.Errorf("PDF sans %q :\n%s", want, out)
			}
		}
	}
}
