// Package resources mesure CPU, RAM, disque et charge de l'hôte Linux,
// sans dépendance externe (lecture de /proc et statfs).
package resources

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/check"
)

// Resources est le module de ressources système.
type Resources struct {
	DiskPaths []string // points de montage à surveiller
}

// New crée le module avec "/" surveillé par défaut.
func New(paths ...string) *Resources {
	if len(paths) == 0 {
		paths = []string{"/"}
	}
	return &Resources{DiskPaths: paths}
}

func (r *Resources) Name() string { return "resources" }

func (r *Resources) Detect() bool {
	_, err := os.Stat("/proc/stat")
	return runtime.GOOS == "linux" && err == nil
}

func (r *Resources) Run(ctx context.Context) ([]check.Result, error) {
	now := time.Now()
	var out []check.Result

	if cpu, err := cpuPercent(ctx); err == nil {
		out = append(out, check.Result{Check: r.Name(), Target: "cpu", Value: round(cpu), Unit: "%",
			Status: check.Thresholds(cpu, 85, 95), Message: fmt.Sprintf("CPU à %.0f %%", cpu), Time: now})
	}

	if mem, err := memPercent(); err == nil {
		out = append(out, check.Result{Check: r.Name(), Target: "ram", Value: round(mem), Unit: "%",
			Status: check.Thresholds(mem, 85, 95), Message: fmt.Sprintf("RAM utilisée à %.0f %%", mem), Time: now})
	}

	for _, p := range r.DiskPaths {
		used, err := diskPercent(p)
		if err != nil {
			out = append(out, check.Result{Check: r.Name(), Target: "disque " + p, Status: check.Unknown,
				Message: "Impossible de lire " + p + " : " + err.Error(), Time: now})
			continue
		}
		out = append(out, check.Result{Check: r.Name(), Target: "disque " + p, Value: round(used), Unit: "%",
			Status: check.Thresholds(used, 85, 95), Message: fmt.Sprintf("Disque %s rempli à %.0f %%", p, used), Time: now})
	}

	if load, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(load))
		if len(f) >= 3 {
			l1, _ := strconv.ParseFloat(f[0], 64)
			ratio := l1 / float64(runtime.NumCPU()) * 100
			out = append(out, check.Result{Check: r.Name(), Target: "charge", Value: l1,
				Status:  check.Thresholds(ratio, 100, 200),
				Message: fmt.Sprintf("Charge %s / %s / %s (%d cœurs)", f[0], f[1], f[2], runtime.NumCPU()), Time: now})
		}
	}
	return out, nil
}

// cpuPercent compare deux lectures de /proc/stat espacées d'une seconde.
func cpuPercent(ctx context.Context) (float64, error) {
	idle1, total1, err := readCPU()
	if err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(time.Second):
	}
	idle2, total2, err := readCPU()
	if err != nil {
		return 0, err
	}
	dt := float64(total2 - total1)
	if dt == 0 {
		return 0, nil
	}
	return (1 - float64(idle2-idle1)/dt) * 100, nil
}

func readCPU() (idle, total uint64, err error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0, fmt.Errorf("/proc/stat vide")
	}
	fields := strings.Fields(sc.Text())[1:] // user nice system idle iowait irq softirq steal...
	for i, v := range fields {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle + iowait
			idle += n
		}
	}
	return idle, total, nil
}

func memPercent() (float64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	vals := map[string]float64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) >= 2 {
			v, _ := strconv.ParseFloat(parts[1], 64)
			vals[strings.TrimSuffix(parts[0], ":")] = v
		}
	}
	total, avail := vals["MemTotal"], vals["MemAvailable"]
	if total == 0 {
		return 0, fmt.Errorf("MemTotal introuvable")
	}
	return (total - avail) / total * 100, nil
}

func diskPercent(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	free := float64(st.Bavail) * float64(st.Bsize)
	if total == 0 {
		return 0, nil
	}
	return (total - free) / total * 100, nil
}

func round(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
