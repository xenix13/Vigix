//go:build windows

package hyperv

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/svc/mgr"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

type HyperV struct{}

func New() *HyperV { return &HyperV{} }

func (h *HyperV) Name() string { return "hyperv" }

// Detect : le service de gestion des machines virtuelles (vmms) est installé.
func (h *HyperV) Detect() bool {
	m, err := mgr.Connect()
	if err != nil {
		return false
	}
	defer m.Disconnect()
	s, err := m.OpenService("vmms")
	if err != nil {
		return false
	}
	s.Close()
	return true
}

func (h *HyperV) Run(ctx context.Context) ([]check.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; "+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := selfstat.Run(cmd); err != nil {
		msg := strings.TrimSpace(errb.String())
		if strings.Contains(strings.ToLower(msg), "permission") || strings.Contains(strings.ToLower(msg), "autoris") {
			msg = i18n.T("droits insuffisants : l'agent doit tourner en service (compte Système) ou dans le groupe « Administrateurs Hyper-V »")
		}
		if msg == "" {
			msg = err.Error()
		}
		return []check.Result{{Check: h.Name(), Target: "Hyper-V", Time: time.Now(), Status: check.Unknown,
			Message: i18n.T("Lecture des VM impossible : ") + msg}}, nil
	}
	res, err := parse(out.Bytes(), time.Now())
	if err != nil {
		return nil, fmt.Errorf(i18n.T("réponse de Get-VM illisible : %w"), err)
	}
	return res, nil
}
