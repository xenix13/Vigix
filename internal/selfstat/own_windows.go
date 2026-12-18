package selfstat

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procMemInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

type memCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

func ownUsage() (time.Duration, uint64) {
	h := windows.CurrentProcess()
	var c, e, k, u windows.Filetime
	var cpu time.Duration
	if windows.GetProcessTimes(h, &c, &e, &k, &u) == nil {
		ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
		cpu = time.Duration((ticks(k) + ticks(u)) * 100) // unités de 100 ns
	}
	var m memCounters
	m.cb = uint32(unsafe.Sizeof(m))
	if r, _, _ := procMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); r != 0 {
		return cpu, uint64(m.workingSetSize) // même chiffre que WS dans Get-Process
	}
	return cpu, 0
}
