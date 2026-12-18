// Package smart surveille la santé des disques avec smartctl (smartmontools).
// Les disques en veille ne sont pas réveillés, et la lecture n'a lieu
// que toutes les 30 minutes : SMART évolue lentement.
package smart

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

// Every est l'intervalle entre deux lectures SMART.
var Every = 30 * time.Minute

type Smart struct {
	mu    sync.Mutex
	last  time.Time
	cache []check.Result
}

func New() *Smart { return &Smart{} }

func (s *Smart) Name() string { return "smart" }

// smartctl : chemin de l'outil (PATH, ou dossier d'installation sous Windows).
var smartctl = "smartctl"

func findSmartctl() string {
	if p, err := exec.LookPath("smartctl"); err == nil {
		return p
	}
	for _, p := range smartctlPaths {
		if _, err := exec.LookPath(p); err == nil {
			return p
		}
	}
	return ""
}

// Detect : smartctl présent, ou lecture native possible (Windows), ou machine
// physique sans smartctl (on l'indique au lieu de se taire).
func (s *Smart) Detect() bool {
	if p := findSmartctl(); p != "" {
		smartctl = p
		return true
	}
	return nativeAvailable()
}

func (s *Smart) Run(ctx context.Context) ([]check.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache != nil && time.Since(s.last) < Every {
		return s.cache, nil
	}

	if findSmartctl() == "" {
		res, err := native(ctx)
		if err == nil {
			s.cache, s.last = res, time.Now()
		}
		return res, err
	}
	out, err := selfstat.Output(exec.CommandContext(ctx, smartctl, "--scan-open", "-j"))
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf(i18n.T("smartctl --scan-open : %w (droits root nécessaires)"), err)
	}
	var scan struct {
		Devices []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &scan); err != nil {
		return nil, err
	}

	var res []check.Result
	seen := map[string]bool{} // numéros de série : un disque vu deux fois n'est compté qu'une fois
	add := func(r check.Result) {
		if sn := r.Labels["serial"]; sn != "" {
			if seen[sn] {
				return
			}
			seen[sn] = true
		}
		res = append(res, r)
	}
	for _, d := range scan.Devices {
		raw := read(ctx, d.Name, d.Type)
		if r, ok := Evaluate(d.Name, raw); ok {
			add(r)
			continue
		}
		// Pas de SMART : souvent un volume logique présenté par un contrôleur RAID
		// matériel. On interroge alors les disques physiques derrière lui.
		ctrl, kind := Controller(raw)
		if kind == "" {
			continue // disque virtuel (VM), clé USB… : rien à surveiller
		}
		found := 0
		misses := 0
		for n := 0; n < 32 && misses < 4; n++ {
			dt := fmt.Sprintf("%s,%d", kind, n)
			if r, ok := Evaluate(fmt.Sprintf("%s [%s]", d.Name, dt), read(ctx, d.Name, dt)); ok {
				r.Labels["controller"] = ctrl
				add(r)
				found++
				misses = 0
			} else {
				misses++
			}
		}
		if found == 0 {
			res = append(res, check.Result{Check: "smart", Target: ctrl + " (" + d.Name + ")", Time: time.Now(),
				Status: check.Unknown, Labels: map[string]string{"device": d.Name, "controller": ctrl},
				Message: i18n.T("Disques cachés derrière le contrôleur RAID ") + ctrl + i18n.T(" : SMART illisible. ") +
					i18n.T("Passe le contrôleur en mode HBA, ou surveille les disques depuis son interface (iLO, iDRAC).")})
		}
	}
	s.cache, s.last = res, time.Now()
	return res, nil
}

// read lance smartctl sur un disque ; -n standby : ne pas réveiller un disque
// en veille (code de sortie 2 dans ce cas).
func read(ctx context.Context, dev, typ string) []byte {
	raw, _ := selfstat.Output(exec.CommandContext(ctx, smartctl, "-a", "-j", "-n", "standby", "-d", typ, dev))
	return raw
}

