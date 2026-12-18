package smart

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// nativeScript liste les disques physiques et leurs compteurs de fiabilité.
const nativeScript = `$ErrorActionPreference='Stop'
@(Get-PhysicalDisk | ForEach-Object {
  $c = $_ | Get-StorageReliabilityCounter -ErrorAction SilentlyContinue
  [pscustomobject]@{
    Name=$_.FriendlyName; Serial="$($_.SerialNumber)".Trim(); Id="$($_.DeviceId)"
    Media="$($_.MediaType)"; Bus="$($_.BusType)"; Health="$($_.HealthStatus)"
    Op=(@($_.OperationalStatus) -join ','); Size=$_.Size
    Temp=$c.Temperature; Wear=$c.Wear; Hours=$c.PowerOnHours
    ReadErr=$c.ReadErrorsUncorrected; WriteErr=$c.WriteErrorsUncorrected
  }
}) | ConvertTo-Json -Compress`

type winDisk struct {
	Name, Serial, ID string
	Media, Bus       string
	Health, Op       string
	Size             float64
	Temp             *int
	Wear             *int
	Hours            *int64
	ReadErr          *int64
	WriteErr         *int64
}

// ParseWindows transforme la sortie du script en résultats « smart ».
func ParseWindows(out []byte, now time.Time) ([]check.Result, error) {
	out = []byte(strings.TrimSpace(string(out)))
	if len(out) == 0 {
		return nil, nil
	}
	var disks []winDisk
	if out[0] == '{' {
		var one winDisk
		if err := json.Unmarshal(out, &one); err != nil {
			return nil, err
		}
		disks = []winDisk{one}
	} else if err := json.Unmarshal(out, &disks); err != nil {
		return nil, err
	}
	var res []check.Result
	seen := map[string]bool{}
	for _, d := range disks {
		bus := strings.ToLower(d.Bus)
		model := strings.ToLower(d.Name)
		// Disques virtuels (VM Hyper-V, VHD montés) et clés USB : rien à surveiller.
		if strings.Contains(bus, "virtual") || strings.Contains(bus, "file backed") || bus == "usb" ||
			strings.Contains(model, "virtual disk") {
			continue
		}
		if d.Serial != "" {
			if seen[d.Serial] {
				continue
			}
			seen[d.Serial] = true
		}
		res = append(res, winResult(d, now))
	}
	return res, nil
}

func winResult(d winDisk, now time.Time) check.Result {
	r := check.Result{Check: "smart", Target: fmt.Sprintf("%s (disque %s)", strings.TrimSpace(d.Name), d.ID), Time: now,
		Status: check.OK, Labels: map[string]string{"device": "disque " + d.ID, "serial": d.Serial, "source": "windows"}}
	var problems []string
	bad := func(s check.Status, msg string) {
		if s == check.Critical || r.Status == check.OK {
			r.Status = s
		}
		problems = append(problems, msg)
	}
	switch strings.ToLower(d.Health) {
	case "healthy", "":
	case "warning":
		bad(check.Warning, i18n.T("Windows signale un disque en mauvais état (")+d.Op+")")
	case "unhealthy":
		bad(check.Critical, i18n.T("Windows signale un disque défaillant (")+d.Op+i18n.T(") : remplacer le disque"))
	}
	if d.ReadErr != nil && *d.ReadErr > 0 {
		bad(check.Warning, fmt.Sprintf(i18n.T("%d erreur(s) de lecture non corrigée(s)"), *d.ReadErr))
	}
	if d.WriteErr != nil && *d.WriteErr > 0 {
		bad(check.Warning, fmt.Sprintf(i18n.T("%d erreur(s) d'écriture non corrigée(s)"), *d.WriteErr))
	}
	if d.Wear != nil && *d.Wear >= 90 {
		bad(check.Warning, fmt.Sprintf(i18n.T("usure %d %%"), *d.Wear))
	}
	if d.Temp != nil && *d.Temp >= 70 {
		bad(check.Critical, fmt.Sprintf(i18n.T("température critique : %d °C"), *d.Temp))
	} else if d.Temp != nil && *d.Temp >= 60 {
		bad(check.Warning, fmt.Sprintf(i18n.T("température élevée : %d °C"), *d.Temp))
	}
	if len(problems) > 0 {
		r.Message = strings.Join(problems, " · ")
		return r
	}
	r.Message = i18n.T("Disque en bonne santé")
	if strings.EqualFold(d.Bus, "RAID") {
		r.Message += i18n.T(" (vu à travers le contrôleur RAID)")
	}
	if d.Temp != nil && *d.Temp > 0 {
		r.Message += fmt.Sprintf(" · %d °C", *d.Temp)
		r.Value, r.Unit = float64(*d.Temp), "°C"
	}
	if d.Wear != nil && *d.Wear > 0 {
		r.Message += fmt.Sprintf(i18n.T(" · usure %d %%"), *d.Wear)
	}
	if d.Hours != nil && *d.Hours > 0 {
		r.Message += fmt.Sprintf(i18n.T(" · %d h de fonctionnement"), *d.Hours)
	}
	return r
}
