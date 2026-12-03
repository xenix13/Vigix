package api

import (
	"net"
	"sort"
	"strings"
)

// virtual : interfaces internes (conteneurs, ponts de VM, tunnels) que l'appli ne peut pas joindre.
func virtual(name string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr", "lxc", "cni", "flannel", "vEthernet", "tailscale", "zt", "wg", "tun", "utun"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// LocalURLs : https://ip:port pour chaque adresse IPv4 locale utilisable de la machine.
func LocalURLs(listen string) []string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
		return []string{"https://" + net.JoinHostPort(host, port)} // écoute sur une seule adresse
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, in := range ifaces {
		if in.Flags&net.FlagUp == 0 || in.Flags&net.FlagLoopback != 0 || virtual(in.Name) {
			continue
		}
		addrs, _ := in.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := n.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, "https://"+net.JoinHostPort(ip.String(), port))
		}
	}
	sort.Strings(out)
	return out
}