// Controller reconnaît un volume logique de contrôleur RAID matériel dans la
// réponse de smartctl et renvoie son nom et le type smartctl pour joindre les
// disques physiques (cciss : HPE Smart Array ; megaraid : Dell PERC, LSI, Broadcom).
func Controller(raw []byte) (name, kind string) {
	var r struct {
		ModelName string `json:"model_name"`
		Vendor    string `json:"scsi_vendor"`
		Product   string `json:"scsi_product"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return "", ""
	}
	v, p := strings.ToUpper(r.Vendor), strings.ToUpper(r.Product+" "+r.ModelName)
	switch {
	case (v == "HP" || v == "HPE" || v == "COMPAQ") && strings.Contains(p, "LOGICAL VOLUME"):
		return "HPE Smart Array", "cciss"
	case strings.Contains(p, "PERC") || v == "DELL" && strings.Contains(p, "VIRTUAL"):
		return "Dell PERC", "megaraid"
	case v == "LSI" || v == "AVAGO" || v == "BROADCOM" || strings.Contains(p, "MR9") || strings.Contains(p, "MEGARAID"):
		return "LSI / Broadcom MegaRAID", "megaraid"
	case strings.Contains(p, "LOGICAL VOLUME") || strings.Contains(p, "VIRTUAL DISK") && v != "QEMU" && v != "VMWARE":
		return strings.TrimSpace(r.Vendor + " " + r.Product), "megaraid"
	}
	return "", ""
}

// report est la partie utile de « smartctl -a -j ».
type report struct {
	ModelName    string `json:"model_name"`
	SerialNumber string `json:"serial_number"`
	PowerMode    string `json:"power_mode"`
	SmartStatus  *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current int `json:"current"`
	} `json:"temperature"`
	ATA struct {
		Table []struct {
			ID  int `json:"id"`
			Raw struct {
				Value int64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		CriticalWarning int   `json:"critical_warning"`
		PercentageUsed  int   `json:"percentage_used"`
		MediaErrors     int64 `json:"media_errors"`
	} `json:"nvme_smart_health_information_log"`
}

// Evaluate transforme le JSON de smartctl en résultat ; ok=false si le disque
// ne fournit pas de données SMART (disque virtuel, en veille...).
func Evaluate(dev string, raw []byte) (check.Result, bool) {
	var r report
	if json.Unmarshal(raw, &r) != nil || r.SmartStatus == nil {
		return check.Result{}, false
	}
	name := dev
	if r.ModelName != "" {
		name = r.ModelName + " (" + dev + ")"
	}
	res := check.Result{Check: "smart", Target: name, Time: time.Now(), Status: check.OK,
		Labels: map[string]string{"device": dev, "serial": r.SerialNumber}}

	var problems []string
	bad := func(s check.Status, msg string) {
		if s == check.Critical || res.Status == check.OK {
			res.Status = s
		}
		problems = append(problems, msg)
	}

	if !r.SmartStatus.Passed {
		bad(check.Critical, i18n.T("test de santé SMART ÉCHOUÉ : remplacer le disque"))
	}
	for _, a := range r.ATA.Table {
		switch {
		case a.ID == 5 && a.Raw.Value > 0:
			bad(check.Warning, fmt.Sprintf(i18n.T("%d secteur(s) réalloué(s)"), a.Raw.Value))
		case a.ID == 197 && a.Raw.Value > 0:
			bad(check.Warning, fmt.Sprintf(i18n.T("%d secteur(s) instable(s)"), a.Raw.Value))
		case a.ID == 198 && a.Raw.Value > 0:
			bad(check.Critical, fmt.Sprintf(i18n.T("%d secteur(s) illisible(s)"), a.Raw.Value))
		}
	}
	if n := r.NVMe; n != nil {
		if n.CriticalWarning != 0 {
			bad(check.Critical, "alerte critique NVMe")
		}
		if n.MediaErrors > 0 {
			bad(check.Warning, fmt.Sprintf(i18n.T("%d erreur(s) média"), n.MediaErrors))
		}
		if n.PercentageUsed >= 90 {
			bad(check.Warning, fmt.Sprintf(i18n.T("usure %d %%"), n.PercentageUsed))
		}
	}
	if t := r.Temperature.Current; t >= 60 {
		bad(check.Warning, fmt.Sprintf(i18n.T("température élevée : %d °C"), t))
	}

	if len(problems) == 0 {
		res.Message = i18n.T("Disque en bonne santé")
		if t := r.Temperature.Current; t > 0 {
			res.Message += fmt.Sprintf(" · %d °C", t)
			res.Value, res.Unit = float64(t), "°C"
		}
		if r.NVMe != nil {
			res.Message += fmt.Sprintf(i18n.T(" · usure %d %%"), r.NVMe.PercentageUsed)
		}
	} else {
		res.Message = problems[0]
		for _, p := range problems[1:] {
			res.Message += " · " + p
		}
	}
	return res, true
}
