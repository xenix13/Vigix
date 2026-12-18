package logs

import (
	"github.com/xenix13/vigix/internal/selfstat"

	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ParseJournal lit une ligne de « journalctl -o json ».
func ParseJournal(line []byte) (Entry, string, bool) {
	var raw map[string]any
	if json.Unmarshal(line, &raw) != nil {
		return Entry{}, "", false
	}
	str := func(k string) string {
		switch v := raw[k].(type) {
		case string:
			return v
		case []any: // message non UTF-8 : tableau d'octets
			b := make([]byte, 0, len(v))
			for _, x := range v {
				if f, ok := x.(float64); ok {
					b = append(b, byte(f))
				}
			}
			return strings.ToValidUTF8(string(b), "�")
		}
		return ""
	}
	e := Entry{L: Info, H: str("_HOSTNAME"), M: str("MESSAGE")}
	if us, err := strconv.ParseInt(str("__REALTIME_TIMESTAMP"), 10, 64); err == nil {
		e.T = us / 1000
	}
	if p, err := strconv.Atoi(str("PRIORITY")); err == nil {
		e.L = p
	}
	e.S = str("SYSLOG_IDENTIFIER")
	if e.S == "" {
		e.S = str("_COMM")
	}
	if e.S == "" {
		e.S = "journal"
	}
	f := map[string]string{}
	for k, name := range map[string]string{"_SYSTEMD_UNIT": "unité", "_PID": "pid", "_EXE": "programme"} {
		if v := str(k); v != "" {
			f[name] = v
		}
	}
	if len(f) > 0 {
		e.F = f
	}
	return e, str("__CURSOR"), e.M != ""
}

// FollowJournal suit journald (Linux) avec journalctl, en reprenant après la
// dernière ligne lue (curseur gardé dans dir) ; au premier démarrage, les 500 dernières lignes.
func FollowJournal(ctx context.Context, dir string, s *Store, logf func(string, ...any)) {
	bin, err := exec.LookPath("journalctl")
	if err != nil {
		return // pas de journald (Alpine, conteneur minimal…)
	}
	curPath := filepath.Join(dir, "journal.cursor")
	wait := 5 * time.Second
	for ctx.Err() == nil {
		args := []string{"-o", "json", "-f", "--no-pager"}
		if c, err := os.ReadFile(curPath); err == nil && len(c) > 0 {
			args = append(args, "--after-cursor="+strings.TrimSpace(string(c)))
		} else {
			args = append(args, "-n", "500")
		}
		cmd := exec.CommandContext(ctx, bin, args...)
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			logf("journaux : journalctl : %v", err)
		} else {
			start := time.Now()
			cursor := readJournal(out, s)
			_ = cmd.Wait()
			selfstat.Record(cmd.Path, cmd.ProcessState)
			if cursor != "" {
				_ = os.WriteFile(curPath, []byte(cursor), 0o600)
			}
			if time.Since(start) > time.Minute {
				wait = 5 * time.Second
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 5*time.Minute)
	}
}

func readJournal(r io.Reader, s *Store) string {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	cursor, last := "", time.Now()
	for sc.Scan() {
		e, c, ok := ParseJournal(sc.Bytes())
		if c != "" {
			cursor = c
		}
		if ok {
			s.Add(e)
		}
		if time.Since(last) > 10*time.Second && cursor != "" { // curseur gardé régulièrement
			last = time.Now()
			_ = os.WriteFile(filepath.Join(s.dir, "journal.cursor"), []byte(cursor), 0o600)
		}
	}
	return cursor
}
