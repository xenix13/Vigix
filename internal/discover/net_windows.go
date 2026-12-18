package discover

import (
	"os/exec"
	"regexp"
	"strings"

	"github.com/xenix13/vigix/internal/selfstat"
)

var (
	arpLine   = regexp.MustCompile(`^\s*(\d+\.\d+\.\d+\.\d+)\s+([0-9a-fA-F]{2}(?:-[0-9a-fA-F]{2}){5})\s+\w+`)
	routeLine = regexp.MustCompile(`^\s*0\.0\.0\.0\s+0\.0\.0\.0\s+(\d+\.\d+\.\d+\.\d+)\s`)
)

// readARP lit la table ARP avec « arp -a » (adresses MAC au format aa-bb-cc-...).
func readARP() map[string]string {
	out := map[string]string{}
	b, err := selfstat.Output(exec.Command("arp", "-a"))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		if m := arpLine.FindStringSubmatch(line); m != nil {
			mac := strings.ToLower(strings.ReplaceAll(m[2], "-", ":"))
			if mac != "ff:ff:ff:ff:ff:ff" && !strings.HasPrefix(mac, "01:00:5e") {
				out[m[1]] = mac
			}
		}
	}
	return out
}

// defaultGateway lit la route par défaut avec « route print ».
func defaultGateway() string {
	b, err := selfstat.Output(exec.Command("route", "print", "-4", "0.0.0.0"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if m := routeLine.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}
