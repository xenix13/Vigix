package proxmox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
)

// Réponses simulées de l'API Proxmox VE.
var api = map[string]string{
	"/api2/json/nodes": `{"data":[{"node":"pve","status":"online","cpu":0.12,"mem":8e9,"maxmem":32e9,"uptime":864000},
	                              {"node":"pve2","status":"offline"}]}`,
	"/api2/json/nodes/pve/qemu": `{"data":[{"vmid":100,"name":"srv-jellyfin","status":"running","cpu":0.05,"mem":2e9,"maxmem":4e9},
	                                       {"vmid":101,"name":"win-ad","status":"stopped"}]}`,
	"/api2/json/nodes/pve/lxc":             `{"data":[{"vmid":"200","name":"pihole","status":"running","cpu":0.01,"mem":1e8,"maxmem":5e8,"lock":"backup"}]}`,
	"/api2/json/nodes/pve/qemu/100/config": `{"data":{"net0":"virtio=BC:24:11:AA:BB:CC,bridge=vmbr0","name":"srv-jellyfin"}}`,
	"/api2/json/nodes/pve/qemu/101/config": `{"data":{"net0":"e1000=BC:24:11:00:00:01,bridge=vmbr0"}}`,
	"/api2/json/nodes/pve/lxc/200/config":  `{"data":{"net0":"name=eth0,bridge=vmbr0,hwaddr=BC:24:11:DD:EE:FF,ip=dhcp"}}`,
	"/api2/json/nodes/pve/storage": `{"data":[{"storage":"local","active":1,"enabled":1,"used":90e9,"total":100e9,"content":"images,backup"},
	                                          {"storage":"nas","active":0,"enabled":1,"shared":1,"content":"backup"}]}`,
	"/api2/json/nodes/pve/tasks": `{"data":[
		{"id":"","starttime":1764900000,"endtime":1764903600,"status":"job errors"},
		{"id":"101","starttime":1764800000,"endtime":1764800300,"status":"unable to open file"},
		{"id":"","starttime":1764990000},
		{"id":"","starttime":1764700000,"endtime":1764703600,"status":"OK"}]}`,
	"/api2/json/cluster/resources": `{"data":[{"vmid":100,"name":"srv-jellyfin","type":"qemu"},{"vmid":101,"name":"win-ad","type":"qemu"},
	                                        {"vmid":200,"name":"pihole","type":"lxc"}]}`,
	"/api2/json/nodes/pve/storage/local/content": `{"data":[
		{"volid":"local:backup/vzdump-qemu-100-2026_12_04.vma.zst","vmid":100,"ctime":1764813600,"size":5000000000,"subtype":"qemu","verification":{"state":"ok"}},
		{"volid":"local:backup/vzdump-lxc-200-2026_12_04.tar.zst","vmid":200,"ctime":1764813700,"size":300000000,"subtype":"lxc"},
		{"volid":"local:backup/vzdump-qemu-105-2026_10_01.vma.zst","vmid":105,"ctime":1759284000,"size":1000,"subtype":"qemu"}]}`,
}

func server(t *testing.T) *httptest.Server {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=vigix@pve!mon=secret" {
			w.WriteHeader(401)
			return
		}
		body, ok := api[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRun(t *testing.T) {
	srv := server(t)
	p := New(config.Proxmox{URL: srv.URL, TokenID: "vigix@pve!mon", TokenSecret: "secret", InsecureTLS: true})
	res, err := p.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]check.Result{}
	for _, r := range res {
		got[r.Target] = r
	}
	want := map[string]check.Status{
		"nœud pve":              check.OK,
		"nœud pve2":             check.Critical,
		"VM srv-jellyfin (100)": check.OK,
		"VM win-ad (101)":       check.Warning,
		"LXC pihole (200)":      check.OK,
		"stockage local (pve)":  check.Warning, // 90 %
		"stockage nas":          check.Critical,
		"sauvegardes (pve)":     check.Critical, // dernière tâche terminée : « job errors »
	}
	for target, status := range want {
		r, ok := got[target]
		if !ok {
			t.Errorf("%q absent des résultats", target)
			continue
		}
		if r.Status != status {
			t.Errorf("%s : attendu %s, obtenu %s (%s)", target, status, r.Status, r.Message)
		}
	}
	if m := got["VM srv-jellyfin (100)"].Labels["mac"]; m != "bc:24:11:aa:bb:cc" {
		t.Errorf("MAC de la VM : %q", m)
	}
	if m := got["LXC pihole (200)"].Labels["mac"]; m != "bc:24:11:dd:ee:ff" {
		t.Errorf("MAC du LXC : %q", m)
	}
	if !strings.Contains(got["LXC pihole (200)"].Message, "backup") {
		t.Errorf("le verrou de sauvegarde doit apparaître : %q", got["LXC pihole (200)"].Message)
	}
}

func TestBadToken(t *testing.T) {
	srv := server(t)
	p := New(config.Proxmox{URL: srv.URL, TokenID: "x", TokenSecret: "y", InsecureTLS: true})
	if _, err := p.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("attendu une erreur de jeton, obtenu %v", err)
	}
}

func TestSelfSignedRefused(t *testing.T) {
	srv := server(t)
	p := New(config.Proxmox{URL: srv.URL, TokenID: "vigix@pve!mon", TokenSecret: "secret"})
	if _, err := p.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "insecure_tls") {
		t.Fatalf("attendu un conseil insecure_tls, obtenu %v", err)
	}
}

func TestBackupPoints(t *testing.T) {
	srv := server(t)
	p := New(config.Proxmox{URL: srv.URL, TokenID: "vigix@pve!mon", TokenSecret: "secret", InsecureTLS: true})
	pts, err := p.BackupPoints(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, pt := range pts {
		got[pt.Target]++
		if pt.Target == "VM srv-jellyfin (100)" && (pt.Verified != "ok" || pt.Size != 5e9 || pt.Source != "Proxmox · local") {
			t.Errorf("point : %+v", pt)
		}
		if pt.Target == "VM win-ad (101)" && (pt.OK || pt.Duration != 300*time.Second) {
			t.Errorf("échec : %+v", pt)
		}
	}
	want := map[string]int{"VM srv-jellyfin (100)": 1, "LXC pihole (200)": 1, "VM 105 (105, supprimée)": 1, "VM win-ad (101)": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s : %d point(s), %v", k, got[k], got)
		}
	}
}
