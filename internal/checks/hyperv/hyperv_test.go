package hyperv

import (
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func TestParse(t *testing.T) {
	out := `[{"Name":"SRV-AD","Id":"1","State":"Running","Status":"Operating normally","CPU":3,"Mem":4294967296,"MemDemand":2147483648,"MemStartup":4294967296,"Uptime":200000,"Heartbeat":"OkApplicationsHealthy","Macs":"00155D010203,00155D0102FF"},
{"Name":"srv-app","Id":"2","State":"Off","Status":"Operating normally","Macs":""},
{"Name":"SRV-SQL","Id":"3","State":"Running","Status":"Operating normally","CPU":50,"Mem":8589934592,"MemDemand":8500000000,"Uptime":600,"Heartbeat":"LostCommunication","Macs":"00-15-5D-01-02-04"}]`
	res, err := parse([]byte(out), time.Now())
	if err != nil || len(res) != 3 {
		t.Fatalf("%v %+v", err, res)
	}
	ad, app, sql := res[0], res[1], res[2]
	if ad.Target != "VM SRV-AD" || ad.Status != check.OK || ad.Labels["mac"] != "00:15:5d:01:02:03,00:15:5d:01:02:ff" ||
		!strings.Contains(ad.Message, "RAM 4,0 Go (50 % demandés) · depuis 2 j") || ad.Labels["kind"] != "vm" {
		t.Errorf("%+v", ad)
	}
	if app.Target != "VM srv-app" || app.Status != check.Warning || app.Message != "Arrêtée" {
		t.Errorf("%+v", app)
	}
	if sql.Status != check.Critical || !strings.HasPrefix(sql.Message, "En marche mais ne répond plus") || sql.Labels["mac"] != "00:15:5d:01:02:04" {
		t.Errorf("%+v", sql)
	}
	// Une seule VM : PowerShell renvoie un objet, pas une liste.
	one, err := parse([]byte(`{"Name":"seule","State":"Saved"}`), time.Now())
	if err != nil || len(one) != 1 || one[0].Status != check.Warning {
		t.Fatalf("%v %+v", err, one)
	}
	if r, _ := parse([]byte("  "), time.Now()); r != nil {
		t.Fatal("aucune VM")
	}
}
