package synology

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/xenix13/vigix/internal/check"
)

func TestSynology(t *testing.T) {
	root := t.TempDir()
	w := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(s), 0o644)
	}
	w("etc/synoinfo.conf", "x")
	w("var/packages/HyperBackup/INFO", "package=\"HyperBackup\"\ndisplayname=\"Hyper Backup\"\n")
	w("var/packages/ContainerManager/INFO", "displayname=\"Container Manager\"\ndisplayname_fre=\"Container Manager\"\n")
	w("var/packages/SynoFinder/INFO", "displayname=\"Universal Search\"\n")
	w("var/log/synolog/synobackup.log", `info	2026/12/02 02:00:01	SYSTEM:	[Local][Photos vers cloud] Backup task started.
info	2026/12/02 02:14:09	SYSTEM:	[Local][Photos vers cloud] Backup task finished successfully. [1284 files scanned]
err	2026/12/03 03:00:12	SYSTEM:	[Network][NAS vers OVH] Backup task failed. [Destination unreachable]
`)
	s := &Synology{root: root, run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[1] == "HyperBackup" {
			return []byte(`{"package":"HyperBackup","status":"running"}`), nil
		}
		return []byte(`{"package":"ContainerManager","status":"stop"}`), nil
	}}
	if !s.Detect() {
		t.Fatal("DSM non détecté")
	}
	rs, _ := s.Run(context.Background())
	got := map[string]check.Result{}
	for _, r := range rs {
		got[r.Target] = r
	}
	if len(rs) != 4 {
		t.Fatalf("%d résultats : %+v", len(rs), rs)
	}
	if r := got["Hyper Backup"]; r.Message != "En marche" || r.Labels["state"] != "running" {
		t.Fatalf("%+v", r)
	}
	if r := got["Container Manager"]; r.Labels["state"] != "stopped" || r.Status != check.OK {
		t.Fatalf("%+v", r)
	}
	if r := got["Sauvegarde « Photos vers cloud »"]; r.Status != check.OK {
		t.Fatalf("%+v", r)
	}
	if r := got["Sauvegarde « NAS vers OVH »"]; r.Status != check.Critical || r.Labels["kind"] != "sauvegarde" {
		t.Fatalf("%+v", r)
	}
}
