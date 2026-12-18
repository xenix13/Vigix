package logs

import (
	"testing"

	"github.com/xenix13/vigix/internal/config"
)

func TestClassify(t *testing.T) {
	c := &Classifier{}
	cases := []struct {
		e    Entry
		want string
	}{
		{Entry{S: "sshd", M: "Failed password for root from 1.2.3.4 port 22"}, "Sécurité"},
		{Entry{S: "Microsoft-Windows-Security-Auditing", M: "Échec d'ouverture de session", F: map[string]string{"événement": "4625", "journal": "Security"}}, "Sécurité"},
		{Entry{S: "EventLog", M: "L'arrêt système précédent était inattendu", F: map[string]string{"événement": "6008", "journal": "System"}}, "Système"},
		{Entry{S: "kernel", M: "e1000e: eno1 NIC Link is Down"}, "Réseau"},
		{Entry{S: "kernel", M: "ata3.00: failed command: READ FPDMA QUEUED"}, "Matériel"},
		{Entry{S: "kernel", M: "Out of memory: Killed process 812 (java)"}, "Système"},
		{Entry{S: "vzdump", M: "INFO: Finished Backup of VM 100"}, "Sauvegardes"},
		{Entry{S: "unattended-upgrades", M: "Packages that will be upgraded: openssl"}, "Mises à jour"},
		{Entry{S: "dockerd", M: "container exited"}, "Applications"},
		{Entry{H: "switch", M: "Port 5 link up 1000Mbps"}, "Réseau"},
		{Entry{S: "cron", M: "(root) CMD (run-parts /etc/cron.hourly)"}, "Système"},
		{Entry{S: "monappli", M: "les données des groupes sont à jour"}, "Autres"}, // ni « ups » ni « ata »
	}
	for _, tc := range cases {
		e := tc.e
		if got := c.Classify(&e); got != tc.want {
			t.Errorf("%q / %q : %s, attendu %s", e.S, e.M, got, tc.want)
		}
	}

	// Règles de l'utilisateur : avant le classement automatique, critères combinés.
	c.Set([]config.LogCategory{
		{Category: "Sauvegardes", EventIDs: []string{"190"}, Sources: []string{"Veeam MP"}},
		{Category: "Imprimantes", Keywords: []string{"spooler", "toner"}},
		{Category: "", Keywords: []string{"ignorée"}}, // invalide
	})
	if len(c.Rules()) != 2 {
		t.Fatalf("%+v", c.Rules())
	}
	veeam := Entry{S: "Veeam MP", M: "Job finished", F: map[string]string{"événement": "190"}}
	other := Entry{S: "Veeam MP", M: "Job finished", F: map[string]string{"événement": "191"}}
	toner := Entry{S: "kernel", M: "Toner bas sur l'imprimante de l'accueil"}
	if c.Classify(&veeam) != "Sauvegardes" || c.Classify(&toner) != "Imprimantes" || c.Classify(&other) == "Imprimantes" {
		t.Fatalf("%s %s %s", c.Classify(&veeam), c.Classify(&toner), c.Classify(&other))
	}
}
