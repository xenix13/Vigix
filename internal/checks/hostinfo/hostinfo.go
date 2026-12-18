// Package hostinfo publie l'identité réseau de la machine (adresses IP et MAC,
// physique ou virtuelle) : l'appli s'en sert pour dessiner la carte du réseau,
// par exemple pour placer un agent installé dans une VM sous son hôte Proxmox.
package hostinfo

import (
	"context"
	"net"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/discover"
	"github.com/xenix13/vigix/internal/i18n"
)

// Name du module ; l'appli ne l'affiche pas comme une mesure.
const Name = "host"

type HostInfo struct{}

func New() *HostInfo { return &HostInfo{} }

func (*HostInfo) Name() string { return Name }
func (*HostInfo) Detect() bool { return true }

func (*HostInfo) Run(context.Context) ([]check.Result, error) {
	ips, macs := addresses()
	virt := virtualization()
	labels := map[string]string{"ips": strings.Join(ips, ","), "macs": strings.Join(macs, ","), "os": runtime.GOOS}
	if virt != "" {
		labels["virtual"] = virt
	}
	msg := i18n.T("Machine physique")
	if virt != "" {
		msg = i18n.T("Machine virtuelle (") + virt + ")"
	}
	return []check.Result{{Check: Name, Target: "machine", Status: check.OK, Message: msg, Labels: labels, Time: time.Now()}}, nil
}

// addresses : IPv4 et MAC des cartes réseau réelles (ponts Proxmox compris).
func addresses() (ips, macs []string) {
	ifaces, _ := net.Interfaces()
	seen := map[string]bool{}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || discover.VirtualIface(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		has := false
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() {
				ips = append(ips, ipn.IP.String())
				has = true
			}
		}
		if mac := strings.ToLower(ifc.HardwareAddr.String()); has && mac != "" && !seen[mac] {
			seen[mac] = true
			macs = append(macs, mac)
		}
	}
	sort.Strings(ips)
	return ips, macs
}

// classify reconnaît un hyperviseur dans le fabricant / modèle annoncé par le BIOS.
func classify(s string) string {
	s = strings.ToLower(s)
	for _, k := range []struct{ sub, name string }{
		{"qemu", "KVM"}, {"kvm", "KVM"}, {"proxmox", "KVM"}, {"vmware", "VMware"},
		{"virtualbox", "VirtualBox"}, {"innotek", "VirtualBox"}, {"virtual machine", "Hyper-V"},
		{"hyper-v", "Hyper-V"}, {"xen", "Xen"}, {"bochs", "KVM"}, {"parallels", "Parallels"},
	} {
		if strings.Contains(s, k.sub) {
			return k.name
		}
	}
	return ""
}
