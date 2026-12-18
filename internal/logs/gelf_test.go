package logs

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/config"
)

func TestGELFUDPAndTCP(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := NewForwarder("Maison", "pve")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Run(ctx, s)
	time.Sleep(50 * time.Millisecond)

	// UDP
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer pc.Close()
	port := pc.LocalAddr().(*net.UDPAddr).Port
	c := &config.LogForward{Host: "127.0.0.1", Port: port, MinLevel: "avertissement"}
	if err := Validate(c); err != nil || c.Protocol != "udp" {
		t.Fatalf("%v %+v", err, c)
	}
	f.Set(c)
	s.Add(Entry{T: 1764835200123, L: Info, H: "pve", S: "sshd", M: "info : pas envoyé"})
	s.Add(Entry{T: 1764835200456, L: Err, H: "pve", S: "sshd", M: "Échec de connexion\ndétail", F: map[string]string{"user": "root", "id": "x"}})
	buf := make([]byte, 9000)
	_ = pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf[:n], &m); err != nil {
		t.Fatal(err)
	}
	if m["version"] != "1.1" || m["short_message"] != "Échec de connexion" || m["level"].(float64) != 3 ||
		m["_site"] != "Maison" || m["_source"] != "sshd" || m["_user"] != "root" || m["_field_id"] != "x" ||
		m["timestamp"].(float64) != 1764835200.456 || m["full_message"] == nil {
		t.Fatalf("GELF : %v", m)
	}

	// TCP (messages séparés par un octet nul), changement de réglage à chaud.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	got := make(chan string, 4)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		r := bufio.NewReader(conn)
		for {
			msg, err := r.ReadString(0)
			if err != nil {
				return
			}
			got <- strings.TrimSuffix(msg, "\x00")
		}
	}()
	c2 := &config.LogForward{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Protocol: "TCP"}
	if err := Validate(c2); err != nil {
		t.Fatal(err)
	}
	f.Set(c2)
	s.Add(Entry{T: 1764835201000, L: Info, H: "nas", S: "kernel", M: strings.Repeat("x", 300)})
	select {
	case msg := <-got:
		if !strings.Contains(msg, `"host":"nas"`) || !strings.Contains(msg, `"full_message"`) {
			t.Fatalf("TCP : %s", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("rien reçu en TCP")
	}
	// Le compteur est mis à jour juste après l'envoi : on lui laisse un instant.
	st := f.Status()
	for end := time.Now().Add(2 * time.Second); st.Sent < 2 && time.Now().Before(end); st = f.Status() {
		time.Sleep(10 * time.Millisecond)
	}
	if st.Sent != 2 || st.Error != "" {
		t.Fatalf("état : %+v", st)
	}

	// Arrêt : plus rien n'est envoyé.
	f.Set(nil)
	s.Add(Entry{T: 1764835202000, L: Err, H: "nas", M: "après arrêt"})
	select {
	case msg := <-got:
		t.Fatalf("envoyé après arrêt : %s", msg)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestGELFValidateAndUnreachable(t *testing.T) {
	for _, c := range []*config.LogForward{{Host: ""}, {Host: "a b"}, {Host: "g", Port: 70000}, {Host: "g", Protocol: "http"}, {Host: "g", MinLevel: "tout"}} {
		if Validate(c) == nil {
			t.Fatalf("accepté : %+v", c)
		}
	}
	s, _ := Open(t.TempDir(), Options{})
	defer s.Close()
	f := NewForwarder("", "pve")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Run(ctx, s)
	time.Sleep(50 * time.Millisecond)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // port fermé : serveur injoignable
	c := &config.LogForward{Host: "127.0.0.1", Port: port, Protocol: "tcp"}
	_ = Validate(c)
	f.Set(c)
	s.Add(Entry{T: 1, L: Err, M: "perdu"})
	time.Sleep(200 * time.Millisecond)
	if st := f.Status(); st.Dropped != 1 || !strings.Contains(st.Error, "connexion impossible") {
		t.Fatalf("%+v", st)
	}
}

func TestSyslogOut(t *testing.T) {
	s, err := Open(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := NewForwarder("Mairie", "HOST-GIP")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Run(ctx, s)
	time.Sleep(50 * time.Millisecond)

	// UDP, RFC 5424 : port 514 par défaut, facilité d'origine conservée.
	c := &config.LogForward{Format: "syslog", Host: "127.0.0.1"}
	if err := Validate(c); err != nil || c.Port != 514 || c.Protocol != "udp" {
		t.Fatalf("%v %+v", err, c)
	}
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer pc.Close()
	c.Port = pc.LocalAddr().(*net.UDPAddr).Port
	f.Set(c)
	s.Add(Entry{T: 1764835200456, L: Err, H: "srv ad", S: "Microsoft-Windows-Security-Auditing",
		M: "Échec d'ouverture de session.\r\n\tCompte : jdupont", F: map[string]string{"facility": "authpriv", "event_id": "4625"}})
	buf := make([]byte, 9000)
	_ = pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	want := `<83>1 2025-12-04T08:00:00.456Z srv_ad Microsoft-Windows-Security-Auditing - 4625 [vigix@32473 site="Mairie" agent="HOST-GIP"] Échec d'ouverture de session. Compte : jdupont`
	if got := string(buf[:n]); got != want {
		t.Fatalf("\n reçu  %s\n voulu %s", got, want)
	}

	// TCP, RFC 3164 : une ligne par message.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	got := make(chan string, 2)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		line, _ := bufio.NewReader(conn).ReadString('\n')
		got <- line
	}()
	c2 := &config.LogForward{Format: "syslog-bsd", Host: "127.0.0.1", Protocol: "tcp", Port: ln.Addr().(*net.TCPAddr).Port}
	if err := Validate(c2); err != nil {
		t.Fatal(err)
	}
	f.Set(c2)
	s.Add(Entry{T: time.Now().UnixMilli(), L: Warning, H: "nas", S: "smbd", M: "disque presque plein"})
	select {
	case line := <-got:
		if !strings.HasPrefix(line, "<12>") || !strings.HasSuffix(line, " nas smbd: disque presque plein\n") {
			t.Fatalf("BSD : %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("rien reçu en TCP")
	}

	// TLS : port 6514 par défaut ; ancien réglage sans format : GELF, port 12201.
	c3 := &config.LogForward{Format: "syslog", Host: "nas", Protocol: "tls"}
	old := &config.LogForward{Host: "graylog"}
	if Validate(c3) != nil || c3.Port != 6514 || Validate(old) != nil || old.Format != "gelf" || old.Port != 12201 {
		t.Fatalf("%+v %+v", c3, old)
	}
	if Validate(&config.LogForward{Host: "g", Format: "json"}) == nil {
		t.Fatal("format inconnu accepté")
	}
	if string(octetCount([]byte("abc"))) != "3 abc" || token("", 5) != "-" || token("abcdefgh", 4) != "abcd" {
		t.Fatal("aides")
	}
}
