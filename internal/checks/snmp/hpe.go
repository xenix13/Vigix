package snmp

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Contrôleurs RAID HPE Smart Array, lus via l'iLO (CPQIDA-MIB). Windows ne voit qu'un
// « HPE LOGICAL VOLUME » : les disques physiques ne sont visibles que par le contrôleur.
const (
	oidHPECntlrCond  = ".1.3.6.1.4.1.232.3.2.2.1.1.6"  // cpqDaCntlrCondition
	oidHPEAccelBatt  = ".1.3.6.1.4.1.232.3.2.2.2.1.6"  // cpqDaAccelBattery (cache du contrôleur)
	oidHPELogFault   = ".1.3.6.1.4.1.232.3.2.3.1.1.3"  // cpqDaLogDrvFaultTol (niveau RAID)
	oidHPELogStatus  = ".1.3.6.1.4.1.232.3.2.3.1.1.4"  // cpqDaLogDrvStatus
	oidHPELogSize    = ".1.3.6.1.4.1.232.3.2.3.1.1.9"  // Mo
	oidHPELogRebuild = ".1.3.6.1.4.1.232.3.2.3.1.1.12" // cpqDaLogDrvPercentRebuild
	oidHPEPhyModel   = ".1.3.6.1.4.1.232.3.2.5.1.1.3"
	oidHPEPhyStatus  = ".1.3.6.1.4.1.232.3.2.5.1.1.6"
	oidHPEPhySize    = ".1.3.6.1.4.1.232.3.2.5.1.1.9" // Mo
	oidHPEPhySerial  = ".1.3.6.1.4.1.232.3.2.5.1.1.51"
	oidHPEPhySmart   = ".1.3.6.1.4.1.232.3.2.5.1.1.57"
	oidHPEPhyLoc     = ".1.3.6.1.4.1.232.3.2.5.1.1.64"
	hpeRetry         = time.Hour // équipement sans contrôleur HPE : on ne redemande pas à chaque cycle
)

// readHPE lit les disques, volumes et contrôleurs HPE. ok=false : pas de contrôleur HPE.
func readHPE(c Client, target string, now time.Time) (res []check.Result, ok bool) {
	walk := func(oid string) map[string]gosnmp.SnmpPDU {
		pdus, _ := c.Walk(oid)
		return byKey(oid, pdus)
	}
	phyStatus := walk(oidHPEPhyStatus)
	if len(phyStatus) == 0 {
		return nil, false
	}
	model, size, serial, smart, loc := walk(oidHPEPhyModel), walk(oidHPEPhySize), walk(oidHPEPhySerial),
		walk(oidHPEPhySmart), walk(oidHPEPhyLoc)
	mk := func(name string, kind string) check.Result {
		return check.Result{Check: "smart", Target: target + " · " + name, Time: now, Status: check.OK,
			Labels: map[string]string{"kind": kind, "source": "snmp", "device": target}}
	}

	for _, k := range sortedKeys(phyStatus) {
		name := str(loc[k])
		if name == "" {
			name = "disque " + short(k, phyStatus)
		}
		r := mk(name, "disk")
		var parts []string
		if m := str(model[k]); m != "" {
			parts = append(parts, m)
		}
		if mb := num(size[k]); mb > 0 {
			parts = append(parts, sizeMB(mb))
		}
		if sn := str(serial[k]); sn != "" {
			r.Labels["serial"] = sn
		}
		st, msg := hpePhy(int(num(phyStatus[k])), int(num(smart[k])))
		r.Status, r.Message = st, strings.Join(append([]string{msg}, parts...), " · ")
		res = append(res, r)
	}

	logStatus, fault, lsize, rebuild := walk(oidHPELogStatus), walk(oidHPELogFault), walk(oidHPELogSize), walk(oidHPELogRebuild)
	for _, k := range sortedKeys(logStatus) {
		r := mk("volume RAID "+short(k, logStatus), "raid")
		parts := []string{}
		if lvl := hpeRAID(int(num(fault[k]))); lvl != "" {
			parts = append(parts, lvl)
		}
		if mb := num(lsize[k]); mb > 0 {
			parts = append(parts, sizeMB(mb))
		}
		st, msg := hpeLog(int(num(logStatus[k])), int(num(rebuild[k])))
		r.Status, r.Message = st, strings.Join(append([]string{msg}, parts...), " · ")
		res = append(res, r)
	}

	cond, batt := walk(oidHPECntlrCond), walk(oidHPEAccelBatt)
	for _, k := range sortedKeys(cond) {
		r := mk("contrôleur "+k, "controller")
		st, msg := hpeCond(int(num(cond[k])))
		parts := []string{msg}
		if b, ok := batt[k]; ok {
			bs, bm := hpeBattery(int(num(b)))
			if bm != "" {
				parts = append(parts, bm)
			}
			st = worst(st, bs)
		}
		r.Status, r.Message = st, strings.Join(parts, " · ")
		res = append(res, r)
	}
	return res, true
}

