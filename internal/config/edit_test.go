package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# Mon commentaire en tête
site: "Maison"
targets:
  # la box
  - name: "Box"
    address: 192.168.1.1
  - name: "Téléphone"
    address: 192.168.1.50
    alert: false   # nomade
`

func TestEdits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vigix.yaml")
	os.WriteFile(p, []byte(sample), 0o600)

	if err := SetMuted(p, "docker|nextcloud", true); err != nil {
		t.Fatal(err)
	}
	SetMuted(p, "docker|nextcloud", true) // pas de doublon
	if err := SetTargetAlert(p, "Téléphone", true); err != nil {
		t.Fatal(err)
	}
	if err := SetTargetAlert(p, "Box", false); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Muted) != 1 || c.Muted[0] != "docker|nextcloud" {
		t.Errorf("muted : %v", c.Muted)
	}
	if c.Targets[0].Alerts() || !c.Targets[1].Alerts() {
		t.Errorf("alertes des cibles : box=%v téléphone=%v", c.Targets[0].Alerts(), c.Targets[1].Alerts())
	}
	b, _ := os.ReadFile(p)
	for _, keep := range []string{"# Mon commentaire en tête", "# la box"} {
		if !strings.Contains(string(b), keep) {
			t.Errorf("commentaire perdu : %q\n%s", keep, b)
		}
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("droits modifiés : %v", info.Mode().Perm())
	}

	SetMuted(p, "docker|nextcloud", false)
	if c, _ := Load(p); len(c.Muted) != 0 {
		t.Errorf("muted non vidé : %v", c.Muted)
	}
	if err := SetTargetAlert(p, "Inconnu", false); err == nil {
		t.Error("une cible inconnue doit être refusée")
	}
}
