// Package discover trouve les appareils du réseau local sans privilèges
// particuliers : sondes TCP sur des ports courants, puis lecture de la
// table ARP du noyau pour récupérer les adresses MAC.
package discover

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Host est un appareil trouvé sur le réseau.
type Host struct {
	IP      string   `json:"ip"`
	MAC     string   `json:"mac,omitempty"`
	Name    string   `json:"name,omitempty"`
	Role    string   `json:"role,omitempty"`
	Vendor  string   `json:"vendor,omitempty"` // fabricant d'après la MAC
	Title   string   `json:"title,omitempty"`  // titre de la page web
	Hints   []string `json:"hints,omitempty"`  // indices ayant servi à deviner le rôle
	Ports   []int    `json:"ports,omitempty"`
	Gateway bool     `json:"gateway,omitempty"`
}

// CommonPorts sont les ports testés sur chaque adresse.
var CommonPorts = []int{22, 53, 80, 88, 135, 389, 443, 445, 631, 1883, 3000, 3389, 5000, 5001, 5985, 8006, 8080, 8096, 8123, 9000, 9443, 32400}

// Options règle le scan.
type Options struct {
	Subnets []*net.IPNet
	Timeout time.Duration     // délai par connexion TCP
	Workers int               // connexions simultanées
	OUI     map[string]string // base des fabricants (peut être nil)
}

// interfaces virtuelles ignorées (vmbr est gardé : c'est le pont Proxmox).
var skipIfaces = []string{"docker", "br-", "veth", "virbr", "tailscale", "wg", "cni", "flannel", "lxcbr", "tun", "tap"}

// LocalSubnets renvoie les réseaux IPv4 des cartes physiques de l'hôte.
// Un réseau plus grand qu'un /22 est ramené au /24 de l'hôte.
func LocalSubnets() ([]*net.IPNet, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []*net.IPNet
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || skipped(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			mask := ipn.Mask
			if ones, _ := mask.Size(); ones < 22 {
				mask = net.CIDRMask(24, 32)
			}
			out = append(out, &net.IPNet{IP: ipn.IP.Mask(mask), Mask: mask})
		}
	}
	return out, nil
}

func skipped(name string) bool {
	for _, p := range skipIfaces {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// hostsIn liste les adresses utilisables d'un réseau (sans réseau ni broadcast).
func hostsIn(n *net.IPNet) []string {
	ip4 := n.IP.To4()
	if ip4 == nil {
		return nil
	}
	ones, bits := n.Mask.Size()
	size := uint32(1) << uint(bits-ones)
	start := binary.BigEndian.Uint32(ip4)
	var out []string
	for i := uint32(1); i+1 < size; i++ {
		b := make(net.IP, 4)
		binary.BigEndian.PutUint32(b, start+i)
		out = append(out, b.String())
	}
	return out
}

// Scan parcourt les réseaux et renvoie les appareils trouvés, triés par IP.
func Scan(ctx context.Context, o Options) ([]Host, error) {
	if o.Timeout == 0 {
		o.Timeout = 500 * time.Millisecond
	}
	if o.Workers == 0 {
		o.Workers = 256
	}

	var mu sync.Mutex
	found := map[string]*Host{}
	mark := func(ip string, port int) {
		mu.Lock()
		defer mu.Unlock()
		h := found[ip]
		if h == nil {
			h = &Host{IP: ip}
			found[ip] = h
		}
		if port > 0 {
			h.Ports = append(h.Ports, port)
		}
	}

	type job struct {
		ip   string
		port int
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	for i := 0; i < o.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{Timeout: o.Timeout}
			for j := range jobs {
				conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(j.ip, strconv.Itoa(j.port)))
				switch {
				case err == nil:
					conn.Close()
					mark(j.ip, j.port) // port ouvert
				case errors.Is(err, syscall.ECONNREFUSED):
					mark(j.ip, 0) // port fermé, mais l'appareil a répondu
				}
			}
		}()
	}
feed:
	for _, n := range o.Subnets {
		for _, ip := range hostsIn(n) {
			for _, p := range CommonPorts {
				select {
				case <-ctx.Done():
					break feed
				case jobs <- job{ip, p}:
				}
			}
		}
	}
	close(jobs)
	wg.Wait()

	// Table ARP : ajoute les appareils muets en TCP et récupère les MAC.
	for ip, mac := range readARP() {
		if inSubnets(ip, o.Subnets) {
			mark(ip, 0)
			found[ip].MAC = mac
		}
	}

	gw := defaultGateway()
	hosts := make([]Host, 0, len(found))
	for _, h := range found {
		sort.Ints(h.Ports)
		h.Gateway = h.IP == gw
		hosts = append(hosts, *h)
	}
	resolveNames(ctx, hosts)
	web := fingerprintAll(ctx, hosts)
	for i := range hosts {
		h := &hosts[i]
		h.Vendor = LookupVendor(o.OUI, h.MAC)
		if w := web[h.IP]; w != nil {
			h.Title = w.Title
		}
		h.Role, h.Hints = GuessRole(*h, web[h.IP])
	}
	sort.Slice(hosts, func(i, j int) bool { return ipKey(hosts[i].IP) < ipKey(hosts[j].IP) })
	return hosts, ctx.Err()
}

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

