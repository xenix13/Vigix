package targets

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/config"
)

func port(t *testing.T, addr net.Addr) int { return addr.(*net.TCPAddr).Port }

func TestProbe(t *testing.T) {
	open, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := port(t, closed.Addr())
	closed.Close()

	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer web.Close()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer broken.Close()

	to := config.Duration{Duration: time.Second}
	cases := []struct {
		name string
		tg   config.Target
		want check.Status
	}{
		{"port ouvert", config.Target{Name: "a", Address: "127.0.0.1", Ports: []int{port(t, open.Addr())}, Timeout: to}, check.OK},
		{"port fermé", config.Target{Name: "b", Address: "127.0.0.1", Ports: []int{closedPort}, Timeout: to}, check.Critical},
		{"un sur deux", config.Target{Name: "c", Address: "127.0.0.1", Ports: []int{port(t, open.Addr()), closedPort}, Timeout: to}, check.Warning},
		{"page protégée = en service", config.Target{Name: "d", Address: "127.0.0.1", URLs: []string{web.URL}, Timeout: to}, check.OK},
		{"page en erreur 503", config.Target{Name: "e", Address: "127.0.0.1", URLs: []string{broken.URL}, Timeout: to}, check.Critical},
	}
	for _, c := range cases {
		if got := probe(context.Background(), c.tg); got.Status != c.want {
			t.Errorf("%s : attendu %s, obtenu %s (%s)", c.name, c.want, got.Status, got.Message)
		}
	}
}
