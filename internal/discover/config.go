package discover

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// WriteConfig écrit une config vigix.yaml listant les appareils trouvés.
// Chaque cible est surveillée par ping et, si des ports sont ouverts, par TCP.
func WriteConfig(w io.Writer, hosts []Host) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Généré par « vigix discover » le %s\n", time.Now().Format("02/01/2006 15:04"))
	b.WriteString("# Supprime les cibles à ne pas surveiller et renomme-les à ta convenance.\n")
	b.WriteString("# Chaque cible est vérifiée sur ses ports TCP (ou par ping si aucun port),\n")
	b.WriteString("# et tu peux ajouter des pages à tester : urls: [\"https://192.168.1.10:8006\"]\n\n")
	b.WriteString("# Alertes sur téléphone : installe l'appli ntfy, abonne-toi au sujet ci-dessous\n")
	b.WriteString("# (choisis un nom long et difficile à deviner), puis décommente :\n")
	b.WriteString("# ntfy:\n#   url: https://ntfy.sh/vigix-change-moi-par-un-nom-secret\n")
	b.WriteString("# alert_after: 3   # échecs consécutifs avant d'alerter\n\n")
	b.WriteString("targets:\n")
	for _, h := range hosts {
		name := h.Name
		if name == "" {
			name = h.Role + " " + h.IP
		}
		fmt.Fprintf(&b, "  - name: %s\n", strconv.Quote(name))
		fmt.Fprintf(&b, "    address: %s\n", h.IP)
		if h.MAC != "" {
			fmt.Fprintf(&b, "    mac: %s\n", strconv.Quote(h.MAC))
		}
		fmt.Fprintf(&b, "    role: %s\n", strconv.Quote(h.Role))
		if h.Vendor != "" {
			fmt.Fprintf(&b, "    vendor: %s\n", strconv.Quote(h.Vendor))
		}
		if len(h.Hints) > 0 {
			fmt.Fprintf(&b, "    # indices : %s\n", strings.Join(h.Hints, " · "))
		}
		if len(h.Ports) > 0 {
			ps := make([]string, len(h.Ports))
			for i, p := range h.Ports {
				ps[i] = strconv.Itoa(p)
			}
			fmt.Fprintf(&b, "    ports: [%s]\n", strings.Join(ps, ", "))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
