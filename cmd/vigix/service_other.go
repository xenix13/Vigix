//go:build !windows

package main

import (
	"context"
	"fmt"

	"github.com/xenix13/vigix/internal/i18n"
)

func isWindowsService() bool { return false }

func runAsService(func(context.Context, []string)) {}

func runServiceCmd([]string) int {
	fmt.Println(i18n.T("Sous Linux, le service est géré par systemd : sudo ./install.sh, puis sudo systemctl status vigix"))
	return 1
}
