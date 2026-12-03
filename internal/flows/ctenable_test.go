package flows

import (
	"errors"
	"strings"
	"testing"
)

type fakeSys struct {
	files map[string]string
	ok    map[string]bool // commandes qui réussissent (nom)
	calls []string
}

func (f *fakeSys) sys() ctSys {
	return ctSys{
		run: func(name, stdin string, args ...string) error {
			f.calls = append(f.calls, name+" "+strings.Join(args, " "))
			if name == "modprobe" {
				f.files[ctPath] = ""
			}
			if f.ok[name] {
				return nil
			}
			return errors.New("absent")
		},
		read: func(p string) ([]byte, error) {
			if v, ok := f.files[p]; ok {
				return []byte(v), nil
			}
			return nil, errors.New("absent")
		},
		stat: func(p string) error {
			if _, ok := f.files[p]; ok {
				return nil
			}
			return errors.New("absent")
		},
	}
}

func TestEnableConntrack(t *testing.T) {
	// Proxmox sans pare-feu : module à charger, table vide, nftables présent.
	f := &fakeSys{files: map[string]string{"/proc/sys/net/netfilter/nf_conntrack_count": "0\n"}, ok: map[string]bool{"nft": true, "modprobe": true}}
	cleanup, how, err := enableConntrack(f.sys())
	if err != nil || how != "nftables" {
		t.Fatalf("%v %q", err, how)
	}
	if !strings.Contains(strings.Join(f.calls, "|"), "modprobe nf_conntrack") {
		t.Fatal("module non chargé")
	}
	n := len(f.calls)
	cleanup()
	if f.calls[n] != "nft delete table inet vigix_flows" {
		t.Fatalf("nettoyage : %v", f.calls[n:])
	}

	// Pare-feu déjà actif : rien n'est ajouté.
	f = &fakeSys{files: map[string]string{ctPath: "", "/proc/sys/net/netfilter/nf_conntrack_count": "42"}, ok: map[string]bool{"nft": true}}
	if _, how, _ := enableConntrack(f.sys()); how != "pare-feu existant" || len(f.calls) != 0 {
		t.Fatalf("%q %v", how, f.calls)
	}

	// Sans nftables : iptables.
	f = &fakeSys{files: map[string]string{ctPath: "", "/proc/sys/net/netfilter/nf_conntrack_count": "0"}, ok: map[string]bool{"iptables": true}}
	if _, how, err := enableConntrack(f.sys()); err != nil || how != "iptables" {
		t.Fatalf("%v %q", err, how)
	}

	// Module introuvable.
	f = &fakeSys{files: map[string]string{}, ok: map[string]bool{}}
	if _, _, err := enableConntrack(ctSys{run: func(string, string, ...string) error { return errors.New("non") }, read: f.sys().read, stat: f.sys().stat}); err == nil {
		t.Fatal("erreur attendue")
	}
}

func TestCtNearlyFull(t *testing.T) {
	f := &fakeSys{files: map[string]string{
		"/proc/sys/net/netfilter/nf_conntrack_count": "60000",
		"/proc/sys/net/netfilter/nf_conntrack_max":   "65536",
	}}
	if !ctNearlyFull(f.sys()) {
		t.Fatal("92 % : presque pleine")
	}
	f.files["/proc/sys/net/netfilter/nf_conntrack_count"] = "52000" // 79 %
	if ctNearlyFull(f.sys()) {
		t.Fatal("79 % : encore de la place")
	}
}
