package flows

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"sync"

	"github.com/xenix13/vigix/internal/i18n"
)

// Décodeur NetFlow v5, v9 et IPFIX (v10). Les v9 et IPFIX décrivent leurs
// enregistrements par des modèles (templates) envoyés de temps en temps :
// tant qu'un modèle n'est pas arrivé, ses données sont ignorées.
type NetFlow struct {
	mu        sync.Mutex
	templates map[tplKey][]field
}

type tplKey struct {
	exporter string
	domain   uint32
	id       uint16
}

type field struct {
	id     uint16
	length uint16
}

func NewNetFlow() *NetFlow { return &NetFlow{templates: map[tplKey][]field{}} }

var errShort error = i18n.Err("paquet NetFlow tronqué")

// Decode lit un paquet ; exporter identifie l'expéditeur (modèles séparés par équipement).
func (n *NetFlow) Decode(pkt []byte, exporter string) ([]Record, error) {
	if len(pkt) < 4 {
		return nil, errShort
	}
	switch binary.BigEndian.Uint16(pkt) {
	case 5:
		return decodeV5(pkt)
	case 9:
		return n.decodeV9(pkt, exporter)
	case 10:
		return n.decodeIPFIX(pkt, exporter)
	}
	return nil, errors.New(i18n.T("version NetFlow inconnue"))
}

func decodeV5(p []byte) ([]Record, error) {
	if len(p) < 24 {
		return nil, errShort
	}
	count := int(binary.BigEndian.Uint16(p[2:]))
	sampling := uint64(binary.BigEndian.Uint16(p[22:]) & 0x3fff)
	if sampling == 0 {
		sampling = 1
	}
	if len(p) < 24+count*48 {
		return nil, errShort
	}
	out := make([]Record, 0, count)
	for i := 0; i < count; i++ {
		r := p[24+i*48:]
		out = append(out, Record{
			Src:     netip.AddrFrom4([4]byte(r[0:4])),
			Dst:     netip.AddrFrom4([4]byte(r[4:8])),
			Packets: uint64(binary.BigEndian.Uint32(r[16:])) * sampling,
			Bytes:   uint64(binary.BigEndian.Uint32(r[20:])) * sampling,
			SrcPort: binary.BigEndian.Uint16(r[32:]),
			DstPort: binary.BigEndian.Uint16(r[34:]),
			Proto:   r[38],
		})
	}
	return out, nil
}

func (n *NetFlow) decodeV9(p []byte, exp string) ([]Record, error) {
	if len(p) < 20 {
		return nil, errShort
	}
	domain := binary.BigEndian.Uint32(p[16:])
	return n.sets(p[20:], exp, domain, 0, 1)
}

func (n *NetFlow) decodeIPFIX(p []byte, exp string) ([]Record, error) {
	if len(p) < 16 {
		return nil, errShort
	}
	total := int(binary.BigEndian.Uint16(p[2:]))
	if total > len(p) || total < 16 {
		return nil, errShort
	}
	domain := binary.BigEndian.Uint32(p[12:])
	return n.sets(p[16:total], exp, domain, 2, 3)
}

// sets parcourt les ensembles : tplID (0 en v9, 2 en IPFIX) = modèles,
// optID = modèles d'options (ignorés), à partir de 256 = données.
func (n *NetFlow) sets(b []byte, exp string, domain uint32, tplID, optID uint16) ([]Record, error) {
	var out []Record
	for len(b) >= 4 {
		id := binary.BigEndian.Uint16(b)
		l := int(binary.BigEndian.Uint16(b[2:]))
		if l < 4 || l > len(b) {
			return out, errShort
		}
		body := b[4:l]
		b = b[l:]
		switch {
		case id == tplID:
			n.templatesFrom(body, exp, domain, tplID == 2)
		case id == optID:
		case id >= 256:
			n.mu.Lock()
			tpl := n.templates[tplKey{exp, domain, id}]
			n.mu.Unlock()
			if tpl != nil {
				out = append(out, records(body, tpl)...)
			}
		}
	}
	return out, nil
}

func (n *NetFlow) templatesFrom(b []byte, exp string, domain uint32, ipfix bool) {
	for len(b) >= 4 {
		id := binary.BigEndian.Uint16(b)
		count := int(binary.BigEndian.Uint16(b[2:]))
		b = b[4:]
		var fs []field
		for i := 0; i < count; i++ {
			if len(b) < 4 {
				return
			}
			f := field{binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:])}
			b = b[4:]
			if ipfix && f.id&0x8000 != 0 { // champ propre à un fabricant : numéro d'entreprise
				if len(b) < 4 {
					return
				}
				f.id = 0xffff // ignoré
				b = b[4:]
			}
			fs = append(fs, f)
		}
		if id >= 256 {
			n.mu.Lock()
			n.templates[tplKey{exp, domain, id}] = fs
			n.mu.Unlock()
		}
	}
}

// Champs utiles (numéros communs à NetFlow v9 et IPFIX).
const (
	fBytes   = 1
	fPackets = 2
	fProto   = 4
	fSrcPort = 7
	fSrc4    = 8
	fDstPort = 11
	fDst4    = 12
	fSrc6    = 27
	fDst6    = 28
	fBytes64 = 85 // octetTotalCount
	fPkts64  = 86
)

func records(b []byte, tpl []field) []Record {
	size := 0
	for _, f := range tpl {
		if f.length == 0xffff { // longueur variable : non géré, on abandonne cet ensemble
			return nil
		}
		size += int(f.length)
	}
	if size == 0 {
		return nil
	}
	var out []Record
	for len(b) >= size {
		var r Record
		off := 0
		for _, f := range tpl {
			v := b[off : off+int(f.length)]
			off += int(f.length)
			switch f.id {
			case fBytes, fBytes64:
				if r.Bytes == 0 {
					r.Bytes = be(v)
				}
			case fPackets, fPkts64:
				if r.Packets == 0 {
					r.Packets = be(v)
				}
			case fProto:
				r.Proto = uint8(be(v))
			case fSrcPort:
				r.SrcPort = uint16(be(v))
			case fDstPort:
				r.DstPort = uint16(be(v))
			case fSrc4, fSrc6:
				r.Src, _ = netip.AddrFromSlice(v)
			case fDst4, fDst6:
				r.Dst, _ = netip.AddrFromSlice(v)
			}
		}
		b = b[size:]
		out = append(out, r)
	}
	return out
}

func be(v []byte) uint64 {
	var x uint64
	for _, c := range v {
		x = x<<8 | uint64(c)
	}
	return x
}
