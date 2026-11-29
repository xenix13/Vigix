// Package winsvc surveille les services Windows à démarrage automatique :
// un tel service arrêté est une panne (DNS, AD, DHCP, RDS, SQL Server, IIS...).
package winsvc

import "strings"

// ignoredByDefault liste des services « automatiques » qui s'arrêtent normalement
// (démarrage différé ou par déclencheur, mises à jour d'éditeurs...).
var ignoredByDefault = []string{
	"gupdate", "gupdatem", "GoogleUpdater", "edgeupdate", "edgeupdatem", "MicrosoftEdgeElevationService",
	"MapsBroker", "RemoteRegistry", "sppsvc", "TrustedInstaller", "BITS", "DoSvc", "dmwappushservice",
	"tiledatamodelsvc", "WbioSrvc", "clr_optimization_", "ShellHWDetection", "TabletInputService",
	"CDPSvc", "UsoSvc", "WaaSMedicSvc", "wuauserv", "sedsvc", "InstallService", "OneSyncSvc",
	"MSDTC", "AdobeARMservice", "Intel(R) TPM Provisioning Service",
}

// Ignored indique si un service doit être ignoré (comparaison par préfixe, sans casse).
func Ignored(name string, extra []string) bool {
	n := strings.ToLower(name)
	for _, list := range [][]string{ignoredByDefault, extra} {
		for _, p := range list {
			if p != "" && strings.HasPrefix(n, strings.ToLower(p)) {
				return true
			}
		}
	}
	return false
}
