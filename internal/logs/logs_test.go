package logs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	q := Parse(`niveau:erreur+ hôte:pve,NAS source:sshd "mot de passe" -cron root`)
	for l := 0; l <= 3; l++ {
		if !q.Levels[l] {
			t.Fatalf("niveau %d absent", l)
		}
	}
	if q.Levels[4] || q.Levels[6] {
		t.Fatal("niveaux en trop")
	}
	if len(q.Hosts) != 2 || q.Hosts[1] != "NAS" || q.Sources[0] != "sshd" {
		t.Fatalf("hôtes/sources : %+v", q)
	}
	if len(q.Terms) != 2 || q.Terms[0] != "mot de passe" || q.Terms[1] != "root" || q.Exclude[0] != "cron" {
		t.Fatalf("mots : %q %q", q.Terms, q.Exclude)
	}
	if q := Parse("niveau:avert"); !q.Levels[4] || q.Levels[3] {
		t.Fatal("niveau exact")
	}
}

func TestStockageEtRecherche(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	at := func(min int) int64 { return now.Add(time.Duration(-min) * time.Minute).UnixMilli() }

	s.Add(Entry{T: at(50), L: Info, H: "pve", S: "sshd", M: "Accepted publickey for root from 192.168.1.20"})
	for i := 0; i < 14; i++ { // regroupées
		s.Add(Entry{T: at(30) + int64(i), L: Err, H: "DC01", S: "Security", M: "Échec d'ouverture de session pour « administrateur »"})
	}
	s.Add(Entry{T: at(10), L: Crit, H: "NAS", S: "kernel", M: "md2 : disque retiré, grappe dégradée"})
	s.Add(Entry{T: at(5), L: Debug, H: "pve", S: "x", M: "ignorée (débogage)"})
	s.Add(Entry{T: at(2), L: Warning, H: "pve", S: "smartd", M: "température 52 °C"})

	q := Parse("")
	q.Since, q.Until = now.Add(-time.Hour), now.Add(time.Minute)
	r := s.Search(q)
	if r.Total != 17 {
		t.Fatalf("total %d", r.Total)
	}
	if len(r.Entries) != 4 || r.Entries[0].S != "smartd" || r.Entries[2].N != 14 {
		t.Fatalf("lignes : %+v", r.Entries)
	}
	if r.Levels["crit"] != 1 || r.Levels["err"] != 14 || r.Levels["warn"] != 1 || r.Levels["info"] != 1 || r.Levels["debug"] != 0 {
		t.Fatalf("niveaux : %v", r.Levels)
	}
	if r.Hosts[0].Name != "DC01" || r.Hosts[0].N != 14 {
		t.Fatalf("hôtes : %v", r.Hosts)
	}
	bars := 0
	for _, b := range r.Hist {
		bars += b.Crit + b.Err + b.Warn + b.Info
	}
	if bars != 17 || len(r.Hist) != 48 {
		t.Fatalf("histogramme : %d sur %d barres", bars, len(r.Hist))
	}

	q = Parse("niveau:erreur+ -grappe")
	q.Since, q.Until = now.Add(-time.Hour), now.Add(time.Minute)
	if r := s.Search(q); r.Total != 14 {
		t.Fatalf("erreur+ sans grappe : %d", r.Total)
	}
	q = Parse(`hôte:pve "192.168"`)
	q.Since, q.Until = now.Add(-time.Hour), now.Add(time.Minute)
	if r := s.Search(q); r.Total != 1 || r.Entries[0].S != "sshd" {
		t.Fatalf("hôte + texte : %+v", r)
	}
	// Pagination : limite et « plus ancien ».
	q = Parse("")
	q.Since, q.Until, q.Limit = now.Add(-time.Hour), now.Add(time.Minute), 2
	if r := s.Search(q); len(r.Entries) != 2 || !r.More {
		t.Fatalf("limite : %+v", r.Entries)
	}

	p := s.Patterns(Query{Since: now.Add(-time.Hour), Until: now}, 5)
	if len(p) != 1 || p[0].N != 14 || p[0].Text != "Échec d'ouverture de session pour «*»" {
		t.Fatalf("motifs : %+v", p)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"Accepted publickey for root from 192.168.1.20 port 51234":   "Accepted publickey for root from * port *",
		`Connexion sortante bloquée : 192.168.1.42 → 103.4.5.6:7000`: "Connexion sortante bloquée : * → *",
		"ata3.00: erreur secteur 1873220112":                         "ata*: erreur secteur *",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}

func TestMenage(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"2026-11-20", "2026-11-30", "2026-12-03"} {
		_ = os.WriteFile(filepath.Join(dir, d+".jsonl"), []byte("{}\n"), 0o600)
	}
	s := &Store{dir: dir, opt: Options{Retention: 7 * 24 * time.Hour, MaxBytes: 1 << 20}, now: func() time.Time {
		return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	}}
	s.prune()
	if _, err := os.Stat(filepath.Join(dir, "2026-11-20.jsonl")); err == nil {
		t.Fatal("jour trop ancien gardé")
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-11-30.jsonl")); err != nil {
		t.Fatal("jour récent supprimé")
	}
}

func TestSearchByCategory(t *testing.T) {
	s, _ := Open(t.TempDir(), Options{})
	defer s.Close()
	s.Add(Entry{L: Err, H: "srv", S: "sshd", M: "Failed password for admin"})
	s.Add(Entry{L: Info, H: "srv", S: "vzdump", M: "Finished Backup of VM 100"})
	s.Add(Entry{L: Info, H: "srv", S: "vzdump", M: "Finished Backup of VM 101"})
	q := Parse("cat:Sauvegardes")
	q.Until = time.Now().Add(time.Minute)
	q.Since = q.Until.Add(-time.Hour)
	r := s.Search(q)
	if r.Total != 2 || r.Cats["Sauvegardes"] != 2 || r.Entries[0].C != "Sauvegardes" {
		t.Fatalf("%+v", r)
	}
	all := Parse("")
	all.Since, all.Until = q.Since, q.Until
	if p := s.PatternsMin(all, 10, 1); len(p) != 2 || p[0].Category != "Sécurité" {
		t.Fatalf("résumé : %+v", p)
	}
}
