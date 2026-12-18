//go:build !windows

package logs

import "golang.org/x/sys/unix"

// diskFree : octets libres et taille du système de fichiers qui contient dir.
func diskFree(dir string) (free, total uint64, err error) {
	var st unix.Statfs_t
	if err = unix.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize), nil
}
