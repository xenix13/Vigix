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

func TestSetUplink(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/vigix.yaml"
	os.WriteFile(path, []byte("# ma conf\nsite: Maison\napi:\n  token: \"0123456789abcdef0123456789\"\n"), 0o600)
	if err := SetUplink(path, "Imprimante", "Switch bureau"); err != nil {
		t.Fatal(err)
	}
	if err := SetUplink(path, "NAS", "Switch bureau"); err != nil {
		t.Fatal(err)
	}
	if err := SetUplink(path, "Imprimante", ""); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Map.Uplinks) != 1 || cfg.Map.Uplinks["NAS"] != "Switch bureau" {
		t.Fatalf("liens : %v", cfg.Map.Uplinks)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# ma conf") {
		t.Fatal("commentaire perdu")
	}
}

func TestAlertDefaultsAndExplicitChoice(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		tg   Target
		want bool
	}{
		{Target{Role: "NAS"}, true},
		{Target{Role: "Borne Wi-Fi"}, true},
		{Target{Role: "Téléphone / tablette"}, false},
		{Target{Role: "Imprimante"}, false},
		{Target{}, true},                          // ajoutée à la main : sans doute importante
		{Target{MAC: "6a:3f:91:0c:22:e5"}, false}, // trouvée par le scan, rôle inconnu
		{Target{Role: "Appareil", MAC: "aa:bb:cc:dd:ee:ff"}, false},
		{Target{Role: "VM srv-jellyfin"}, true},
		{Target{Role: "Contrôleur de domaine (AD)"}, true},
		{Target{Role: "Passerelle / box"}, true},
		{Target{Role: "Téléphone / tablette", Alert: &yes}, true},
		{Target{Role: "NAS", Alert: &no}, false},
	} {
		if got := c.tg.Alerts(); got != c.want {
			t.Errorf("%+v : %v, attendu %v", c.tg.Role, got, c.want)
		}
	}
	dir := t.TempDir()
	path := dir + "/vigix.yaml"
	os.WriteFile(path, []byte("site: M\ntargets:\n  - name: Imprimante\n    address: 10.0.0.5\n    role: Imprimante\n    alert: false   # pas un hôte\n"), 0o600)
	if err := SetTargetAlert(path, "Imprimante", true); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || !cfg.Targets[0].Alerts() {
		t.Fatalf("activation non prise en compte : %v", err)
	}
}

func TestSetLogForward(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vigix.yaml")
	os.WriteFile(path, []byte("site: Maison # mon site\nlogs:\n  retention_days: 3 # court\n"), 0o600)
	if err := SetLogForward(path, &LogForward{Host: "graylog.lan", Port: 12201, Protocol: "tcp", MinLevel: "avertissement"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# mon site") || !strings.Contains(string(b), "retention_days: 3 # court") {
		t.Fatalf("commentaires perdus :\n%s", b)
	}
	c, err := Load(path)
	if err != nil || c.Logs.Forward == nil || c.Logs.Forward.Host != "graylog.lan" || c.Logs.Forward.Protocol != "tcp" || c.Logs.RetentionDays != 3 {
		t.Fatalf("%v %+v", err, c.Logs)
	}
	SetLogForward(path, &LogForward{Host: "10.0.0.5"}) // remplacé, pas ajouté
	c, _ = Load(path)
	if c.Logs.Forward.Host != "10.0.0.5" || c.Logs.Forward.Protocol != "" {
		t.Fatalf("%+v", c.Logs.Forward)
	}
	SetLogForward(path, nil)
	if c, _ = Load(path); c.Logs.Forward != nil {
		t.Fatal("non retiré")
	}
}

func TestSetLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vigix.yaml")
	os.WriteFile(path, []byte("site: Maison\nflows:\n  netflow: \":2055\" # routeur\n"), 0o600)
	if err := SetLocation(path, "48.1173,-1.6778", "Rennes"); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil || c.Flows.Location != "48.1173,-1.6778" || c.Flows.LocationName != "Rennes" || c.Flows.NetFlow != ":2055" {
		t.Fatalf("%v %+v", err, c.Flows)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "# routeur") {
		t.Fatalf("commentaire perdu :\n%s", b)
	}
	SetLocation(path, "", "")
	if c, _ = Load(path); c.Flows.Location != "" || c.Flows.LocationName != "" {
		t.Fatalf("non retiré : %+v", c.Flows)
	}
}

func TestSetTargetSNMP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vigix.yaml")
	os.WriteFile(path, []byte("site: Test\ntargets:\n  - name: Switch\n    address: 192.168.1.2 # bureau\n"), 0o600)
	if err := SetTargetSNMP(path, "Switch", &SNMP{Version: "2c", Community: "secret"}); err != nil {
		t.Fatal(err)
	}
	if err := SetTargetSNMP(path, "Switch", &SNMP{Version: "3", User: "vigix", AuthPass: "motdepasse1"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Targets[0].SNMP == nil || cfg.Targets[0].SNMP.User != "vigix" || cfg.Targets[0].SNMP.Community != "" {
		t.Fatalf("%v %+v", err, cfg.Targets)
	}
	b, _ := os.ReadFile(path)
	if strings.Count(string(b), "snmp:") != 1 || !strings.Contains(string(b), "# bureau") {
		t.Fatalf("%s", b)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("droits %v", fi.Mode())
	}
	if err := SetTargetSNMP(path, "Switch", nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "snmp") {
		t.Fatalf("%s", b)
	}
	if SetTargetSNMP(path, "Inconnu", &SNMP{}) == nil {
		t.Fatal("cible inconnue acceptée")
	}
}
