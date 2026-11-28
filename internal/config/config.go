// Package config lit le fichier vigix.yaml.
package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config est le contenu de vigix.yaml.
type Config struct {
	Ntfy       Ntfy     `yaml:"ntfy"`
	AlertAfter int      `yaml:"alert_after"` // échecs consécutifs avant alerte (défaut 3)
	Targets    []Target `yaml:"targets"`
}

// Ntfy décrit où envoyer les notifications.
type Ntfy struct {
	URL   string `yaml:"url"`   // ex. https://ntfy.sh/mon-sujet-secret
	Token string `yaml:"token"` // jeton d'accès (serveur ntfy privé), optionnel
}

// Target est un appareil à surveiller.
type Target struct {
	Name    string   `yaml:"name"`
	Address string   `yaml:"address"`
	MAC     string   `yaml:"mac,omitempty"`
	Role    string   `yaml:"role,omitempty"`
	Vendor  string   `yaml:"vendor,omitempty"`
	Ports   []int    `yaml:"ports,omitempty"` // ports TCP à vérifier
	URLs    []string `yaml:"urls,omitempty"`  // pages HTTP(S) à vérifier
	Timeout Duration `yaml:"timeout,omitempty"`
}

// Duration accepte "2s", "500ms" dans le YAML.
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("durée invalide %q", n.Value)
	}
	d.Duration = v
	return nil
}

// Load lit et valide un fichier de configuration.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	if c.AlertAfter <= 0 {
		c.AlertAfter = 3
	}
	for i, t := range c.Targets {
		if t.Address == "" {
			return nil, fmt.Errorf("%s : la cible n°%d (%q) n'a pas d'adresse", path, i+1, t.Name)
		}
		if t.Name == "" {
			c.Targets[i].Name = t.Address
		}
		if t.Timeout.Duration == 0 {
			c.Targets[i].Timeout.Duration = 2 * time.Second
		}
	}
	return &c, nil
}
