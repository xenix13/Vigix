package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "Vigix"

func isWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// runAsService confie la boucle de l'agent au gestionnaire de services Windows.
// Les journaux vont dans C:\ProgramData\Vigix\vigix.log.
func runAsService(agent func(context.Context, []string)) {
	dir := filepath.Dir(defaultConfig)
	os.MkdirAll(dir, 0o755)
	logPath := filepath.Join(dir, "vigix.log")
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 10<<20 {
		os.Rename(logPath, logPath+".1") // rotation simple à 10 Mo
	}
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		log.SetOutput(f)
		os.Stdout = f
	}
	svc.Run(serviceName, &handler{agent: agent})
}

type handler struct {
	agent func(context.Context, []string)
}

func (h *handler) Execute(args []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.agent(ctx, os.Args[1:])
		close(done)
	}()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case <-done: // l'agent s'est arrêté seul (erreur de configuration...)
			cancel()
			return false, 1
		}
	}
}

// runServiceCmd implémente « vigix service install|uninstall|start|stop|status ».
func runServiceCmd(args []string) int {
	if len(args) == 0 {
		fmt.Println("usage : vigix service install|uninstall|start|stop|status")
		return 1
	}
	m, err := mgr.Connect()
	if err != nil {
		fmt.Println("✘ Accès au gestionnaire de services refusé : lance la commande en administrateur.")
		return 1
	}
	defer m.Disconnect()

	switch args[0] {
	case "install":
		exe, err := os.Executable()
		if err != nil {
			fmt.Println("✘", err)
			return 1
		}
		if s, err := m.OpenService(serviceName); err == nil {
			s.Close()
			fmt.Println("✔ Le service Vigix existe déjà.")
			return 0
		}
		s, err := m.CreateService(serviceName, exe, mgr.Config{
			DisplayName: "Vigix - supervision",
			Description: "Agent de supervision Vigix : ressources, services, mises à jour, appareils du réseau.",
			StartType:   mgr.StartAutomatic,
		})
		if err != nil {
			fmt.Println("✘ Création du service impossible :", err)
			return 1
		}
		defer s.Close()
		// Redémarrage automatique en cas de plantage : 10 s, 30 s, puis 60 s.
		s.SetRecoveryActions([]mgr.RecoveryAction{
			{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
			{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
			{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
		}, 86400)
		if err := s.Start(); err != nil {
			fmt.Println("✘ Service créé mais non démarré :", err)
			return 1
		}
		fmt.Println("✔ Service Vigix installé et démarré (démarrage automatique).")
		fmt.Println("  Journal :", filepath.Join(filepath.Dir(defaultConfig), "vigix.log"))
		return 0

	case "uninstall":
		s, err := m.OpenService(serviceName)
		if err != nil {
			fmt.Println("✔ Aucun service Vigix installé.")
			return 0
		}
		defer s.Close()
		s.Control(svc.Stop)
		time.Sleep(2 * time.Second)
		if err := s.Delete(); err != nil {
			fmt.Println("✘ Suppression impossible :", err)
			return 1
		}
		fmt.Println("✔ Service Vigix supprimé.")
		return 0

	case "start", "stop", "restart", "status":
		s, err := m.OpenService(serviceName)
		if err != nil {
			fmt.Println("✘ Service Vigix non installé : vigix service install")
			return 1
		}
		defer s.Close()
		if args[0] == "stop" || args[0] == "restart" {
			s.Control(svc.Stop)
			time.Sleep(2 * time.Second)
		}
		if args[0] == "start" || args[0] == "restart" {
			if err := s.Start(); err != nil {
				fmt.Println("✘", err)
				return 1
			}
		}
		st, err := s.Query()
		if err != nil {
			fmt.Println("✘", err)
			return 1
		}
		states := map[svc.State]string{svc.Running: "en marche", svc.Stopped: "arrêté",
			svc.StartPending: "en démarrage", svc.StopPending: "en arrêt"}
		fmt.Println("Service Vigix :", states[st.State])
		return 0
	}
	fmt.Println("usage : vigix service install|uninstall|start|stop|restart|status")
	return 1
}
