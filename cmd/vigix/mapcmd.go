package main

import (
	"maps"
	"sync"

	"github.com/xenix13/vigix/internal/config"
)

// uplinkStore garde en mémoire les liens « branché sur » de la carte et les
// enregistre dans vigix.yaml (commentaires conservés) à chaque modification.
func uplinkStore(path string, initial map[string]string) (get func() map[string]string, set func(node, parent string) error) {
	var mu sync.Mutex
	links := maps.Clone(initial)
	if links == nil {
		links = map[string]string{}
	}
	get = func() map[string]string {
		mu.Lock()
		defer mu.Unlock()
		return maps.Clone(links)
	}
	set = func(node, parent string) error {
		mu.Lock()
		defer mu.Unlock()
		if err := config.SetUplink(path, node, parent); err != nil {
			return err
		}
		if parent == "" {
			delete(links, node)
		} else {
			links[node] = parent
		}
		return nil
	}
	return get, set
}
