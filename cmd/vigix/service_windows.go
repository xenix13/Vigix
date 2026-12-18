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

	"github.com/xenix13/vigix/internal/i18n"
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
	// Rotation à 10 Mo pendant le fonctionnement : 20 Mo au plus sur le disque.
	if w, err := openRotLog(logPath, 10<<20); err == nil {
		log.SetOutput(w)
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
		fmt.Println(i18n.T("✘ Accès au gestionnaire de services refusé : lance la commande en administrateur."))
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
			fmt.Println(i18n.T("✔ Le service Vigix existe déjà."))
			return 0
		}
		s, err := m.CreateService(serviceName, exe, mgr.Config{
			DisplayName: "Vigix - supervision",
			Description: i18n.T("Agent de supervision Vigix : ressources, services, mises à jour, appareils du réseau."),
			StartType:   mgr.StartAutomatic,
		})
		if err != nil {
			fmt.Println(i18n.T("✘ Création du service impossible :"), err)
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
			fmt.Println(i18n.T("✘ Service créé mais non démarré :"), err)
			return 1
		}
		fmt.Println(i18n.T("✔ Service Vigix installé et démarré (démarrage automatique)."))
		fmt.Println(i18n.T("  Journal :"), filepath.Join(filepath.Dir(defaultConfig), "vigix.log"))
		return 0

	case "uninstall":
		s, err := m.OpenService(serviceName)
		if err != nil {
			fmt.Println(i18n.T("✔ Aucun service Vigix installé."))
			return 0
		}
		defer s.Close()
		s.Control(svc.Stop)
		time.Sleep(2 * time.Second)
		if err := s.Delete(); err != nil {
			fmt.Println(i18n.T("✘ Suppression impossible :"), err)
			return 1
		}
		fmt.Println(i18n.T("✔ Service Vigix supprimé."))
		return 0

	case "start", "stop", "restart", "status":
		s, err := m.OpenService(serviceName)
		if err != nil {
			fmt.Println(i18n.T("✘ Service Vigix non installé : vigix service install"))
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
		states := map[svc.State]string{svc.Running: i18n.T("en marche"), svc.Stopped: i18n.T("arrêté"),
			svc.StartPending: i18n.T("en démarrage"), svc.StopPending: i18n.T("en arrêt")}
		fmt.Println(i18n.T("Service Vigix :"), states[st.State])
		return 0
	}
	fmt.Println("usage : vigix service install|uninstall|start|stop|restart|status")
	return 1
}
