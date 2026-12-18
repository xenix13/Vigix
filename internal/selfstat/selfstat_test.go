package selfstat

import (
	"os/exec"
	"runtime"
	"testing"
)

func TestRecordAndNow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	before := Now()
	if _, err := Output(exec.Command("sh", "-c", "i=0; while [ $i -lt 20000 ]; do i=$((i+1)); done")); err != nil {
		t.Fatal(err)
	}
	after := Now()
	if after.Children <= before.Children || after.Runs["sh"] != before.Runs["sh"]+1 {
		t.Fatalf("commande non comptée : %+v → %+v", before, after)
	}
	if after.RSS == 0 || after.Own <= 0 {
		t.Fatalf("relevé du processus : %+v", after)
	}
}
