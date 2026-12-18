//go:build windows

package smart

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

var smartctlPaths = []string{`C:\Program Files\smartmontools\bin\smartctl.exe`}

// Sous Windows, sans smartctl : l'état des disques vu par Windows (Storage Spaces),
// avec les compteurs de fiabilité (température, usure, erreurs, heures).
func nativeAvailable() bool { return true }

func native(ctx context.Context) ([]check.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; "+nativeScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := selfstat.Run(cmd); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf(i18n.T("lecture des disques par Windows impossible : %s"), msg)
	}
	return ParseWindows(out.Bytes(), time.Now())
}
