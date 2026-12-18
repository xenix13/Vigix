// Package hyperv surveille les machines virtuelles Hyper-V d'un hôte Windows,
// comme le module Proxmox : état, CPU, mémoire, cartes réseau (pour relier la VM
// aux appareils du réseau et à un agent installé dedans).
package hyperv

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Liste des VM en JSON (PowerShell 5.1 : les énumérations sont converties en texte à la main).
const script = `$ErrorActionPreference='Stop'
@(Get-VM | ForEach-Object {
  [pscustomobject]@{
    Name=$_.Name; Id="$($_.Id)"; State=$_.State.ToString(); Status="$($_.Status)"
    CPU=$_.CPUUsage; Mem=$_.MemoryAssigned; MemDemand=$_.MemoryDemand; MemStartup=$_.MemoryStartup
    Uptime=[int64]$_.Uptime.TotalSeconds; Heartbeat="$($_.Heartbeat)"
    Macs=(@($_ | Get-VMNetworkAdapter | ForEach-Object { $_.MacAddress }) -join ',')
    Generation=$_.Generation
  }
}) | ConvertTo-Json -Compress -Depth 3`

type vm struct {
	Name       string `json:"Name"`
	ID         string `json:"Id"`
	State      string `json:"State"`  // Running, Off, Saved, Paused, Starting…
	Status     string `json:"Status"` // « Operating normally »… (texte localisé)
	CPU        float64
	Mem        float64
	MemDemand  float64
	MemStartup float64
	Uptime     int64
	Heartbeat  string // OkApplicationsHealthy, LostCommunication, NoContact…
	Macs       string
}

// parse lit la sortie du script (un objet seul ou une liste).
func parse(out []byte, now time.Time) ([]check.Result, error) {
	out = []byte(strings.TrimSpace(string(out)))
	if len(out) == 0 {
		return nil, nil
	}
	var vms []vm
	if out[0] == '{' {
		var one vm
		if err := json.Unmarshal(out, &one); err != nil {
			return nil, err
		}
		vms = []vm{one}
	} else if err := json.Unmarshal(out, &vms); err != nil {
		return nil, err
	}
	sort.Slice(vms, func(i, j int) bool { return strings.ToLower(vms[i].Name) < strings.ToLower(vms[j].Name) })
	res := make([]check.Result, 0, len(vms))
	for _, v := range vms {
		res = append(res, result(v, now))
	}
	return res, nil
}

func result(v vm, now time.Time) check.Result {
	r := check.Result{Check: "hyperv", Target: "VM " + v.Name, Time: now,
		Labels: map[string]string{"kind": "vm", "name": v.Name, "vmid": v.ID}}
	if macs := macList(v.Macs); macs != "" {
		r.Labels["mac"] = macs
	}
	switch v.State {
	case "Running":
		mem := v.Mem
		if mem <= 0 {
			mem = v.MemStartup
		}
		used := 0.0
		if mem > 0 && v.MemDemand > 0 {
			used = v.MemDemand / mem * 100
		}
		r.Status = check.OK
		if used > 0 {
			r.Status = check.Thresholds(used, 95, 99)
		}
		r.Value, r.Unit = v.CPU, "%"
		r.Message = fmt.Sprintf(i18n.T("En marche · CPU %.0f %% · RAM %s"), v.CPU, gib(mem))
		if used > 0 {
			r.Message += fmt.Sprintf(i18n.T(" (%.0f %% demandés)"), used)
		}
		if v.Uptime > 0 {
			r.Message += i18n.T(" · depuis ") + uptime(v.Uptime)
		}
		// Le système invité ne répond plus aux services d'intégration : VM figée.
		if v.Heartbeat == "LostCommunication" {
			r.Status, r.Message = check.Critical, i18n.T("En marche mais ne répond plus (services d'intégration) · ")+r.Message
		}
	case "Off":
		r.Status, r.Message = check.Warning, i18n.T("Arrêtée")
	case "Saved":
		r.Status, r.Message = check.Warning, i18n.T("Mise en veille (état enregistré)")
	case "Paused":
		r.Status, r.Message = check.Warning, i18n.T("En pause")
	case "Starting", "Stopping", "Saving", "Pausing", "Resuming", "Reset":
		r.Status, r.Message = check.OK, i18n.T("En transition : ")+v.State
	default:
		r.Status, r.Message = check.Unknown, v.State
	}
	if v.State == "Running" && v.Status != "" && !strings.Contains(strings.ToLower(v.Status), "normal") &&
		!strings.Contains(strings.ToLower(v.Status), "fonctionnement normal") && r.Status == check.OK {
		r.Status, r.Message = check.Warning, r.Message+" · "+v.Status
	}
	return r
}

// macList : « 00155D010203 » → « 00:15:5d:01:02:03 », séparées par des virgules.
func macList(s string) string {
	var out []string
	for _, m := range strings.Split(s, ",") {
		m = strings.ToLower(strings.TrimSpace(strings.NewReplacer(":", "", "-", "").Replace(m)))
		if len(m) != 12 || m == "000000000000" {
			continue
		}
		out = append(out, m[0:2]+":"+m[2:4]+":"+m[4:6]+":"+m[6:8]+":"+m[8:10]+":"+m[10:12])
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func gib(b float64) string {
	if b <= 0 {
		return "?"
	}
	if b < 1<<30 {
		return fmt.Sprintf("%.0f %s", b/(1<<20), i18n.Unit("Mo"))
	}
	return i18n.Decimal(fmt.Sprintf("%.1f", b/(1<<30))) + " " + i18n.Unit("Go")
}

func uptime(s int64) string {
	d := time.Duration(s) * time.Second
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()/24), i18n.Unit("j"))
	case d >= time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}
