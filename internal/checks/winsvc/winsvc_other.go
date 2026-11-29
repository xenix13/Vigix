//go:build !windows

package winsvc

import (
	"context"

	"github.com/xenix13/vigix/internal/check"
)

// Services n'existe que sous Windows.
type Services struct{}

func New([]string) *Services { return &Services{} }

func (s *Services) Name() string                                { return "services" }
func (s *Services) Detect() bool                                { return false }
func (s *Services) Run(context.Context) ([]check.Result, error) { return nil, nil }
