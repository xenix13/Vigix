//go:build !windows

package logs

import "context"

// FollowEventLog n'existe que sous Windows.
func FollowEventLog(ctx context.Context, dir string, channels []string, s *Store, logf func(string, ...any)) {
}
