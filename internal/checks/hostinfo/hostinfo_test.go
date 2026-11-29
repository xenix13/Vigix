package hostinfo

import "testing"

func TestClassify(t *testing.T) {
	for in, want := range map[string]string{
		"QEMU Standard PC (i440FX + PIIX, 1996)": "KVM",
		"Microsoft Corporation Virtual Machine":  "Hyper-V",
		"VMware, Inc. VMware7,1":                 "VMware",
		"HPE ProLiant DL360 Gen10":               "",
		"Dell Inc. OptiPlex 7070":                "",
	} {
		if got := classify(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}

func TestRun(t *testing.T) {
	r, err := New().Run(nil)
	if err != nil || len(r) != 1 || r[0].Check != Name || r[0].Labels["os"] == "" {
		t.Fatalf("%+v %v", r, err)
	}
}
