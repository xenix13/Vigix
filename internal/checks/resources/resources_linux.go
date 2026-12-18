package resources

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

func supported() bool {
	_, err := os.Stat("/proc/stat")
	return err == nil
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
		return 0, 0, errors.New(i18n.T("/proc/stat vide"))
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
		return 0, errors.New(i18n.T("MemTotal introuvable"))
	}
	return (total - avail) / total * 100, nil
}

func disks(paths []string) []disk {
	var out []disk
	for _, p := range paths {
		var st syscall.Statfs_t
		if err := syscall.Statfs(p, &st); err != nil {
			out = append(out, disk{Name: p, Err: err})
			continue
		}
		total := float64(st.Blocks) * float64(st.Bsize)
		free := float64(st.Bavail) * float64(st.Bsize)
		used := 0.0
		if total > 0 {
			used = (total - free) / total * 100
		}
		out = append(out, disk{Name: p, Used: used})
	}
	return out
}

func load(now time.Time) (check.Result, bool) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return check.Result{}, false
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return check.Result{}, false
	}
	l1, _ := strconv.ParseFloat(f[0], 64)
	ratio := l1 / float64(runtime.NumCPU()) * 100
	return check.Result{Check: "resources", Target: "charge", Value: l1,
		Status:  check.Thresholds(ratio, 100, 200),
		Message: fmt.Sprintf(i18n.T("Charge %s / %s / %s (%d cœurs)"), f[0], f[1], f[2], runtime.NumCPU()), Time: now}, true
}
