package logs

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDailyBudget(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{MaxBytes: 20000, free: func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	line := strings.Repeat("x", 180)
	for i := 0; i < 400; i++ { // ~80 ko d'infos : bien au-delà du budget
		s.Add(Entry{L: Info, H: "switch", M: line})
	}
	_, dropped, _ := s.Stats()
	if dropped == 0 {
		t.Fatal("rien d'ignoré")
	}
	s.Add(Entry{L: Err, H: "nas", M: "disque en panne"}) // encore sous le plafond : gardé
	for i := 0; i < 200; i++ {
		s.Add(Entry{L: Err, H: "switch", M: line})
	}
	s.Flush()
	b, _ := os.ReadFile(filepath.Join(dir, time.Now().UTC().Format("2006-01-02")+".jsonl"))
	if len(b) > 22000 {
		t.Fatalf("fichier du jour : %d octets pour un plafond de 20000", len(b))
	}
	for _, want := range []string{"disque en panne", "seuls les avertissements", "plafond des journaux du jour atteint"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("fichier sans %q", want)
		}
	}
}

func TestDiskFull(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	free := uint64(300 << 20) // 300 Mo libres sur 100 Go : sous le seuil d'1 Go
	s, _ := Open(dir, Options{free: func(string) (uint64, uint64, error) {
		mu.Lock()
		defer mu.Unlock()
		return free, 100 << 30, nil
	}})
	defer s.Close()
	s.checkDisk()
	s.Add(Entry{L: Err, H: "nas", M: "perdu"})
	if _, dropped, full := s.Stats(); !full || dropped != 1 {
		t.Fatalf("disque plein non respecté : %d %v", dropped, full)
	}
	mu.Lock()
	free = 50 << 30
	mu.Unlock()
	s.checkDisk()
	s.Add(Entry{L: Err, H: "nas", M: "gardé"})
	s.Flush()
	b, _ := os.ReadFile(filepath.Join(dir, time.Now().UTC().Format("2006-01-02")+".jsonl"))
	if strings.Contains(string(b), "perdu") || !strings.Contains(string(b), "gardé") {
		t.Fatalf("%s", b)
	}
}
