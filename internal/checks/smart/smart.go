// Package smart surveille la santé des disques avec smartctl (smartmontools).
// Les disques en veille ne sont pas réveillés, et la lecture n'a lieu
// que toutes les 30 minutes : SMART évolue lentement.
package smart

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/check"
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

func (s *Smart) Detect() bool {
	_, err := exec.LookPath("smartctl")
	return err == nil
}

func (s *Smart) Run(ctx context.Context) ([]check.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache != nil && time.Since(s.last) < Every {
		return s.cache, nil
	}

	out, err := exec.CommandContext(ctx, "smartctl", "--scan-open", "-j").Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("smartctl --scan-open : %w (droits root nécessaires)", err)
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
	for _, d := range scan.Devices {
		// -n standby : ne pas réveiller un disque en veille (code de sortie 2 dans ce cas)
		raw, _ := exec.CommandContext(ctx, "smartctl", "-a", "-j", "-n", "standby", "-d", d.Type, d.Name).Output()
		if r, ok := Evaluate(d.Name, raw); ok {
			res = append(res, r)
		}
	}
	s.cache, s.last = res, time.Now()
	return res, nil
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
		bad(check.Critical, "test de santé SMART ÉCHOUÉ : remplacer le disque")
	}
	for _, a := range r.ATA.Table {
		switch {
		case a.ID == 5 && a.Raw.Value > 0:
			bad(check.Warning, fmt.Sprintf("%d secteur(s) réalloué(s)", a.Raw.Value))
		case a.ID == 197 && a.Raw.Value > 0:
			bad(check.Warning, fmt.Sprintf("%d secteur(s) instable(s)", a.Raw.Value))
		case a.ID == 198 && a.Raw.Value > 0:
			bad(check.Critical, fmt.Sprintf("%d secteur(s) illisible(s)", a.Raw.Value))
		}
	}
	if n := r.NVMe; n != nil {
		if n.CriticalWarning != 0 {
			bad(check.Critical, "alerte critique NVMe")
		}
		if n.MediaErrors > 0 {
			bad(check.Warning, fmt.Sprintf("%d erreur(s) média", n.MediaErrors))
		}
		if n.PercentageUsed >= 90 {
			bad(check.Warning, fmt.Sprintf("usure %d %%", n.PercentageUsed))
		}
	}
	if t := r.Temperature.Current; t >= 60 {
		bad(check.Warning, fmt.Sprintf("température élevée : %d °C", t))
	}

	if len(problems) == 0 {
		res.Message = "Disque en bonne santé"
		if t := r.Temperature.Current; t > 0 {
			res.Message += fmt.Sprintf(" · %d °C", t)
			res.Value, res.Unit = float64(t), "°C"
		}
		if r.NVMe != nil {
			res.Message += fmt.Sprintf(" · usure %d %%", r.NVMe.PercentageUsed)
		}
	} else {
		res.Message = problems[0]
		for _, p := range problems[1:] {
			res.Message += " · " + p
		}
	}
	return res, true
}
