package flows

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

// Depuis Linux 4.x, la table de connexions reste vide tant qu'aucune règle de
// pare-feu ne s'en sert (machine sans pare-feu actif, Proxmox par exemple).
// L'agent ajoute alors une table nftables à lui, qui ne fait que compter les
// nouvelles connexions : elle ne bloque rien et disparaît à l'arrêt.
const (
	ctTable  = "vigix_flows"
	ctRuleNF = `table inet vigix_flows {
	chain pre { type filter hook prerouting priority -150; policy accept; ct state new counter; }
	chain out { type filter hook output priority -150; policy accept; ct state new counter; }
}
`
	ctIptComment = "vigix-flows"
	// ctCount existe dès que le module est chargé, même sans /proc/net/nf_conntrack.
	ctCount = "/proc/sys/net/netfilter/nf_conntrack_count"
)

// ctSys : accès au système, remplaçable dans les tests.
type ctSys struct {
	run  func(name string, stdin string, args ...string) error
	read func(path string) ([]byte, error)
	stat func(path string) error
}

var realSys = ctSys{
	run: func(name, stdin string, args ...string) error {
		cmd := exec.Command(name, args...)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := selfstat.Run(cmd); err != nil {
			return fmt.Errorf("%s : %v %s", name, err, strings.TrimSpace(out.String()))
		}
		return nil
	},
	read: os.ReadFile,
	stat: func(p string) error { _, err := os.Stat(p); return err },
}

func readInt(sys ctSys, path string) int {
	b, err := sys.read(path)
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return -1
	}
	return n
}

// enableConntrack charge le module et, si personne ne s'en sert encore, ajoute la
// règle qui active le suivi. cleanup retire ce que l'agent a ajouté (rien sinon).
func enableConntrack(sys ctSys) (cleanup func(), how string, err error) {
	noop := func() {}
	if sys.stat(ctCount) != nil {
		var why string
		if err := sys.run("modprobe", "", "nf_conntrack"); err != nil {
			why = " (" + err.Error() + ")"
		}
		if sys.stat(ctCount) != nil {
			return noop, "", fmt.Errorf(i18n.T("module nf_conntrack impossible à charger%s : conteneur LXC ou noyau sans suivi des connexions ?"), why)
		}
	}
	if readInt(sys, ctCount) > 0 {
		return noop, i18n.T("pare-feu existant"), nil // déjà utilisé : rien à ajouter
	}
	// nftables d'abord (Debian 11+, Proxmox 7+), sinon iptables.
	_ = sys.run("nft", "", "delete", "table", "inet", ctTable) // reste d'un arrêt brutal
	if err := sys.run("nft", ctRuleNF, "-f", "-"); err == nil {
		return func() { _ = sys.run("nft", "", "delete", "table", "inet", ctTable) }, "nftables", nil
	}
	rule := []string{"-t", "mangle", "PREROUTING", "-m", "conntrack", "--ctstate", "NEW", "-m", "comment", "--comment", ctIptComment}
	for _, ipt := range []string{"iptables", "iptables-legacy"} {
		for i := 0; i < 5 && sys.run(ipt, "", append([]string{"-D"}, rule...)...) == nil; i++ { // anciens restes
		}
		if err := sys.run(ipt, "", append([]string{"-A"}, rule...)...); err == nil {
			return func() { _ = sys.run(ipt, "", append([]string{"-D"}, rule...)...) }, ipt, nil
		}
	}
	return noop, "", errors.New(i18n.T("ni nftables ni iptables utilisables pour activer le suivi des connexions"))
}

// ctNearlyFull : table de connexions remplie à plus de 80 % (au-delà, le noyau
// jetterait des paquets : l'agent retire sa règle plutôt que de gêner la machine).
func ctNearlyFull(sys ctSys) bool {
	n, max := readInt(sys, ctCount), readInt(sys, "/proc/sys/net/netfilter/nf_conntrack_max")
	return n > 0 && max > 0 && n*5 > max*4
}
