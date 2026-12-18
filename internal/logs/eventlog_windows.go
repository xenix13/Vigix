//go:build windows

package logs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/xenix13/vigix/internal/selfstat"
)

// FollowEventLog relève toutes les 10 s les nouveaux événements des journaux
// Windows (System, Application, Security par défaut) avec wevtutil.
func FollowEventLog(ctx context.Context, dir string, channels []string, s *Store, logf func(string, ...any)) {
	if len(channels) == 0 {
		channels = []string{"System", "Application", "Security"}
	}
	statePath := filepath.Join(dir, "eventlog.json")
	last := map[string]uint64{}
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &last)
	}
	warned := map[string]bool{}
	for {
		changed := false
		for _, ch := range channels {
			var args []string
			if id, ok := last[ch]; ok {
				args = []string{"qe", ch, fmt.Sprintf("/q:*[System[EventRecordID>%d]]", id), "/f:RenderedXml", "/e:Events", "/c:2000"}
			} else {
				args = []string{"qe", ch, "/rd:true", "/c:300", "/f:RenderedXml", "/e:Events"} // premier démarrage
			}
			cmd := exec.CommandContext(ctx, "wevtutil", args...)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			out, err := selfstat.Output(cmd)
			if err != nil {
				if !warned[ch] && ctx.Err() == nil {
					logf("journaux : lecture du journal Windows %s impossible : %v", ch, err)
					warned[ch] = true
				}
				continue
			}
			entries, maxID := ParseWinEvents(out)
			for i := len(entries) - 1; i >= 0; i-- {
				if entries[i].T == 0 {
					entries[i].T = time.Now().UnixMilli()
				}
			}
			for _, e := range entries {
				s.Add(e)
			}
			if maxID > last[ch] || (maxID == 0 && !hasKey(last, ch)) {
				last[ch] = max(maxID, last[ch])
				changed = true
			}
		}
		if changed {
			b, _ := json.Marshal(last)
			_ = os.WriteFile(statePath, b, 0o600)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

func hasKey(m map[string]uint64, k string) bool {
	_, ok := m[k]
	return ok
}
