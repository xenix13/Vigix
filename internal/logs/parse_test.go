package logs

import (
	"testing"
	"time"
)

func TestSyslog(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
	e := ParseSyslog("<30>Dec  3 00:41:12 nas smbd[1234]: disque /volume1 presque plein\n", "192.168.1.5", now)
	if e.L != Info || e.H != "nas" || e.S != "smbd" || e.F["pid"] != "1234" || e.M != "disque /volume1 presque plein" {
		t.Fatalf("3164 : %+v", e)
	}
	if time.UnixMilli(e.T).UTC().Format("15:04:05") != "00:41:12" {
		t.Fatalf("heure : %v", time.UnixMilli(e.T))
	}
	e = ParseSyslog(`<11>1 2026-12-03T00:41:02.123Z pve2 kernel - - [meta x="1"] md2 dégradé`, "192.168.1.11", now)
	if e.L != Err || e.H != "pve2" || e.S != "kernel" || e.M != "md2 dégradé" || e.F["facility"] != "user" {
		t.Fatalf("5424 : %+v", e)
	}
	// Équipement minimaliste : ni horodatage ni nom.
	e = ParseSyslog("<134>firewall: connexion bloquée 192.168.1.42 -> 103.4.5.6:7000", "192.168.1.254", now)
	if e.H != "192.168.1.254" || e.S != "firewall" || e.L != Info || e.T != now.UnixMilli() || e.F["facility"] != "local0" {
		t.Fatalf("minimal : %+v", e)
	}
	e = ParseSyslog("texte brut", "10.0.0.1", now)
	if e.S != "syslog" || e.M != "texte brut" || e.L != Notice {
		t.Fatalf("brut : %+v", e)
	}
}

func TestJournal(t *testing.T) {
	line := `{"__CURSOR":"s=abc;i=1","__REALTIME_TIMESTAMP":"1796256072000000","PRIORITY":"3","_HOSTNAME":"pve","SYSLOG_IDENTIFIER":"pvedaemon","_SYSTEMD_UNIT":"pvedaemon.service","_PID":"2231","MESSAGE":"backup failed"}`
	e, cur, ok := ParseJournal([]byte(line))
	if !ok || cur != "s=abc;i=1" || e.L != Err || e.H != "pve" || e.S != "pvedaemon" || e.F["unité"] != "pvedaemon.service" || e.T != 1796256072000 {
		t.Fatalf("journald : %+v", e)
	}
	e, _, ok = ParseJournal([]byte(`{"MESSAGE":[104,195,169],"_COMM":"x"}`))
	if !ok || e.M != "hé" || e.S != "x" {
		t.Fatalf("octets : %+v", e)
	}
}

func TestWindows(t *testing.T) {
	xml := `<Events><Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Security-Auditing'/><EventID>4625</EventID><Level>0</Level><Keywords>0x8010000000000000</Keywords><TimeCreated SystemTime='2026-12-03T00:38:30.1234567Z'/><EventRecordID>91822</EventRecordID><Channel>Security</Channel><Computer>DC01.lab.local</Computer></System><RenderingInfo Culture='fr-FR'><Message>Échec d'ouverture de session d'un compte.

Sujet :
	ID de sécurité : NULL SID</Message></RenderingInfo></Event><Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Service Control Manager'/><EventID>7036</EventID><Level>4</Level><Keywords>0x8080000000000000</Keywords><TimeCreated SystemTime='2026-12-03T00:04:41Z'/><EventRecordID>91830</EventRecordID><Channel>System</Channel><Computer>DC01.lab.local</Computer></System><RenderingInfo Culture='fr-FR'><Message>Le service Windows Update est entré dans l'état : arrêté.</Message></RenderingInfo></Event></Events>`
	es, maxID := ParseWinEvents([]byte(xml))
	if len(es) != 2 || maxID != 91830 {
		t.Fatalf("%d événements, max %d", len(es), maxID)
	}
	if e := es[0]; e.L != Err || e.H != "DC01" || e.F["événement"] != "4625" || e.M != "Échec d'ouverture de session d'un compte." || e.F["détail"] == "" || e.F["audit"] != "échec" {
		t.Fatalf("4625 : %+v", e)
	}
	if e := es[1]; e.L != Info || e.S != "Service Control Manager" {
		t.Fatalf("7036 : %+v", e)
	}
}

// Format de l'API native (EvtFormatMessage, XML) : un <Event> par événement,
// avec espace de noms, regroupés par l'agent dans <Events>.
func TestWindowsNativeXML(t *testing.T) {
	ev := func(id, rec, msg string) string {
		return `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Security-Auditing' Guid='{54849625-5478-4994-a5ba-3e3b0328c30d}'/><EventID>` + id +
			`</EventID><Level>0</Level><Keywords>0x8010000000000000</Keywords><TimeCreated SystemTime='2026-12-18T16:20:01.1234567Z'/><EventRecordID>` + rec +
			`</EventRecordID><Channel>Security</Channel><Computer>GIP-DC.gip.local</Computer></System><EventData><Data Name='TargetUserName'>jdupont</Data></EventData><RenderingInfo Culture='fr-FR'><Message>` + msg +
			`</Message><Level>Informations</Level></RenderingInfo></Event>`
	}
	raw := "<Events>" + ev("4625", "9001", "Échec d'ouverture de session d'un compte.&#13;\n\nSujet :&#13;\n\tCompte : jdupont") + ev("4624", "9002", "") + "</Events>"
	es, max := ParseWinEvents([]byte(raw))
	if len(es) != 2 || max != 9002 {
		t.Fatalf("%d événements, max %d", len(es), max)
	}
	e := es[0]
	if e.H != "GIP-DC" || e.S != "Microsoft-Windows-Security-Auditing" || e.L != Err || e.F["audit"] != "échec" ||
		e.M != "Échec d'ouverture de session d'un compte." || e.F["événement"] != "4625" || e.T != 1797610801123 {
		t.Fatalf("%+v", e)
	}
	if es[1].M != "Événement 4624" {
		t.Fatalf("sans message : %q", es[1].M)
	}
}
