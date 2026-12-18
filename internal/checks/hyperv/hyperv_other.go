//go:build !windows

package hyperv

import (
	"context"

	"github.com/xenix13/vigix/internal/check"
)

// HyperV n'existe que sous Windows.
type HyperV struct{}

func New() *HyperV { return &HyperV{} }

func (h *HyperV) Name() string                                { return "hyperv" }
func (h *HyperV) Detect() bool                                { return false }
func (h *HyperV) Run(context.Context) ([]check.Result, error) { return nil, nil }
