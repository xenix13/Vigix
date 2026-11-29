package discover

import (
	"bufio"
	"encoding/hex"
	"net"
	"os"
	"strings"
)

// readARP lit /proc/net/arp et renvoie les entrées complètes IP → MAC.
func readARP() map[string]string {
	out := map[string]string{}
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // en-tête
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		// IP, type, flags, MAC, masque, interface ; flags 0x2 = entrée complète
		if len(fl) >= 4 && fl[2] == "0x2" && fl[3] != "00:00:00:00:00:00" {
			out[fl[0]] = fl[3]
		}
	}
	return out
}

// defaultGateway lit la passerelle par défaut dans /proc/net/route.
func defaultGateway() string {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) >= 3 && fl[1] == "00000000" {
			b, err := hex.DecodeString(fl[2])
			if err != nil || len(b) != 4 {
				continue
			}
			return net.IPv4(b[3], b[2], b[1], b[0]).String() // stocké en little-endian
		}
	}
	return ""
}
