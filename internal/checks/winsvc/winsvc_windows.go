package winsvc

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Après un démarrage, on laisse 10 minutes aux services différés.
const bootGrace = 10 * time.Minute

type Services struct {
	ignore []string
	mu     sync.Mutex
	down   map[string]bool // services signalés arrêtés au cycle précédent
}

func New(ignore []string) *Services { return &Services{ignore: ignore, down: map[string]bool{}} }

func (s *Services) Name() string { return "services" }
func (s *Services) Detect() bool { return true }

func (s *Services) Run(ctx context.Context) ([]check.Result, error) {
	if time.Duration(windows.DurationSinceBoot()) < bootGrace {
		return nil, nil
	}
	m, err := mgr.Connect()
	if err != nil {
		return nil, fmt.Errorf(i18n.T("gestionnaire de services : %w (droits administrateur nécessaires)"), err)
	}
	defer m.Disconnect()
	names, err := m.ListServices()
	if err != nil {
		return nil, err
	}
	sort.Strings(names)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var out []check.Result
	running, auto := 0, 0
	nowDown := map[string]bool{}

	for _, name := range names {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		sv, err := m.OpenService(name)
		if err != nil {
			continue
		}
		cfg, errC := sv.Config()
		st, errQ := sv.Query()
		sv.Close()
		if errC != nil || errQ != nil || cfg.StartType != mgr.StartAutomatic || Ignored(name, s.ignore) {
			continue
		}
		auto++
		label := cfg.DisplayName
		if label == "" {
			label = name
		}
		target := "service " + label
		if st.State == svc.Running {
			running++
			if s.down[name] { // rétabli : un résultat OK pour annoncer le retour à la normale
				out = append(out, check.Result{Check: s.Name(), Target: target, Status: check.OK,
					Message: i18n.T("Service redémarré"), Time: now, Labels: map[string]string{"service": name}})
			}
			continue
		}
		nowDown[name] = true
		out = append(out, check.Result{Check: s.Name(), Target: target, Status: check.Critical,
			Message: fmt.Sprintf(i18n.T("Service arrêté (%s) alors qu'il doit démarrer automatiquement"), state(st.State)),
			Time:    now, Labels: map[string]string{"service": name}})
	}
	s.down = nowDown

	summary := check.Result{Check: s.Name(), Target: "services Windows", Status: check.OK, Time: now,
		Value: float64(running), Message: fmt.Sprintf(i18n.T("%d / %d services automatiques en marche"), running, auto)}
	return append([]check.Result{summary}, out...), nil
}

func state(s svc.State) string {
	switch s {
	case svc.Stopped:
		return i18n.T("arrêté")
	case svc.StartPending:
		return i18n.T("en démarrage")
	case svc.StopPending:
		return i18n.T("en arrêt")
	case svc.Paused:
		return i18n.T("en pause")
	default:
		return i18n.T("état inconnu")
	}
}
