package hostinfo

import (
	"os"
	"strings"
)

func virtualization() string {
	// Conteneur LXC / Docker (l'agent tourne dans un conteneur).
	if b, err := os.ReadFile("/run/systemd/container"); err == nil {
		if c := strings.TrimSpace(string(b)); c != "" {
			return strings.ToUpper(c[:1]) + c[1:]
		}
	}
	if b, err := os.ReadFile("/proc/1/environ"); err == nil && strings.Contains(string(b), "container=lxc") {
		return "LXC"
	}
	var dmi []string
	for _, f := range []string{"sys_vendor", "product_name", "board_vendor"} {
		if b, err := os.ReadFile("/sys/class/dmi/id/" + f); err == nil {
			dmi = append(dmi, string(b))
		}
	}
	return classify(strings.Join(dmi, " "))
}
