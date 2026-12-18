//go:build windows

package logs

import "golang.org/x/sys/windows"

// diskFree : octets libres et taille du volume qui contient dir.
func diskFree(dir string) (free, total uint64, err error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var avail, tot, all uint64
	if err = windows.GetDiskFreeSpaceEx(p, &avail, &tot, &all); err != nil {
		return 0, 0, err
	}
	return avail, tot, nil
}
