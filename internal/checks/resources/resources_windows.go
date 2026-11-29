package resources

import (
	"context"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/xenix13/vigix/internal/check"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
)

// memoryStatusEx reprend la structure MEMORYSTATUSEX de l'API Windows.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func supported() bool { return true }

func ft(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }

// systemTimes renvoie les temps idle, noyau et utilisateur cumulés (le noyau inclut l'idle).
func systemTimes() (idle, kernel, user uint64, err error) {
	var i, k, u windows.Filetime
	r, _, e := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0, 0, 0, e
	}
	return ft(i), ft(k), ft(u), nil
}

func cpuPercent(ctx context.Context) (float64, error) {
	i1, k1, u1, err := systemTimes()
	if err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(time.Second):
	}
	i2, k2, u2, err := systemTimes()
	if err != nil {
		return 0, err
	}
	total := float64((k2 - k1) + (u2 - u1))
	if total == 0 {
		return 0, nil
	}
	return (1 - float64(i2-i1)/total) * 100, nil
}

func memPercent() (float64, error) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, e := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, e
	}
	return float64(m.MemoryLoad), nil
}

// disks surveille tous les disques fixes (C:, D:...), quels que soient les chemins donnés.
func disks(_ []string) []disk {
	var out []disk
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return []disk{{Name: "disques", Err: err}}
	}
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(root)
		if windows.GetDriveType(p) != windows.DRIVE_FIXED {
			continue
		}
		var free, total, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
			out = append(out, disk{Name: root[:2], Err: err})
			continue
		}
		used := 0.0
		if total > 0 {
			used = float64(total-free) / float64(total) * 100
		}
		out = append(out, disk{Name: root[:2], Used: used})
	}
	return out
}

// Pas d'équivalent fiable de la charge Linux sous Windows.
func load(time.Time) (check.Result, bool) { return check.Result{}, false }
