//go:build linux

package flows

import (
	"strconv"

	"github.com/ti-mo/conntrack"
)

// netlinkConntrack lit la table de connexions par netlink, comme l'outil
// « conntrack -L ». Sert quand le noyau n'expose pas /proc/net/nf_conntrack
// (option NF_CONNTRACK_PROCFS absente, cas du noyau Proxmox).
func netlinkConntrack() (flows []ctFlow, hasBytes bool, err error) {
	c, err := conntrack.Dial(nil)
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	list, err := c.Dump(nil)
	if err != nil {
		return nil, false, err
	}
	for _, f := range list {
		t := f.TupleOrig
		if !t.IP.SourceAddress.IsValid() || !t.IP.DestinationAddress.IsValid() {
			continue
		}
		fl := ctFlow{
			src: t.IP.SourceAddress.Unmap(), dst: t.IP.DestinationAddress.Unmap(),
			sport: t.Proto.SourcePort, dport: t.Proto.DestinationPort, proto: t.Proto.Protocol,
			bytesFwd: f.CountersOrig.Bytes, bytesRev: f.CountersReply.Bytes,
		}
		if fl.bytesFwd > 0 || fl.bytesRev > 0 {
			hasBytes = true
		}
		fl.key = strconv.Itoa(int(fl.proto)) + " " + fl.src.String() + ":" + strconv.Itoa(int(fl.sport)) + ">" + fl.dst.String() + ":" + strconv.Itoa(int(fl.dport))
		flows = append(flows, fl)
	}
	return flows, hasBytes, nil
}
