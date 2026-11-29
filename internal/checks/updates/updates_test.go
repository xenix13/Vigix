package updates

import "testing"

func TestParseApt(t *testing.T) {
	out := []byte(`Reading package lists...
Inst libssl3 [3.0.11-1~deb12u1] (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])
Inst curl [7.88.1-10] (7.88.1-10+deb12u8 Debian:12.8/stable [amd64])
Inst pve-manager [8.2.4] (8.3.0 Proxmox:bookworm/pve-no-subscription [amd64])
Conf libssl3 (3.0.15-1~deb12u1 Debian-Security:12/stable-security [amd64])
`)
	total, sec := ParseApt(out)
	if total != 3 || sec != 1 {
		t.Fatalf("attendu 3 dont 1 sécurité, obtenu %d dont %d", total, sec)
	}
}

func TestParseDnf(t *testing.T) {
	out := []byte(`
kernel.x86_64          5.14.0-503.el9      baseos
openssl.x86_64         1:3.2.2-6.el9       baseos
Obsoleting Packages
`)
	if n := ParseDnf(out); n != 2 {
		t.Fatalf("attendu 2, obtenu %d", n)
	}
}
