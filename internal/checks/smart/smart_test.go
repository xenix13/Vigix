package smart

import (
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name string
		json string
		want check.Status
		ok   bool
	}{
		{"sain", `{"model_name":"WDC WD40","smart_status":{"passed":true},"temperature":{"current":34},
			"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":0}}]}}`, check.OK, true},
		{"réalloués", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":12}}]}}`, check.Warning, true},
		{"illisibles", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":3}},{"id":198,"raw":{"value":8}}]}}`, check.Critical, true},
		{"échec", `{"smart_status":{"passed":false}}`, check.Critical, true},
		{"nvme usé", `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"percentage_used":93,"media_errors":0}}`, check.Warning, true},
		{"chaud", `{"smart_status":{"passed":true},"temperature":{"current":63}}`, check.Warning, true},
		{"disque virtuel", `{"model_name":"QEMU HARDDISK"}`, "", false},
		{"en veille", ``, "", false},
	}
	for _, c := range cases {
		r, ok := Evaluate("/dev/sda", []byte(c.json))
		if ok != c.ok || (ok && r.Status != c.want) {
			t.Errorf("%s : attendu (%s, %v), obtenu (%s, %v) %q", c.name, c.want, c.ok, r.Status, ok, r.Message)
		}
	}
}

func TestController(t *testing.T) {
	for raw, want := range map[string]string{
		`{"scsi_vendor":"HP","scsi_product":"LOGICAL VOLUME"}`:    "cciss",
		`{"scsi_vendor":"DELL","scsi_product":"PERC H730P Mini"}`: "megaraid",
		`{"scsi_vendor":"AVAGO","scsi_product":"MR9361-8i"}`:      "megaraid",
		`{"scsi_vendor":"QEMU","scsi_product":"QEMU HARDDISK"}`:   "",
		`{"model_name":"Samsung SSD 870 EVO 1TB"}`:                "",
	} {
		if _, got := Controller([]byte(raw)); got != want {
			t.Errorf("%s : %q, attendu %q", raw, got, want)
		}
	}
}

func TestParseWindows(t *testing.T) {
	out := `[{"Name":"Samsung SSD 870 EVO 1TB","Serial":"S6P","Id":"0","Media":"SSD","Bus":"SATA","Health":"Healthy","Op":"OK","Temp":34,"Wear":3,"Hours":12000,"ReadErr":0},
{"Name":"WDC WD40EFRX","Serial":"WD1","Id":"1","Media":"HDD","Bus":"SATA","Health":"Warning","Op":"Predictive Failure","Temp":41,"ReadErr":12},
{"Name":"Msft Virtual Disk","Serial":"","Id":"2","Bus":"File Backed Virtual","Health":"Healthy"},
{"Name":"DELL PERC H730","Serial":"R1","Id":"3","Bus":"RAID","Health":"Healthy"}]`
	res, err := ParseWindows([]byte(out), time.Now())
	if err != nil || len(res) != 3 {
		t.Fatalf("%v %+v", err, res)
	}
	if res[0].Status != check.OK || res[0].Message != "Disque en bonne santé · 34 °C · usure 3 % · 12000 h de fonctionnement" {
		t.Errorf("%+v", res[0])
	}
	if res[1].Status != check.Warning || !strings.Contains(res[1].Message, "Predictive Failure") ||
		!strings.Contains(res[1].Message, "12 erreur(s) de lecture") {
		t.Errorf("%+v", res[1])
	}
	if !strings.Contains(res[2].Message, "contrôleur RAID") {
		t.Errorf("%+v", res[2])
	}
}
