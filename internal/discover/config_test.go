package discover

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xenix13/vigix/internal/config"
)

// La config générée par discover doit être relue sans erreur par l'agent.
func TestGeneratedConfigLoads(t *testing.T) {
	hosts := []Host{
		{IP: "192.168.1.1", MAC: "a0:63:91:00:00:01", Role: "Passerelle / box", Ports: []int{80, 443}, Hints: []string{"passerelle par défaut"}},
		{IP: "192.168.1.20", Name: "borne.lan", Role: "Borne Wi-Fi", Vendor: "NETGEAR", Title: "WAX214v2", Ports: []int{22, 443}},
		{IP: "192.168.1.50", Role: "Téléphone / tablette"},
	}
	path := filepath.Join(t.TempDir(), "vigix.yaml")
	f, _ := os.Create(path)
	settings := Settings{Site: "Maison", NtfyURL: "https://ntfy.sh/vigix-abc",
		Proxmox: &config.Proxmox{URL: "https://127.0.0.1:8006", TokenID: "vigix@pve!monitoring", TokenSecret: "s3cr3t", InsecureTLS: true}}
	if err := WriteConfig(f, hosts, settings); err != nil {
		t.Fatal(err)
	}
	f.Close()

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Targets) != 3 || cfg.Targets[1].Name != "borne.lan" || cfg.Targets[1].Ports[1] != 443 || cfg.AlertAfter != 3 {
		t.Fatalf("config relue incorrecte : %+v", cfg)
	}
	if cfg.Targets[0].Alerts() == false || cfg.Targets[2].Alerts() == true {
		t.Fatalf("la box doit alerter, le téléphone non : %v / %v", cfg.Targets[0].Alert, cfg.Targets[2].Alert)
	}
	if cfg.Site != "Maison" || cfg.Ntfy.URL != "https://ntfy.sh/vigix-abc" || cfg.Proxmox.TokenSecret != "s3cr3t" || !cfg.Proxmox.InsecureTLS {
		t.Fatalf("réglages relus incorrects : %+v", cfg)
	}
}
