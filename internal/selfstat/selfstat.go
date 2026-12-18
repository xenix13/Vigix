// Package selfstat mesure ce que coûte l'agent à la machine : son propre
// processus, et les commandes qu'il lance (PowerShell, ping, wevtutil…), dont
// le temps processeur n'apparaît pas dans « Get-Process vigix » ou « ps ».
package selfstat

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	mu       sync.Mutex
	children time.Duration
	byCmd    = map[string]time.Duration{}
	runs     = map[string]int{}
)

// Started : démarrage de l'agent (base des moyennes).
var Started = time.Now()

// Record ajoute le temps processeur d'une commande terminée.
func Record(name string, ps *os.ProcessState) {
	if ps == nil {
		return
	}
	d := ps.UserTime() + ps.SystemTime()
	name = strings.TrimSuffix(strings.ToLower(filepath.Base(name)), ".exe")
	mu.Lock()
	children += d
	byCmd[name] += d
	runs[name]++
	mu.Unlock()
}

// Output lance la commande comme cmd.Output et compte son temps processeur.
func Output(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.Output()
	Record(cmd.Path, cmd.ProcessState)
	return out, err
}

// CombinedOutput : comme cmd.CombinedOutput, compté.
func CombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.CombinedOutput()
	Record(cmd.Path, cmd.ProcessState)
	return out, err
}

// Run : comme cmd.Run, compté.
func Run(cmd *exec.Cmd) error {
	err := cmd.Run()
	Record(cmd.Path, cmd.ProcessState)
	return err
}

// Usage : ce que l'agent a consommé depuis son démarrage.
type Usage struct {
	Own      time.Duration            // processus de l'agent
	Children time.Duration            // commandes lancées
	ByCmd    map[string]time.Duration // par commande
	Runs     map[string]int           // nombre de lancements par commande
	RSS      uint64                   // mémoire résidente de l'agent (octets)
}

// Now : relevé à l'instant.
func Now() Usage {
	own, rss := ownUsage()
	mu.Lock()
	defer mu.Unlock()
	u := Usage{Own: own, Children: children, RSS: rss, ByCmd: map[string]time.Duration{}, Runs: map[string]int{}}
	for k, v := range byCmd {
		u.ByCmd[k] = v
	}
	for k, v := range runs {
		u.Runs[k] = v
	}
	return u
}