func hpePhy(status, smart int) (check.Status, string) {
	switch status {
	case 3:
		return check.Critical, i18n.T("disque en panne, à remplacer")
	case 4:
		return check.Warning, i18n.T("panne prévue : à remplacer bientôt")
	case 8:
		return check.Warning, i18n.T("SSD usé : à remplacer bientôt")
	case 5, 7:
		return check.OK, i18n.T("effacement en cours")
	}
	switch smart {
	case 3:
		return check.Warning, i18n.T("SMART : disque à remplacer")
	case 4:
		return check.Warning, i18n.T("SMART : SSD usé")
	}
	if status == 2 {
		return check.OK, i18n.T("disque en bonne santé")
	}
	return check.Unknown, i18n.T("état inconnu")
}

func hpeLog(status, rebuild int) (check.Status, string) {
	switch status {
	case 2:
		return check.OK, i18n.T("volume OK")
	case 3:
		return check.Critical, i18n.T("volume en panne")
	case 5:
		return check.Critical, i18n.T("volume dégradé : un disque manque, plus de tolérance de panne")
	case 6:
		return check.Critical, i18n.T("volume dégradé : prêt à reconstruire (disque à remplacer)")
	case 7:
		if rebuild > 0 && rebuild <= 100 {
			return check.Warning, fmt.Sprintf(i18n.T("reconstruction en cours (%d %%)"), rebuild)
		}
		return check.Warning, i18n.T("reconstruction en cours")
	case 8:
		return check.Critical, i18n.T("mauvais disque inséré")
	case 9:
		return check.Critical, i18n.T("câble ou fond de panier mal connecté")
	case 10:
		return check.Critical, "surchauffe"
	case 11:
		return check.Critical, i18n.T("volume arrêté (surchauffe)")
	case 12, 14:
		return check.OK, i18n.T("extension en cours")
	case 13:
		return check.Critical, i18n.T("volume indisponible")
	case 15:
		return check.Warning, i18n.T("accès multichemin dégradé")
	case 4:
		return check.Unknown, i18n.T("non configuré")
	case 16, 18, 19:
		return check.OK, i18n.T("initialisation en cours")
	}
	return check.Unknown, i18n.T("état inconnu")
}

func hpeCond(c int) (check.Status, string) {
	switch c {
	case 2:
		return check.OK, i18n.T("contrôleur OK")
	case 3:
		return check.Warning, i18n.T("contrôleur dégradé")
	case 4:
		return check.Critical, i18n.T("contrôleur en panne")
	}
	return check.Unknown, i18n.T("état du contrôleur inconnu")
}

func hpeBattery(b int) (check.Status, string) {
	switch b {
	case 2:
		return check.OK, i18n.T("batterie du cache OK")
	case 3:
		return check.OK, i18n.T("batterie du cache en charge")
	case 4, 7:
		return check.Warning, i18n.T("batterie du cache en panne (écritures plus lentes, cache désactivé)")
	case 5:
		return check.Warning, i18n.T("batterie du cache dégradée")
	}
	return check.OK, "" // absente ou inconnue : rien à signaler
}

func hpeRAID(f int) string {
	return map[int]string{2: "RAID 0", 3: "RAID 1/10", 4: "RAID 4", 5: "RAID 5", 7: "RAID 6",
		8: "RAID 50", 9: "RAID 60", 10: "RAID 1 ADM", 11: "RAID 10 ADM"}[f]
}

func worst(a, b check.Status) check.Status {
	rank := map[check.Status]int{check.OK: 0, check.Unknown: 1, check.Warning: 2, check.Critical: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func sizeMB(mb uint64) string {
	if mb >= 1_000_000 {
		return fmt.Sprintf("%.1f To", float64(mb)/1_000_000)
	}
	return fmt.Sprintf("%.0f Go", float64(mb)/1000)
}

// short : « 0.2 » → « 2 » quand tout est sur le même contrôleur (le cas courant).
func short(k string, all map[string]gosnmp.SnmpPDU) string {
	ctrl, rest, ok := strings.Cut(k, ".")
	if !ok {
		return k
	}
	for o := range all {
		if c, _, _ := strings.Cut(o, "."); c != ctrl {
			return k
		}
	}
	return rest
}

// byKey : index « contrôleur.disque » (plusieurs composantes) → valeur.
func byKey(prefix string, pdus []gosnmp.SnmpPDU) map[string]gosnmp.SnmpPDU {
	out := map[string]gosnmp.SnmpPDU{}
	for _, p := range pdus {
		if k := strings.TrimPrefix(strings.TrimPrefix(p.Name, prefix), "."); k != "" && k != p.Name {
			out[k] = p
		}
	}
	return out
}

func sortedKeys(m map[string]gosnmp.SnmpPDU) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	less := func(a, b string) bool {
		pa, pb := strings.Split(a, "."), strings.Split(b, ".")
		for i := 0; i < len(pa) && i < len(pb); i++ {
			x, _ := strconv.Atoi(pa[i])
			y, _ := strconv.Atoi(pb[i])
			if x != y {
				return x < y
			}
		}
		return len(pa) < len(pb)
	}
	sort.Slice(keys, func(i, j int) bool { return less(keys[i], keys[j]) })
	return keys
}
