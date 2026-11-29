//go:build !linux && !windows

package hostinfo

func virtualization() string { return "" }
