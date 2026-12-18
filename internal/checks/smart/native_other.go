//go:build !windows

package smart

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

var smartctlPaths = []string{"/usr/sbin/smartctl", "/usr/local/sbin/smartctl"}

// nativeAvailable : sous Linux, sans smartctl, on le signale seulement sur une
// machine physique (dans une VM, les disques sont virtuels : rien à surveiller).
func nativeAvailable() bool {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return false
	}
	return !strings.Contains(string(b), " hypervisor") && !inContainer()
}

func inContainer() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	b, _ := os.ReadFile("/proc/1/environ")
	return strings.Contains(string(b), "container=")
}

func native(context.Context) ([]check.Result, error) {
	return []check.Result{{Check: "smart", Target: "Santé des disques", Time: time.Now(), Status: check.Unknown,
		Message: i18n.T("smartctl absent : installe smartmontools (sudo apt install smartmontools), ") +
			i18n.T("la santé des disques apparaîtra au cycle suivant")}}, nil
}
