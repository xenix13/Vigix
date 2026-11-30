package smart

import (
	"testing"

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
