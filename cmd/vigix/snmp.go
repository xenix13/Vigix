package main

import (
	"fmt"

	"github.com/xenix13/vigix/internal/checks/snmp"
	"github.com/xenix13/vigix/internal/checks/targets"
	"github.com/xenix13/vigix/internal/config"
)

// snmpCtl : le module SNMP et son réglage depuis l'appli (écrit dans vigix.yaml).
type snmpCtl struct {
	*snmp.Poller
	path    string
	targets *targets.Targets
}

func (c *snmpCtl) Set(target string, s *config.SNMP) error {
	if err := config.SetTargetSNMP(c.path, target, s); err != nil {
		return fmt.Errorf("SNMP non enregistré : %w", err)
	}
	if !c.targets.SetSNMP(target, s) {
		return fmt.Errorf("aucun appareil %q", target)
	}
	return nil
}
