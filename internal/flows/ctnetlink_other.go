//go:build !linux

package flows

import "errors"

func netlinkConntrack() ([]ctFlow, bool, error) { return nil, false, errors.New("Linux seulement") }
