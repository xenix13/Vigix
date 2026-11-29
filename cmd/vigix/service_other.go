//go:build !windows

package main

import (
	"context"
	"fmt"
)

func isWindowsService() bool { return false }

func runAsService(func(context.Context, []string)) {}

func runServiceCmd([]string) int {
	fmt.Println("Sous Linux, le service est géré par systemd : sudo ./install.sh, puis sudo systemctl status vigix")
	return 1
}
