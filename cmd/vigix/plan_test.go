package main

import (
	"testing"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/license"
)

func TestApplyPlan(t *testing.T) {
	old := license.PublicKey
	license.PublicKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" // clé présente : licences vérifiées, aucune chargée → gratuit
	t.Cleanup(func() { license.PublicKey = old })
	lic := license.Open(t.TempDir())
	in := []check.Result{
		{Check: "resources", Target: "cpu"},
		{Check: "journaux", Target: "Message critique"},
		{Check: "protect", Target: "Nouvel appareil x"},
		{Check: "protect", Target: "Surveillance du réseau", Labels: map[string]string{"locked": "true"}},
	}
	out := applyPlan(append([]check.Result(nil), in...), lic)
	if len(out) != 3 || out[1].Check != "journaux" || out[2].Labels["locked"] != "true" {
		t.Fatalf("gratuit : %+v", out)
	}
	if memberLimit(lic) != 2 {
		t.Fatalf("gratuit : 3 hôtes, soit le hub et 2 agents (%d)", memberLimit(lic))
	}
	license.PublicKey = "" // version sans clé : tout est débloqué
	if out := applyPlan(append([]check.Result(nil), in...), lic); len(out) != 4 || memberLimit(lic) != -1 {
		t.Fatalf("dev : %+v", out)
	}
	if out := applyPlan(append([]check.Result(nil), in...), nil); len(out) != 4 {
		t.Fatal("sans licence chargée, rien n'est retiré")
	}
}
