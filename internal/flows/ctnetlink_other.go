//go:build !linux

package flows

import (
	"errors"

	"github.com/xenix13/vigix/internal/i18n"
)

func netlinkConntrack() ([]ctFlow, bool, error) {
	return nil, false, errors.New(i18n.T("Linux seulement"))
}