func inSubnets(ip string, nets []*net.IPNet) bool {
	p := net.ParseIP(ip)
	for _, n := range nets {
		if n.Contains(p) {
			return true
		}
	}
	return false
}

// resolveNames cherche le nom DNS inverse de chaque appareil (1 s max chacun).
func resolveNames(ctx context.Context, hosts []Host) {
	var wg sync.WaitGroup
	for i := range hosts {
		wg.Add(1)
		go func(h *Host) {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			if names, err := net.DefaultResolver.LookupAddr(c, h.IP); err == nil && len(names) > 0 {
				h.Name = strings.TrimSuffix(names[0], ".")
			}
		}(&hosts[i])
	}
	wg.Wait()
}

func ipKey(ip string) uint32 {
	p := net.ParseIP(ip).To4()
	if p == nil {
		return 0
	}
	return binary.BigEndian.Uint32(p)
}

// Nomadic indique un appareil qui s'éteint ou quitte le réseau normalement
// (téléphone, tablette, poste de travail, appareil non identifié) : pas d'alerte par défaut.
func Nomadic(h Host) bool {
	switch h.Role {
	case "Téléphone / tablette", "Appareil", "Poste de travail":
		return true
	}
	return RandomMAC(h.MAC)
}

// GuessRole devine le type d'appareil en croisant passerelle, ports, page web,
// fabricant et MAC aléatoire. Il renvoie aussi les indices utilisés.
func GuessRole(h Host, w *webInfo) (string, []string) {
	has := map[int]bool{}
	for _, p := range h.Ports {
		has[p] = true
	}
	var hints []string
	if h.Vendor != "" {
		hints = append(hints, "fabricant "+h.Vendor)
	}
	if w != nil && w.Title != "" {
		hints = append(hints, "page web « "+w.Title+" »")
	}
	port := func(role string, p int) (string, []string) {
		return role, append(hints, "port "+strconv.Itoa(p))
	}

	switch {
	case h.Gateway:
		return "Passerelle / box", append(hints, "passerelle par défaut")
	case has[8006]:
		return port("Proxmox", 8006)
	case has[8123]:
		return port("Home Assistant", 8123)
	case has[32400]:
		return port("Plex", 32400)
	case has[8096]:
		return port("Jellyfin", 8096)
	case has[88] && has[389]:
		return "Contrôleur de domaine (AD)", append(hints, "Kerberos 88 + LDAP 389")
	}
	if r := roleFromWeb(w); r != "" {
		return r, hints
	}
	switch {
	case has[5000] || has[5001]:
		return port("NAS", 5000)
	case has[631]:
		return port("Imprimante", 631)
	case has[9000] || has[9443]:
		return port("Portainer", 9443)
	case has[1883]:
		return port("Broker MQTT", 1883)
	case has[53]:
		return port("Serveur DNS", 53)
	case has[135] && !has[5985]:
		// Windows sans WinRM (activé par défaut sur Windows Server) : un poste client.
		return "Poste de travail", append(hints, "Windows (RPC 135) sans WinRM")
	case has[3389]:
		return port("Windows (bureau à distance)", 3389)
	case has[5985]:
		return port("Windows (WinRM)", 5985)
	case has[445]:
		return port("Partage SMB", 445)
	case RandomMAC(h.MAC) && len(h.Ports) == 0:
		return "Téléphone / tablette", append(hints, "MAC aléatoire")
	case has[80] || has[443] || has[8080] || has[3000]:
		return "Interface web", hints
	case has[22]:
		return port("Serveur SSH", 22)
	default:
		return "Appareil", hints
	}
}
