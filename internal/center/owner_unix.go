//go:build !windows

package center

import (
	"os"
	"syscall"
)

// sameOwner donne au fichier le propriétaire du dossier de Center : « sudo vigix center login »
// écrit en root un état que le service, qui tourne sous son propre compte, doit pouvoir lire.
func sameOwner(dir, path string) {
	st, err := os.Stat(dir)
	if err != nil {
		return
	}
	if s, ok := st.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 {
		os.Chown(path, int(s.Uid), int(s.Gid))
	}
}
